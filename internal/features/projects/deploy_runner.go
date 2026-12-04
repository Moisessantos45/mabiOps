package projects

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	maxDeployLogLines  = 2000
	maxLogLineBytes    = 256 * 1024 // 256 KiB por línea
	dbUpdateTimeout    = 5 * time.Second
	sseHeartbeatPeriod = 25 * time.Second
)

type DeployEvent struct {
	ProjectID    uint64 `json:"project_id"`
	DeploymentID uint64 `json:"deployment_id"`
	RepoFullName string `json:"repo_full_name"`
	Branch       string `json:"branch"`
	Status       string `json:"status"`
	ExitCode     int    `json:"exit_code,omitempty"`
	DurationMs   int64  `json:"duration_ms,omitempty"`
	Message      string `json:"message"`
}

type deployEventHub struct {
	mu      sync.RWMutex
	clients map[uint64]map[chan DeployEvent]struct{}
}

func newDeployEventHub() *deployEventHub {
	return &deployEventHub{
		clients: make(map[uint64]map[chan DeployEvent]struct{}),
	}
}

func (hub *deployEventHub) subscribe(authID uint64) (chan DeployEvent, func()) {
	ch := make(chan DeployEvent, 16)

	hub.mu.Lock()
	if hub.clients[authID] == nil {
		hub.clients[authID] = make(map[chan DeployEvent]struct{})
	}
	hub.clients[authID][ch] = struct{}{}
	hub.mu.Unlock()

	unsubscribe := func() {
		hub.mu.Lock()
		if subs, ok := hub.clients[authID]; ok {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(hub.clients, authID)
			}
		}
		hub.mu.Unlock()
	}

	return ch, unsubscribe
}

func (hub *deployEventHub) publish(authID uint64, evt DeployEvent) {
	if hub == nil || authID == 0 {
		return
	}

	hub.mu.RLock()
	subs := hub.clients[authID]
	for ch := range subs {
		select {
		case ch <- evt:
		default:
		}
	}
	hub.mu.RUnlock()
}

var (
	// Coincide con rutas absolutas Unix de 2+ segmentos (/a/b/c) o rutas con ~/a/b
	// precedidas por inicio de línea o un delimitador, sin tocar URLs (https://...).
	unixPathPattern = regexp.MustCompile(`(^|[\s'"(=:\[,])((?:~)?/(?:[A-Za-z0-9._@+-]+/)+[A-Za-z0-9._@+-]+/?)`)
	// Códigos de escape ANSI (colores/estilos de terminal de pm2, bun, git, etc.).
	ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
	// Líneas puramente decorativas (bordes de tablas de PM2, separadores === / ---).
	decorativeLinePattern = regexp.MustCompile(`^[\s─━│┃┌┐└┘├┤┬┴┼═║╔╗╚╝╠╣╦╩╬+\-=*_~|]+$`)
	userHomeDirOnce       sync.Once
	cachedHomeDir         string
)

func getUserHomeDir() string {
	userHomeDirOnce.Do(func() {
		if home, err := os.UserHomeDir(); err == nil {
			cachedHomeDir = strings.TrimRight(filepath.ToSlash(home), "/")
		}
	})
	return cachedHomeDir
}

// sanitizeDeployOutput limpia rutas absolutas del servidor para evitar exponer
// la estructura de directorios en los logs persistidos (p. ej. /ruta/ruta/api-v3 -> ./api-v3).
func sanitizeDeployOutput(raw string) string {
	if raw == "" {
		return raw
	}

	homeDir := getUserHomeDir()

	return unixPathPattern.ReplaceAllStringFunc(raw, func(match string) string {
		parts := unixPathPattern.FindStringSubmatch(match)
		if len(parts) != 3 {
			return match
		}

		prefix := parts[1]
		fullPath := parts[2]
		trailingSlash := strings.HasSuffix(fullPath, "/")
		trimmed := strings.TrimRight(fullPath, "/")

		if homeDir != "" && trimmed == homeDir {
			if trailingSlash {
				return prefix + "~/"
			}
			return prefix + "~"
		}

		base := path.Base(trimmed)
		if base == "" || base == "." || base == "/" {
			return prefix + "."
		}

		if trailingSlash {
			return prefix + "./" + base + "/"
		}
		return prefix + "./" + base
	})
}

