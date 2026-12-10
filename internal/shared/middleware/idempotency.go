package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	idempotencyTTL          = 5 * time.Minute
	idempotencyLockTTL      = 30 * time.Second
	idempotencyRedisTimeout = 300 * time.Millisecond
)

type cachedResponse struct {
	StatusCode int             `json:"status_code"`
	Body       json.RawMessage `json:"body"`
}

// bodyWriter wraps gin.ResponseWriter to capture the response body
type bodyWriter struct {
	gin.ResponseWriter
	body   *bytes.Buffer
	status int
	wrote  bool
}

func (w *bodyWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.wrote = true
		if w.status == 0 {
			w.status = http.StatusOK
		}
	}
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *bodyWriter) WriteHeaderNow() {
	if !w.wrote {
		w.wrote = true
		w.status = w.ResponseWriter.Status()
	}
	w.ResponseWriter.WriteHeaderNow()
}

// WriteString writes a string to the response (used by c.String internally)
func (w *bodyWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func IdempotencyMiddleware(rd *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Solo aplica a métodos que crean/modifican recursos
		if c.Request.Method != http.MethodPost &&
			c.Request.Method != http.MethodPut &&
			c.Request.Method != http.MethodPatch {
			c.Next()
			return
		}

		if rd == nil {
			c.Next()
			return
		}

		key := c.GetHeader("X-Idempotency-Key")
		if key == "" {
			c.Next()
			return
		}

		userID := "anon"
		if v, exists := c.Get("userID"); exists {
			if s, ok := v.(string); ok && s != "" {
				userID = s
			}
		}

		routePath := c.FullPath()
		if routePath == "" {
			routePath = c.Request.URL.Path
		}
		redisKey := fmt.Sprintf("idemp:%s:%s:%s:%s", c.Request.Method, routePath, userID, key)

		// Adquirir bloqueo de forma atómica con SetNX para evitar race conditions
		ctx, cancel := context.WithTimeout(c.Request.Context(), idempotencyRedisTimeout)
		acquired, err := rd.SetNX(ctx, redisKey, `{"status_code":0}`, idempotencyLockTTL).Result()
		cancel()

		if err != nil {
			// Si Redis no responde, no bloqueamos el request
			c.Next()
			return
		}

		if !acquired {
			// Otro request ya tomó o completó esta key -> leer el valor
			ctxGet, cancelGet := context.WithTimeout(c.Request.Context(), idempotencyRedisTimeout)
			val, getErr := rd.Get(ctxGet, redisKey).Result()
			cancelGet()

			if getErr == nil {
				var cached cachedResponse
				if json.Unmarshal([]byte(val), &cached) == nil && cached.StatusCode > 0 {
					c.Header("X-Idempotency-Replayed", "true")
					c.Data(cached.StatusCode, "application/json; charset=utf-8", cached.Body)
					c.Abort()
					return
				}
			}

			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"message": "Request ya en proceso"})
			return
		}

		// Wrap response writer para capturar la respuesta
		bw := &bodyWriter{
			ResponseWriter: c.Writer,
			body:           bytes.NewBuffer(nil),
			status:         0,
		}
		c.Writer = bw

		c.Next()

		// Después del handler: cachear o limpiar
		finalStatus := bw.status
		if finalStatus == 0 {
			finalStatus = http.StatusOK
		}

		ctxPost, cancelPost := context.WithTimeout(context.Background(), idempotencyRedisTimeout)
		defer cancelPost()

		if finalStatus >= 200 && finalStatus < 400 && json.Valid(bw.body.Bytes()) {
			cached := cachedResponse{
				StatusCode: finalStatus,
				Body:       json.RawMessage(bw.body.Bytes()),
			}
			if data, marshalErr := json.Marshal(cached); marshalErr == nil {
				_ = rd.Set(ctxPost, redisKey, string(data), idempotencyTTL).Err()
				return
			}
		}

		// Error del handler o respuesta no cacheable — eliminar key para permitir reintento
		_ = rd.Del(ctxPost, redisKey).Err()
	}
}
