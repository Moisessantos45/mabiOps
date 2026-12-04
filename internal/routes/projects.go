package routes

import (
	"mabiOps/config"
	"mabiOps/internal/features/projects"
	"mabiOps/internal/shared/middleware"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func ProjectsRoutes(rg *gin.RouterGroup) {
	s := projectsUc
	h := projects.NewHandler(s)

	strict := middleware.RateLimiterRedis(config.Rdb, "projects", rate.Every(time.Minute/10), 5)
	webhookLimiter := middleware.RateLimiterRedis(config.Rdb, "github_webhook", rate.Every(time.Second), 20)

	rg.POST("/github/webhook", webhookLimiter, h.GithubWebhook)
	rg.GET("/projects/events", sseAuthMiddleware(), h.StreamEvents)

	protected := rg.Group("/")
	protected.Use(authMiddleware())
	protected.Use(idempotencyMiddleware())
	// protected.Use(middleware.RateLimiterMiddleware(rate.Every(time.Minute/300), 300))
	{
		protected.GET("/projects", strict, h.GetAll)
		protected.GET("/projects/:id", strict, h.GetByID)
		protected.GET("/projects/:id/deployments", h.GetDeployments)
		protected.GET("/projects/:id/deployments/:deploymentId", h.GetDeploymentByID)
		protected.GET("/projects/:id/deployments/:deploymentId/logs", h.GetDeploymentLogs)
		protected.POST("/projects", strict, h.Create)
		protected.PATCH("/projects/:id", strict, h.Update)
		protected.PATCH("/projects/:id/status", strict, h.UpdateStatus)
		protected.DELETE("/projects/:id", strict, h.Delete)
	}
}
