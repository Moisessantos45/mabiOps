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

	public := rg.Group("")
	public.Use(idempotencyMiddleware())
	{
		public.GET("/projects", strict, h.GetAll)
		public.GET("/projects/:id", strict, h.GetByID)
	}

	protected := rg.Group("/")
	protected.Use(authMiddleware())
	protected.Use(idempotencyMiddleware())
	// protected.Use(middleware.RateLimiterMiddleware(rate.Every(time.Minute/300), 300))
	{
		protected.POST("/projects", strict, h.Create)
		protected.PATCH("/projects/:id", strict, h.Update)
		protected.PATCH("/projects/:id/status", strict, h.UpdateStatus)
		protected.DELETE("/projects/:id", strict, h.Delete)
	}
}
