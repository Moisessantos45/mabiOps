package middleware

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

const slowRequestThreshold = 200 * time.Millisecond

// SlogLoggerMiddleware registra peticiones con log/slog.
// En producción solo escribe errores (status >= 400) y peticiones lentas (> 200ms) en formato JSON,
// excluyendo del umbral de latencia el stream SSE de larga duración.
func SlogLoggerMiddleware(isProd bool) gin.HandlerFunc {
	var logger *slog.Logger
	if isProd {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	} else {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}

	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		if isProd {
			isSSE := path == "/api/v1/projects/events"
			if status < http.StatusBadRequest && (isSSE || latency <= slowRequestThreshold) {
				return
			}
		}

		reqID, _ := c.Get("RequestID")
		attrs := []slog.Attr{
			slog.Any("request_id", reqID),
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Int64("latency_ms", latency.Milliseconds()),
			slog.String("ip", c.ClientIP()),
		}

		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
		} else if status >= http.StatusBadRequest || (latency > slowRequestThreshold && path != "/api/v1/projects/events") {
			level = slog.LevelWarn
		}

		logger.LogAttrs(c.Request.Context(), level, "http_request", attrs...)
	}
}

// SafeRecovery captura panics: el stack trace va al log y el cliente solo recibe un 500 genérico.
func SafeRecovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[PANIC] %s %s: %v\n%s", c.Request.Method, c.Request.URL.Path, rec, debug.Stack())
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"message": "Error interno del servidor"})
			}
		}()
		c.Next()
	}
}

// NotFound responde un JSON genérico para rutas inexistentes.
func NotFound(c *gin.Context) {
	c.JSON(http.StatusNotFound, gin.H{"message": "Recurso no encontrado"})
}

// MethodNotAllowed responde un JSON genérico para métodos no permitidos.
func MethodNotAllowed(c *gin.Context) {
	c.JSON(http.StatusMethodNotAllowed, gin.H{"message": "Método no permitido"})
}

// InternalError registra el error real y responde un mensaje genérico (500).
func InternalError(c *gin.Context, err error) {
	log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	c.JSON(http.StatusInternalServerError, gin.H{"message": "Error interno del servidor"})
}

// BadRequest registra el error real (binding/validación) y responde un mensaje genérico (400),
// evitando exponer nombres de structs o campos internos.
func BadRequest(c *gin.Context, err error) {
	log.Printf("[WARN] %s %s: bad request: %v", c.Request.Method, c.Request.URL.Path, err)
	c.JSON(http.StatusBadRequest, gin.H{"message": "Solicitud inválida"})
}
