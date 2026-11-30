package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
)

// Recovery catches panics in HTTP handlers, logs full diagnostic details internally,
// and returns a generic 500 JSON envelope without exposing stack traces.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(c.Request.Context(), "panic recovered in http handler",
					slog.Any("panic", rec),
					slog.String("method", c.Request.Method),
					slog.String("path", c.Request.URL.Path),
					slog.String("request_id", GetRequestID(c)),
					slog.String("stack", string(debug.Stack())),
				)
				if !c.Writer.Written() {
					RespondError(c, NewAPIError(
						http.StatusInternalServerError,
						"INTERNAL_ERROR",
						"An unexpected internal error occurred.",
					))
				} else {
					c.Abort()
				}
			}
		}()

		c.Next()
	}
}
