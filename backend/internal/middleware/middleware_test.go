package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestRequestIDPropagationAndSanitization(t *testing.T) {
	r := gin.New()
	r.Use(RequestID())
	r.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, GetRequestID(c))
	})

	// Valid caller-provided ID should be preserved.
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(HeaderRequestID, "req-abc_123")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != "req-abc_123" {
		t.Fatalf("expected preserved request ID, got status=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(HeaderRequestID) != "req-abc_123" {
		t.Fatalf("expected response header %s, got %q", HeaderRequestID, rec.Header().Get(HeaderRequestID))
	}

	// Malicious newline injection should be rejected and replaced with a generated UUID.
	reqBad := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqBad.Header.Set(HeaderRequestID, "bad\ninjected")
	recBad := httptest.NewRecorder()
	r.ServeHTTP(recBad, reqBad)

	if recBad.Body.String() == "" || strings.Contains(recBad.Body.String(), "\n") {
		t.Fatalf("expected sanitized generated request ID, got %q", recBad.Body.String())
	}
}

func TestCORSEnforcesAllowlist(t *testing.T) {
	r := gin.New()
	r.Use(CORS([]string{"https://app.example.com"}))
	r.GET("/data", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Allowed preflight
	reqAllowed := httptest.NewRequest(http.MethodOptions, "/data", nil)
	reqAllowed.Header.Set("Origin", "https://app.example.com")
	recAllowed := httptest.NewRecorder()
	r.ServeHTTP(recAllowed, reqAllowed)

	if recAllowed.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for allowed preflight, got %d", recAllowed.Code)
	}
	if recAllowed.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Fatalf("expected Access-Control-Allow-Origin header to match origin")
	}

	// Disallowed preflight
	reqDenied := httptest.NewRequest(http.MethodOptions, "/data", nil)
	reqDenied.Header.Set("Origin", "https://evil.example.com")
	recDenied := httptest.NewRecorder()
	r.ServeHTTP(recDenied, reqDenied)

	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed preflight, got %d", recDenied.Code)
	}
	if recDenied.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("expected no Access-Control-Allow-Origin for disallowed origin")
	}
}

func TestRecoveryAndErrorHandlerHideInternals(t *testing.T) {
	var logBuf bytes.Buffer
	logger := config.NewLogger(config.AppConfig{
		Name:      "test-api",
		Env:       config.EnvTest,
		Version:   "0.1.0",
		LogLevel:  "info",
		LogFormat: "json",
	}, &logBuf)

	r := gin.New()
	r.Use(RequestID(), Recovery(logger), ErrorHandler())
	r.GET("/panic", func(_ *gin.Context) {
		panic("database password leaked in panic")
	})
	r.GET("/err", func(c *gin.Context) {
		_ = c.Error(errors.New("raw sql error: column missing"))
	})
	r.GET("/domain-err", func(c *gin.Context) {
		_ = c.Error(NotFound("Photo not found"))
	})

	// Panic returns generic 500
	recPanic := httptest.NewRecorder()
	r.ServeHTTP(recPanic, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recPanic.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from panic, got %d", recPanic.Code)
	}
	if strings.Contains(recPanic.Body.String(), "database password") {
		t.Fatal("panic message leaked to HTTP response")
	}

	// Unexpected error returns generic 500
	recErr := httptest.NewRecorder()
	r.ServeHTTP(recErr, httptest.NewRequest(http.MethodGet, "/err", nil))
	if recErr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from raw error, got %d", recErr.Code)
	}
	if strings.Contains(recErr.Body.String(), "raw sql error") {
		t.Fatal("internal error leaked to HTTP response")
	}

	// Domain APIError preserves status and code
	recDomain := httptest.NewRecorder()
	r.ServeHTTP(recDomain, httptest.NewRequest(http.MethodGet, "/domain-err", nil))
	if recDomain.Code != http.StatusNotFound {
		t.Fatalf("expected 404 from APIError, got %d", recDomain.Code)
	}
	var env Envelope
	if err := json.Unmarshal(recDomain.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid error JSON: %v", err)
	}
	if env.Success || env.Error == nil || env.Error.Code != "NOT_FOUND" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}

func TestLoggerRedactsSensitiveQueryParams(t *testing.T) {
	var logBuf bytes.Buffer
	logger := config.NewLogger(config.AppConfig{
		Name:      "test-api",
		Env:       config.EnvTest,
		Version:   "0.1.0",
		LogLevel:  "info",
		LogFormat: "json",
	}, &logBuf)

	r := gin.New()
	r.Use(RequestID(), Logger(logger))
	r.GET("/share", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/share?token=supersecrettoken&page=2", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	logged := logBuf.String()
	if strings.Contains(logged, "supersecrettoken") {
		t.Fatalf("query token leaked into request logs: %s", logged)
	}
	if !strings.Contains(logged, "REDACTED") || !strings.Contains(logged, "page=2") {
		t.Fatalf("expected redacted token and preserved safe param in logs: %s", logged)
	}
}

func TestRateLimiterEnforcesBurstAndRefills(t *testing.T) {
	rl := NewRateLimiter(60, 2) // 1 req/sec, burst 2
	now := time.Unix(1000, 0)
	rl.now = func() time.Time { return now }

	r := gin.New()
	r.Use(RequestID(), rl.Middleware())
	r.GET("/limited", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, rec.Code)
		}
	}

	// Third immediate request should be rate limited.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req3.RemoteAddr = "192.0.2.10:1234"
	r.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after burst exhausted, got %d", rec3.Code)
	}

	// Advance clock 1 second -> 1 token refilled.
	now = now.Add(time.Second)
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req4.RemoteAddr = "192.0.2.10:1234"
	r.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("expected 200 after token refill, got %d", rec4.Code)
	}
}