type deployLogRecorder struct {
	h            *Handler
	deploymentID uint64
	mu           sync.Mutex
	lineNumber   int
	truncated    bool
}

func (r *deployLogRecorder) Record(stream, message string) {
	if r.deploymentID == 0 {
		return
	}

	clean := ansiEscapePattern.ReplaceAllString(message, "")
	clean = sanitizeDeployOutput(strings.TrimRight(clean, "\r"))
	if strings.TrimSpace(clean) == "" || decorativeLinePattern.MatchString(clean) {
		return
	}

	r.mu.Lock()
	if stream != LogStreamSystem && r.lineNumber >= maxDeployLogLines {
		if r.truncated {
			r.mu.Unlock()
			return
		}
		r.truncated = true
		r.lineNumber++
		lineNo := r.lineNumber
		r.mu.Unlock()
		r.h.addDeploymentLogSafe(r.deploymentID, lineNo, LogStreamSystem, "[mabi-ops] ... salida truncada (límite de líneas alcanzado)")
		return
	}

	r.lineNumber++
	lineNo := r.lineNumber
	r.mu.Unlock()

	r.h.addDeploymentLogSafe(r.deploymentID, lineNo, stream, clean)
}

func (h *Handler) addDeploymentLogSafe(deploymentID uint64, lineNumber int, stream, message string) {
	if deploymentID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbUpdateTimeout)
	defer cancel()

	if err := h.s.AddDeploymentLog(ctx, deploymentID, lineNumber, stream, message); err != nil {
		log.Printf("[deploy] Error guardando log deployment=%d line=%d: %v", deploymentID, lineNumber, err)
	}
}

func (h *Handler) updateDeploymentSafe(deploymentID uint64, data map[string]any) {
	if deploymentID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbUpdateTimeout)
	defer cancel()

	if err := h.s.UpdateDeployment(ctx, deploymentID, data); err != nil {
		log.Printf("[deploy] Error actualizando trazabilidad de deployment=%d: %v", deploymentID, err)
	}
}

func (h *Handler) processDeployQueue() {
	for job := range h.deployQueue {
		h.executeDeploy(job)
	}
}

