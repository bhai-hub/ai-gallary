package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIError represents a structured domain or HTTP error safe to return to clients.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	return e.Code + ": " + e.Message
}

// Envelope is the uniform JSON response wrapper returned by API endpoints.
type Envelope struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Meta    *Meta     `json:"meta,omitempty"`
	Error   *APIError `json:"error,omitempty"`
	ReqID   string    `json:"request_id,omitempty"`
}

// Meta carries cursor pagination or collection metadata.
type Meta struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
	Limit      int    `json:"limit,omitempty"`
}

func NewAPIError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

func BadRequest(message string) *APIError {
	return NewAPIError(http.StatusBadRequest, "BAD_REQUEST", message)
}

func Unauthorized(message string) *APIError {
	return NewAPIError(http.StatusUnauthorized, "UNAUTHORIZED", message)
}

func Forbidden(message string) *APIError {
	return NewAPIError(http.StatusForbidden, "FORBIDDEN", message)
}

func NotFound(message string) *APIError {
	return NewAPIError(http.StatusNotFound, "NOT_FOUND", message)
}

func Conflict(message string) *APIError {
	return NewAPIError(http.StatusConflict, "CONFLICT", message)
}

func PayloadTooLarge(message string) *APIError {
	return NewAPIError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", message)
}

func TooManyRequests(message string) *APIError {
	return NewAPIError(http.StatusTooManyRequests, "RATE_LIMITED", message)
}

func Internal(message string) *APIError {
	return NewAPIError(http.StatusInternalServerError, "INTERNAL_ERROR", message)
}

// RespondSuccess sends a standard success JSON envelope.
func RespondSuccess(c *gin.Context, status int, data any, meta *Meta) {
	c.JSON(status, Envelope{
		Success: true,
		Data:    data,
		Meta:    meta,
		ReqID:   GetRequestID(c),
	})
}

// RespondError writes a sanitized JSON error envelope without leaking internal error strings.
func RespondError(c *gin.Context, err error) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		apiErr = Internal("An unexpected internal error occurred.")
	}

	status := apiErr.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}

	c.AbortWithStatusJSON(status, Envelope{
		Success: false,
		Error:   apiErr,
		ReqID:   GetRequestID(c),
	})
}

// ErrorHandler catches errors recorded via c.Error(err) during request execution.
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if c.Writer.Written() || len(c.Errors) == 0 {
			return
		}

		RespondError(c, c.Errors.Last().Err)
	}
}
