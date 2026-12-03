package routes

import (
	"mabiOps/internal/features/user"

	"github.com/gin-gonic/gin"
)

func UserRoutes(rg *gin.RouterGroup) {
	h := user.NewHandler(userUc)

	protected := rg.Group("/users")
	protected.Use(authMiddleware())
	protected.Use(idempotencyMiddleware())
	{
		protected.GET("/me", h.GetByAuthID)
		// protected.POST("", h.CompleteProfile)
		protected.PUT("/me", h.Update)
		// protected.PATCH("/me/update-access-count", h.UpdateAccessCount)
	}
}
