package routes

import (
	"mabiOps/config"
	"mabiOps/config/db"
	"mabiOps/internal/features/auth"
	"mabiOps/internal/features/projects"
	"mabiOps/internal/features/user"
	"mabiOps/internal/shared/middleware"
	"mabiOps/internal/shared/utils"

	"os"

	"github.com/gin-gonic/gin"
)

const (
	AppCotizaERP uint64 = 1
	AppTask      uint64 = 2
	AppAdmin     uint64 = 3
)

var (
	maker      *utils.PasetoMaker
	authUc     auth.Service
	userUc     user.Service
	projectsUc projects.Service
)

func Init() {
	rd := config.Rdb
	maker = utils.NewPasetoMaker()

	frontendURL := os.Getenv("HOST_URL_PROD")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}

	aRp := auth.NewPostgresRepository(db.DB)
	authUc = auth.NewUseCase(aRp, rd, maker, frontendURL)

	uRp := user.NewPostgresRepository(db.DB)
	userUc = user.NewUseCase(uRp, authUc, rd)

	pRp := projects.NewPostgresRepository(db.DB)
	projectsUc = projects.NewUseCase(pRp, authUc)
}

func authMiddleware() gin.HandlerFunc {
	return middleware.AuthMiddleware(maker, config.Rdb)
}

func sseAuthMiddleware() gin.HandlerFunc {
	return middleware.SSEAuthMiddleware(maker)
}

func preAuthMiddleware() gin.HandlerFunc {
	return middleware.PreAuthMiddleware(config.Rdb)
}

func idempotencyMiddleware() gin.HandlerFunc {
	return middleware.IdempotencyMiddleware(config.Rdb)
}
