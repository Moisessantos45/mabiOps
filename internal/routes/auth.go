package routes

import (
	"mabiOps/config"
	"mabiOps/internal/features/auth"
	"mabiOps/internal/shared/middleware"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func AuthRoutes(rg *gin.RouterGroup) {
	s := authUc
	h := auth.NewAuthHandler(s)

	strict := middleware.RateLimiterRedis(config.Rdb, "auth", rate.Every(time.Minute/10), 5)

	public := rg.Group("")
	public.Use(idempotencyMiddleware())
	{
		public.POST("/login", strict, h.Login)
		// public.POST("/login-mobile", strict, h.LoginMobile)
		public.POST("/forward-email-verification", strict, h.ForwardEmailVerification)
		public.POST("/forgot-password", strict, h.SendPasswordReset)
		public.POST("/logout", h.Logout)
		// public.POST("/logout-mobile", h.Logout)
		public.POST("/refresh-token", h.RefreshToken)
		// public.POST("/refresh-token-mobile", h.RefreshTokenMobile)
	}

	preAuth := rg.Group("")
	preAuth.Use(preAuthMiddleware())
	preAuth.Use(idempotencyMiddleware())
	{
		preAuth.POST("/2fa/verify", strict, h.Verify2FALogin)
	}

	protected := rg.Group("/")
	protected.Use(authMiddleware())
	protected.Use(idempotencyMiddleware())
	// protected.Use(middleware.RateLimiterMiddleware(rate.Every(time.Minute/300), 300))
	{
		// protected.GET("/confirm-account", h.ConfirmAccount)
		protected.GET("/session", h.GetSession)
		protected.POST("/verify-email", h.VerifyEmail)
		protected.PATCH("/reset-password", h.ResetPassword)
		protected.PATCH("/change-password", h.UpdatePassword)
		protected.POST("/2fa/enable", strict, h.EnableTWOFA)
		protected.POST("/2fa/disable", strict, h.DisableTWOFA)
	}
}
