package router

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/middleware"
)

func testRouterDeps(checks map[string]ReadinessCheck) Dependencies {
	cfg := &config.Config{
		App: config.AppConfig{
			Name:      "ai-gallery-api",
			Env:       config.EnvTest,
			Version:   "0.1.0",
			LogLevel:  "error",
			LogFormat: "json",
		},
		Server: config.ServerConfig{
			Port: "8080",
		},
		CORS: config.CORSConfig{
			AllowedOrigins: []string{"http://localhost:3000"},
		},
		RateLimit: config.RateLimitConfig{
			Requests:      120,
			WindowSeconds: 60,
			Burst:         30,
		},
	}

	return Dependencies{
		Config:          cfg,
		Logger:          config.NewLogger(cfg.App, io.Discard),
		ReadinessChecks: checks,
		StartedAt:       time.Now().Add(-10 * time.Second),
	}
}

func TestHealthzAndPingRoutes(t *testing.T) {
	engine, err := New(testRouterDeps(nil))
	if err != nil {
		t.Fatalf("failed to build router: %v", err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /healthz, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected security header X-Content-Type-Options")
	}

	var env middleware.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON from /healthz: %v", err)
	}
	if !env.Success {
		t.Fatal("expected success=true on /healthz")
	}

	recPing := httptest.NewRecorder()
	engine.ServeHTTP(recPing, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if recPing.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/v1/ping, got %d", recPing.Code)
	}
	if recPing.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected Cache-Control: no-store on /api/v1/* endpoints")
	}
}

func TestReadyzReportsHealthyAndDegradedStates(t *testing.T) {
	healthyEngine, err := New(testRouterDeps(map[string]ReadinessCheck{
		"postgres": func(_ context.Context) error { return nil },
		"mongodb":  func(_ context.Context) error { return nil },
	}))
	if err != nil {
		t.Fatalf("failed to build router: %v", err)
	}

	recOK := httptest.NewRecorder()
	healthyEngine.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 when all checks pass, got %d", recOK.Code)
	}

	degradedEngine, err := New(testRouterDeps(map[string]ReadinessCheck{
		"postgres": func(_ context.Context) error { return nil },
		"mongodb":  func(_ context.Context) error { return errors.New("connection refused") },
	}))
	if err != nil {
		t.Fatalf("failed to build router: %v", err)
	}

	recFail := httptest.NewRecorder()
	degradedEngine.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recFail.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when any dependency fails, got %d", recFail.Code)
	}
}

func TestUnknownRouteReturnsStandardNotFoundEnvelope(t *testing.T) {
	engine, err := New(testRouterDeps(nil))
	if err != nil {
		t.Fatalf("failed to build router: %v", err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	var env middleware.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON on 404: %v", err)
	}
	if env.Success || env.Error == nil || env.Error.Code != "NOT_FOUND" {
		t.Fatalf("unexpected 404 envelope: %+v", env)
	}
}
