package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityHeaders attaches baseline defensive HTTP headers across API responses.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		headers := c.Writer.Header()
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		headers.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		headers.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			headers.Set("Cache-Control", "no-store")
		}

		c.Next()
	}
}
