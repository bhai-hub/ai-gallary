package middleware

import (
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var sensitiveQueryParams = map[string]struct{}{
	"token":        {},
	"id_token":     {},
	"access_token": {},
	"sig":          {},
	"signature":    {},
	"secret":       {},
	"api_key":      {},
	"password":     {},
	"code":         {},
}

// Logger logs structured HTTP request outcomes while redacting sensitive query parameters.
func Logger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		rawQuery := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		attrs := []any{
			slog.String("request_id", GetRequestID(c)),
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Int64("latency_ms", latency.Milliseconds()),
			slog.String("client_ip", c.ClientIP()),
			slog.Int("bytes_out", c.Writer.Size()),
		}

		if rawQuery != "" {
			attrs = append(attrs, slog.String("query", redactQueryString(rawQuery)))
		}

		if uid, ok := c.Get("user_id"); ok {
			if uidStr, ok := uid.(string); ok && uidStr != "" {
				attrs = append(attrs, slog.String("user_id", uidStr))
			}
		}

		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.String("error", c.Errors.String()))
		}

		switch {
		case status >= 500:
			logger.ErrorContext(c.Request.Context(), "http request", attrs...)
		case status >= 400:
			logger.WarnContext(c.Request.Context(), "http request", attrs...)
		default:
			logger.InfoContext(c.Request.Context(), "http request", attrs...)
		}
	}
}

func redactQueryString(raw string) string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "[UNPARSEABLE_QUERY]"
	}
	for k := range values {
		if _, sensitive := sensitiveQueryParams[strings.ToLower(k)]; sensitive {
			values.Set(k, "REDACTED")
		}
	}
	return values.Encode()
}
