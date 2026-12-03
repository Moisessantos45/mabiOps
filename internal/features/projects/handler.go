package projects

import (
	"log"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/helper"
	"mabiOps/internal/shared/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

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
	s Service
}

func NewHandler(s Service) *Handler {
	return &Handler{s: s}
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