func (h *Handler) executeDeploy(job deployJob) {
	start := time.Now()
	recorder := &deployLogRecorder{
		h:            h,
		deploymentID: job.DeploymentID,
	}

	defer func() {
		if r := recover(); r != nil {
			finishedAt := time.Now()
			durationMs := finishedAt.Sub(start).Milliseconds()
			recorder.Record(LogStreamSystem, fmt.Sprintf("[mabi-ops] PANIC: %v", r))
			h.updateDeploymentSafe(job.DeploymentID, map[string]any{
				"status":      DeployStatusFailed,
				"exit_code":   -1,
				"duration_ms": durationMs,
				"finished_at": &finishedAt,
			})
			h.events.publish(job.AuthID, DeployEvent{
				ProjectID:    job.ProjectID,
				DeploymentID: job.DeploymentID,
				RepoFullName: job.RepoFullName,
				Branch:       job.Branch,
				Status:       DeployStatusFailed,
				ExitCode:     -1,
				DurationMs:   durationMs,
				Message:      "Despliegue fallido",
			})
			log.Printf("[deploy] Panic ejecutando script %s (%s/%s): %v", job.ScriptName, job.RepoFullName, job.Branch, r)
		}
	}()

	log.Printf("[deploy] Iniciando deploy id=%d proyecto=%d repo=%s branch=%s commit=%s script=%s",
		job.DeploymentID, job.ProjectID, job.RepoFullName, job.Branch, job.CommitHash, job.ScriptName)

	h.updateDeploymentSafe(job.DeploymentID, map[string]any{
		"status":     DeployStatusRunning,
		"started_at": start,
	})
	h.events.publish(job.AuthID, DeployEvent{
		ProjectID:    job.ProjectID,
		DeploymentID: job.DeploymentID,
		RepoFullName: job.RepoFullName,
		Branch:       job.Branch,
		Status:       DeployStatusRunning,
		Message:      "Despliegue en progreso",
	})

	ctx, cancel := context.WithTimeout(context.Background(), deployTimeout)
	defer cancel()

	var cmd *exec.Cmd
	if info, err := os.Stat(job.ScriptPath); err == nil && info.Mode()&0111 != 0 {
		cmd = exec.CommandContext(ctx, job.ScriptPath)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/bash", job.ScriptPath)
	}
	cmd.Dir = filepath.Dir(job.ScriptPath)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		h.failDeploy(job, start, recorder, -1, fmt.Sprintf("[mabi-ops] ERROR creando pipe stdout: %v", err), err)
		return
	}

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		h.failDeploy(job, start, recorder, -1, fmt.Sprintf("[mabi-ops] ERROR creando pipe stderr: %v", err), err)
		return
	}

	if err := cmd.Start(); err != nil {
		h.failDeploy(job, start, recorder, -1, fmt.Sprintf("[mabi-ops] ERROR al iniciar el script: %v", err), err)
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go scanDeployStream(&wg, stdoutPipe, LogStreamStdout, recorder)
	go scanDeployStream(&wg, stderrPipe, LogStreamStderr, recorder)

	wg.Wait()
	err = cmd.Wait()

	finishedAt := time.Now()
	duration := finishedAt.Sub(start)
	status := DeployStatusSuccess
	exitCode := 0

	if err != nil {
		status = DeployStatusFailed
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			exitCode = 124
			recorder.Record(LogStreamSystem, fmt.Sprintf("[mabi-ops] ERROR: tiempo máximo de ejecución excedido (%s)", deployTimeout))
		default:
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				exitCode = exitErr.ExitCode()
				recorder.Record(LogStreamSystem, fmt.Sprintf("[mabi-ops] ERROR: el script terminó con código %d", exitCode))
			} else {
				exitCode = -1
				recorder.Record(LogStreamSystem, fmt.Sprintf("[mabi-ops] ERROR: %v", err))
			}
		}
	}

	h.updateDeploymentSafe(job.DeploymentID, map[string]any{
		"status":      status,
		"exit_code":   exitCode,
		"duration_ms": duration.Milliseconds(),
		"finished_at": &finishedAt,
	})

	eventMessage := "Despliegue completado"
	if status == DeployStatusFailed {
		eventMessage = "Despliegue fallido"
	}
	h.events.publish(job.AuthID, DeployEvent{
		ProjectID:    job.ProjectID,
		DeploymentID: job.DeploymentID,
		RepoFullName: job.RepoFullName,
		Branch:       job.Branch,
		Status:       status,
		ExitCode:     exitCode,
		DurationMs:   duration.Milliseconds(),
		Message:      eventMessage,
	})

	if status == DeployStatusFailed {
		log.Printf("[deploy] Falló deploy id=%d proyecto=%d repo=%s branch=%s exit=%d duracion=%s err=%v",
			job.DeploymentID, job.ProjectID, job.RepoFullName, job.Branch, exitCode, duration, err)
		return
	}

	log.Printf("[deploy] Completado deploy id=%d proyecto=%d repo=%s branch=%s exit=%d duracion=%s",
		job.DeploymentID, job.ProjectID, job.RepoFullName, job.Branch, exitCode, duration)
}

func (h *Handler) failDeploy(job deployJob, start time.Time, recorder *deployLogRecorder, exitCode int, msg string, err error) {
	finishedAt := time.Now()
	durationMs := finishedAt.Sub(start).Milliseconds()
	recorder.Record(LogStreamSystem, msg)
	h.updateDeploymentSafe(job.DeploymentID, map[string]any{
		"status":      DeployStatusFailed,
		"exit_code":   exitCode,
		"duration_ms": durationMs,
		"finished_at": &finishedAt,
	})
	h.events.publish(job.AuthID, DeployEvent{
		ProjectID:    job.ProjectID,
		DeploymentID: job.DeploymentID,
		RepoFullName: job.RepoFullName,
		Branch:       job.Branch,
		Status:       DeployStatusFailed,
		ExitCode:     exitCode,
		DurationMs:   durationMs,
		Message:      "Despliegue fallido",
	})
	log.Printf("[deploy] No se pudo ejecutar deploy id=%d proyecto=%d err=%v", job.DeploymentID, job.ProjectID, err)
}

func scanDeployStream(wg *sync.WaitGroup, r io.Reader, stream string, recorder *deployLogRecorder) {
	defer wg.Done()

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), maxLogLineBytes)
	for scanner.Scan() {
		recorder.Record(stream, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		recorder.Record(LogStreamSystem, fmt.Sprintf("[mabi-ops] ERROR leyendo %s: %v", stream, err))
	}
}
