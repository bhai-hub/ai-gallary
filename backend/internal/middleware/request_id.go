package middleware

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	// HeaderRequestID is the HTTP header carrying the correlation ID.
	HeaderRequestID = "X-Request-ID"
	requestIDCtxKey = "request_id"
)

type ctxKey string

const contextKeyRequestID ctxKey = "request_id"

// RequestID attaches a validated or newly generated UUID request ID to every request,
// storing it in Gin context, stdlib context, and the X-Request-ID response header.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := sanitizeRequestID(c.GetHeader(HeaderRequestID))
		if reqID == "" {
			reqID = uuid.NewString()
		}

		c.Set(requestIDCtxKey, reqID)
		ctx := context.WithValue(c.Request.Context(), contextKeyRequestID, reqID)
		c.Request = c.Request.WithContext(ctx)
		c.Writer.Header().Set(HeaderRequestID, reqID)

		c.Next()
	}
}

// GetRequestID retrieves the correlation ID from a Gin context.
func GetRequestID(c *gin.Context) string {
	if val, ok := c.Get(requestIDCtxKey); ok {
		if id, ok := val.(string); ok {
			return id
		}
	}
	return ""
}

// RequestIDFromContext retrieves the correlation ID from a standard context.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(contextKeyRequestID).(string); ok {
		return id
	}
	return ""
}

func sanitizeRequestID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 64 {
		return ""
	}
	// Accept safe correlation tokens (alphanumeric, '-', '_') to prevent log injection.
	for _, r := range trimmed {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAlphaNum && r != '-' && r != '_' {
			return ""
		}
	}
	return trimmed
}
