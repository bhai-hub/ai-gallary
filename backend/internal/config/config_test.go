package config

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestLoadDefaultsInDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("PORT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected development defaults to load cleanly, got error: %v", err)
	}

	if cfg.Server.Port != "8080" {
		t.Fatalf("expected default port 8080, got %s", cfg.Server.Port)
	}
	if cfg.Gemini.EmbeddingDimensions != 768 {
		t.Fatalf("expected default embedding dimensions 768, got %d", cfg.Gemini.EmbeddingDimensions)
	}
	if cfg.IsProduction() {
		t.Fatal("expected IsProduction() to be false in development")
	}
}

func TestValidateRejectsWildcardCORSAndMissingSecretsInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	t.Setenv("FRONTEND_URL", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("MONGODB_URI", "")
	t.Setenv("FIREBASE_PROJECT_ID", "")
	t.Setenv("FIREBASE_CREDENTIALS_JSON", "")
	t.Setenv("FIREBASE_CREDENTIALS_FILE", "")
	t.Setenv("CLOUDINARY_URL", "")
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	t.Setenv("CLOUDINARY_API_KEY", "")
	t.Setenv("CLOUDINARY_API_SECRET", "")
	t.Setenv("GEMINI_API_KEY", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected production validation error for missing secrets and wildcard CORS")
	}

	msg := err.Error()
	for _, expected := range []string{
		"CORS_ALLOWED_ORIGINS",
		"DATABASE_URL",
		"MONGODB_URI",
		"Firebase",
		"CLOUDINARY",
		"GEMINI_API_KEY",
	} {
		if !strings.Contains(msg, expected) {
			t.Errorf("expected error to mention %s, got: %s", expected, msg)
		}
	}
}

func TestValidateAcceptsCompleteProductionConfig(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://aigallery.vercel.app")
	t.Setenv("FRONTEND_URL", "https://aigallery.vercel.app")
	t.Setenv("DATABASE_URL", "postgres://user:pass@host/db?sslmode=require")
	t.Setenv("MONGODB_URI", "mongodb+srv://user:pass@cluster.mongodb.net")
	t.Setenv("FIREBASE_PROJECT_ID", "ai-gallery-prod")
	t.Setenv("FIREBASE_CLIENT_EMAIL", "svc@ai-gallery-prod.iam.gserviceaccount.com")
	t.Setenv("FIREBASE_PRIVATE_KEY", "-----BEGIN PRIVATE KEY-----\\nabc\\n-----END PRIVATE KEY-----")
	t.Setenv("CLOUDINARY_URL", "cloudinary://123456:super-secret@demo")
	t.Setenv("GEMINI_API_KEY", "gemini-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid production config, got error: %v", err)
	}

	if !cfg.IsProduction() || !cfg.IsStrictEnv() {
		t.Fatal("expected IsProduction() and IsStrictEnv() to return true")
	}
	if cfg.Cloudinary.CloudName != "demo" || cfg.Cloudinary.APIKey != "123456" {
		t.Fatalf("expected CLOUDINARY_URL parsing to populate fields, got %+v", cfg.Cloudinary.CloudName)
	}
	if !strings.Contains(cfg.Firebase.PrivateKey, "\n") {
		t.Fatal("expected escaped newlines in FIREBASE_PRIVATE_KEY to be unescaped")
	}
}

func TestLoadUsesDeployedDefaultsOnRender(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("RENDER", "true")
	t.Setenv("APP_URL", "")
	t.Setenv("FRONTEND_URL", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("RENDER_EXTERNAL_URL", "https://ai-gallary.onrender.com")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected Render defaults to load cleanly, got error: %v", err)
	}
	if cfg.App.AppURL != "https://ai-gallary.onrender.com" {
		t.Fatalf("expected AppURL https://ai-gallary.onrender.com, got %s", cfg.App.AppURL)
	}
	if cfg.App.FrontendURL != "https://ai-gallar.vercel.app" {
		t.Fatalf("expected FrontendURL https://ai-gallar.vercel.app, got %s", cfg.App.FrontendURL)
	}
	foundVercel := false
	for _, o := range cfg.CORS.AllowedOrigins {
		if o == "https://ai-gallar.vercel.app" {
			foundVercel = true
			break
		}
	}
	if !foundVercel {
		t.Fatalf("expected CORS allowed origins to contain Vercel origin, got %v", cfg.CORS.AllowedOrigins)
	}
}

func TestLoggerRedactsSensitiveAttributesAndConfigSecrets(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(AppConfig{
		Name:      "ai-gallery-api",
		Env:       EnvDevelopment,
		Version:   "1.0.0",
		LogLevel:  "info",
		LogFormat: "json",
	}, &buf)

	cfg := Config{
		App: AppConfig{Name: "ai-gallery-api", Env: EnvDevelopment, Version: "1.0.0"},
		Server: ServerConfig{
			Port: "8080",
		},
		Postgres: PostgresConfig{
			DatabaseURL: "postgres://secretuser:secretpass@neon.tech/db",
		},
		Cloudinary: CloudinaryConfig{
			CloudName: "my-cloud",
			APISecret: "very-secret-cloudinary-key",
		},
		Gemini: GeminiConfig{
			APIKey: "AIzaSecretGeminiKey",
		},
	}

	logger.Info("config check",
		slog.Any("config", cfg),
		slog.String("authorization", "Bearer eyJhbGciOi..."),
		slog.String("gemini_api_key", "AIzaSecretGeminiKey"),
		slog.String("safe_field", "ok"),
	)

	output := buf.String()
	for _, secret := range []string{"secretpass", "very-secret-cloudinary-key", "AIzaSecretGeminiKey", "eyJhbGciOi"} {
		if strings.Contains(output, secret) {
			t.Fatalf("log output leaked sensitive value %q: %s", secret, output)
		}
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid JSON log line, got error: %v (%s)", err, output)
	}
	if parsed["authorization"] != redactedValue {
		t.Fatalf("expected authorization to be redacted, got %v", parsed["authorization"])
	}
	if parsed["safe_field"] != "ok" {
		t.Fatalf("expected safe_field to be preserved, got %v", parsed["safe_field"])
	}
}
