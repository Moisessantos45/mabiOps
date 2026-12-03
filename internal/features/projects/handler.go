package projects

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/helper"
	"mabiOps/internal/shared/utils"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxWebhookBodyBytes = 1 << 20 // 1 MiB
	deployQueueSize     = 50
	deployTimeout       = 5 * time.Minute
)

type githubWebhookPayload struct {
	Ref        string `json:"ref"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	HeadCommit *struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	} `json:"head_commit"`
	Pusher struct {
		Name string `json:"name"`
	} `json:"pusher"`
}

type deployJob struct {
	ProjectID     uint64
	RepoFullName  string
	Branch        string
	ScriptName    string
	ScriptPath    string
	CommitHash    string
	CommitMessage string
	Pusher        string
}

type CreateProjectRequest struct {
	RepoGithubID  int64  `json:"repo_github_id" binding:"required"`
	RepoFullName  string `json:"repo_full_name" binding:"required"`
	Branch        string `json:"branch" binding:"required"`
	DeployCommand string `json:"deploy_command" binding:"required"`
	WebhookSecret string `json:"webhook_secret" binding:"required"`
	Active        *bool  `json:"active,omitempty"`
}

type UpdateProjectRequest struct {
	RepoFullName  *string `json:"repo_full_name,omitempty"`
	Branch        *string `json:"branch,omitempty"`
	DeployCommand *string `json:"deploy_command,omitempty"`
}

type Handler struct {
	s           Service
	deployQueue chan deployJob
}

func NewHandler(s Service) *Handler {
	h := &Handler{
		s:           s,
		deployQueue: make(chan deployJob, deployQueueSize),
	}
	go h.processDeployQueue()
	return h
}

func jwtError(c *gin.Context, err error) {
	log.Printf("Error extrayendo datos del JWT: %v", err)
	helper.RespondError(c, errorsx.ErrUnauthorized)
}

func (h *Handler) GetAll(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	query, err := utils.ParseManagerQuery(c)
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	results, err := h.s.GetAll(c.Request.Context(), userID, query.Page, query.PageSize)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": results, "message": "Proyectos obtenidos exitosamente"})
}

func (h *Handler) GetByID(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	id, err := utils.ValidateParamsId(c, "")
	result, err := h.s.GetByID(c.Request.Context(), userID, id)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "message": "Proyecto obtenido exitosamente"})
}

func (h *Handler) Create(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	var req CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	result, err := h.s.Create(c.Request.Context(), userID, req.RepoGithubID, req.RepoFullName, req.Branch, req.DeployCommand, req.Active)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": result, "message": "Proyecto creado exitosamente"})
}

func (h *Handler) Update(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	id, err := utils.ValidateParamsId(c, "")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	var req UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	err = h.s.Update(c.Request.Context(), userID, id, req.RepoFullName, req.Branch, req.DeployCommand)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Proyecto actualizado exitosamente"})
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	id, err := utils.ValidateParamsId(c, "")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	err = h.s.UpdateStatus(c.Request.Context(), userID, id)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Estado del proyecto actualizado exitosamente"})
}

func (h *Handler) Delete(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	id, err := utils.ValidateParamsId(c, "")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	err = h.s.Delete(c.Request.Context(), userID, id)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Proyecto eliminado exitosamente"})
}

func verifyGithubSignature(payload []byte, signatureHeader, secret string) bool {
	if secret == "" || !strings.HasPrefix(signatureHeader, "sha256=") {
		return false
	}

	sigHex := strings.TrimPrefix(signatureHeader, "sha256=")
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expectedMAC := mac.Sum(nil)

	return hmac.Equal(sigBytes, expectedMAC)
}

func (h *Handler) GithubWebhook(c *gin.Context) {
	signature := c.GetHeader("X-Hub-Signature-256")
	if signature == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Firma inválida"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWebhookBodyBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer el cuerpo de la petición"})
		return
	}
	if len(body) > maxWebhookBodyBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload demasiado grande"})
		return
	}

	event := c.GetHeader("X-GitHub-Event")
	if event != "push" {
		c.JSON(http.StatusOK, gin.H{"message": "Ignorado"})
		return
	}

	var payload githubWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Repository.ID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload de GitHub inválido"})
		return
	}

	if !strings.HasPrefix(payload.Ref, "refs/heads/") {
		c.JSON(http.StatusOK, gin.H{"message": "Ignorado"})
		return
	}
	branch := strings.TrimPrefix(payload.Ref, "refs/heads/")

	project, err := h.s.GetActiveByRepoAndBranch(c.Request.Context(), payload.Repository.ID, branch)
	if err != nil {
		helper.RespondError(c, err)
		return
	}
	if project == nil {
		c.JSON(http.StatusOK, gin.H{"message": "No hay configuración para este repo/rama"})
		return
	}

	if !verifyGithubSignature(body, signature, project.WebhookSecret) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Firma inválida"})
		return
	}

	scriptPath, err := utils.PathFolderScript(project.DeployCommand)
	if err != nil {
		log.Printf("[webhook] Nombre de script inválido para proyecto %d (%s): %v", project.ID, project.RepoFullName, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Configuración de script inválida"})
		return
	}

	info, err := os.Stat(scriptPath)
	if err != nil || info.IsDir() {
		log.Printf("[webhook] Script no encontrado o inválido para proyecto %d (%s): %v", project.ID, project.RepoFullName, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Script de despliegue no disponible"})
		return
	}

	job := deployJob{
		ProjectID:    project.ID,
		RepoFullName: payload.Repository.FullName,
		Branch:       branch,
		ScriptName:   project.DeployCommand,
		ScriptPath:   scriptPath,
		Pusher:       payload.Pusher.Name,
	}
	if payload.HeadCommit != nil {
		job.CommitHash = payload.HeadCommit.ID
		job.CommitMessage = payload.HeadCommit.Message
	}

	select {
	case h.deployQueue <- job:
		c.JSON(http.StatusAccepted, gin.H{"message": "Despliegue en cola"})
	default:
		log.Printf("[webhook] Cola de despliegues llena, rechazando deploy de %s (%s)", job.RepoFullName, job.Branch)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Cola de despliegues llena, intenta más tarde"})
	}
}

func (h *Handler) processDeployQueue() {
	for job := range h.deployQueue {
		h.executeDeploy(job)
	}
}

func (h *Handler) executeDeploy(job deployJob) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[deploy] Panic ejecutando script %s (%s/%s): %v", job.ScriptName, job.RepoFullName, job.Branch, r)
		}
	}()

	start := time.Now()
	log.Printf("[deploy] Iniciando deploy proyecto=%d repo=%s branch=%s commit=%s script=%s",
		job.ProjectID, job.RepoFullName, job.Branch, job.CommitHash, job.ScriptName)

	ctx, cancel := context.WithTimeout(context.Background(), deployTimeout)
	defer cancel()

	var cmd *exec.Cmd
	if info, err := os.Stat(job.ScriptPath); err == nil && info.Mode()&0111 != 0 {
		cmd = exec.CommandContext(ctx, job.ScriptPath)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/bash", job.ScriptPath)
	}
	cmd.Dir = filepath.Dir(job.ScriptPath)

	output, err := cmd.CombinedOutput()
	duration := time.Since(start)
	exitCode := 0

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
		log.Printf("[deploy] Falló deploy proyecto=%d repo=%s branch=%s exit=%d duracion=%s err=%v\n%s",
			job.ProjectID, job.RepoFullName, job.Branch, exitCode, duration, err, string(output))
		return
	}

	log.Printf("[deploy] Completado deploy proyecto=%d repo=%s branch=%s exit=%d duracion=%s",
		job.ProjectID, job.RepoFullName, job.Branch, exitCode, duration)
}
