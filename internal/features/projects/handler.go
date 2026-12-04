package projects

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/helper"
	"mabiOps/internal/shared/utils"
	"net/http"
	"os"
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
	AuthID        uint64
	DeploymentID  uint64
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
	Active        *bool  `json:"active,omitempty"`
}

type UpdateProjectRequest struct {
	RepoFullName  *string `json:"repo_full_name,omitempty"`
	Branch        *string `json:"branch,omitempty"`
	DeployCommand *string `json:"deploy_command,omitempty"`
	Code          string  `json:"code" binding:"required"`
}

type UpdateProjectStatusRequest struct {
	Code string `json:"code" binding:"required"`
}

type Handler struct {
	s           Service
	deployQueue chan deployJob
	events      *deployEventHub
}

func NewHandler(s Service) *Handler {
	h := &Handler{
		s:           s,
		deployQueue: make(chan deployJob, deployQueueSize),
		events:      newDeployEventHub(),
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

	result, secret, err := h.s.Create(c.Request.Context(), userID, req.RepoGithubID, req.RepoFullName, req.Branch, req.DeployCommand, req.Active)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": result, "webhook_secret": secret, "message": "Proyecto creado exitosamente"})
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

	err = h.s.Update(c.Request.Context(), userID, id, req.RepoFullName, req.Branch, req.DeployCommand, req.Code)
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

	var req UpdateProjectStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	err = h.s.UpdateStatus(c.Request.Context(), userID, id, req.Code)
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

	code := strings.TrimSpace(c.GetHeader("X-2FA-Code"))
	if code == "" {
		var req UpdateProjectStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			helper.RespondError(c, errorsx.BadRequest(err.Error()))
			return
		}
		code = req.Code
	}

	err = h.s.Delete(c.Request.Context(), userID, id, code)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Proyecto eliminado exitosamente"})
}

func (h *Handler) GetDeployments(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	projectID, err := utils.ValidateParamsId(c, "id")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	query, err := utils.ParseManagerQuery(c)
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	results, err := h.s.GetDeploymentsByProject(c.Request.Context(), userID, projectID, query.Page, query.PageSize)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": results, "message": "Despliegues obtenidos exitosamente"})
}

func (h *Handler) GetDeploymentByID(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	projectID, err := utils.ValidateParamsId(c, "id")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	deploymentID, err := utils.ValidateParamsId(c, "deploymentId")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	result, err := h.s.GetDeploymentByID(c.Request.Context(), userID, projectID, deploymentID)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "message": "Detalle del despliegue obtenido exitosamente"})
}

func (h *Handler) GetDeploymentLogs(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	projectID, err := utils.ValidateParamsId(c, "id")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	deploymentID, err := utils.ValidateParamsId(c, "deploymentId")
	if err != nil {
		helper.RespondError(c, errorsx.BadRequest(err.Error()))
		return
	}

	logs, err := h.s.GetDeploymentLogs(c.Request.Context(), userID, projectID, deploymentID)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": logs, "message": "Logs del despliegue obtenidos exitosamente"})
}

func (h *Handler) StreamEvents(c *gin.Context) {
	_, userID, err := utils.ExtractedParamsJwt(c)
	if err != nil {
		jwtError(c, err)
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "SSE no soportado"})
		return
	}

	// Desactiva el WriteTimeout global (60s) únicamente para esta conexión SSE.
	rc := http.NewResponseController(c.Writer)
	_ = rc.SetWriteDeadline(time.Time{})

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch, unsubscribe := h.events.subscribe(userID)
	defer unsubscribe()

	// Comentario inicial para abrir el stream y disparar onopen en el navegador sin invocar onmessage.
	_, _ = fmt.Fprint(c.Writer, ": connected\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(sseHeartbeatPeriod)
	defer heartbeat.Stop()

	ctxDone := c.Request.Context().Done()
	for {
		select {
		case evt := <-ch:
			payload, err := json.Marshal(evt)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			flusher.Flush()
		case <-ctxDone:
			return
		}
	}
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

	commitHash := ""
	commitMessage := ""
	if payload.HeadCommit != nil {
		commitHash = payload.HeadCommit.ID
		commitMessage = payload.HeadCommit.Message
	}

	deployment, err := h.s.CreateDeployment(c.Request.Context(), project.ID, commitHash, commitMessage, payload.Pusher.Name)
	if err != nil {
		helper.RespondError(c, err)
		return
	}

	job := deployJob{
		AuthID:        project.AuthID,
		DeploymentID:  deployment.ID,
		ProjectID:     project.ID,
		RepoFullName:  payload.Repository.FullName,
		Branch:        branch,
		ScriptName:    project.DeployCommand,
		ScriptPath:    scriptPath,
		CommitHash:    commitHash,
		CommitMessage: commitMessage,
		Pusher:        payload.Pusher.Name,
	}

	select {
	case h.deployQueue <- job:
		h.events.publish(project.AuthID, DeployEvent{
			ProjectID:    project.ID,
			DeploymentID: deployment.ID,
			RepoFullName: payload.Repository.FullName,
			Branch:       branch,
			Status:       DeployStatusPending,
			Message:      "Despliegue en cola",
		})
		c.JSON(http.StatusAccepted, gin.H{
			"message":       "Despliegue en cola",
			"deployment_id": deployment.ID,
		})
	default:
		finishedAt := time.Now()
		h.addDeploymentLogSafe(deployment.ID, 1, LogStreamSystem, "[mabi-ops] ERROR: cola de despliegues llena")
		h.updateDeploymentSafe(deployment.ID, map[string]any{
			"status":      DeployStatusFailed,
			"exit_code":   -1,
			"duration_ms": int64(0),
			"finished_at": &finishedAt,
		})
		log.Printf("[webhook] Cola de despliegues llena, rechazando deploy de %s (%s)", job.RepoFullName, job.Branch)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Cola de despliegues llena, intenta más tarde"})
	}
}
