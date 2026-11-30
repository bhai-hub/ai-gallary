package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

// Config holds all strongly-typed configuration values for the API and worker processes.
type Config struct {
	App        AppConfig
	Server     ServerConfig
	CORS       CORSConfig
	RateLimit  RateLimitConfig
	Postgres   PostgresConfig
	MongoDB    MongoDBConfig
	Firebase   FirebaseConfig
	Cloudinary CloudinaryConfig
	Gemini     GeminiConfig
	Worker     WorkerConfig
	Storage    StorageConfig
	Search     SearchConfig
	Sharing    SharingConfig
	Features   FeatureConfig
}

// AppConfig defines general service metadata and logging behavior.
type AppConfig struct {
	Name        string
	Env         string
	Version     string
	AppURL      string
	FrontendURL string
	LogLevel    string
	LogFormat   string
}

// ServerConfig defines HTTP listener settings and timeouts.
type ServerConfig struct {
	Port            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	TrustedProxies  []string
}

// CORSConfig defines allowed cross-origin browser settings.
type CORSConfig struct {
	AllowedOrigins []string
}

// RateLimitConfig controls per-client request throttling.
type RateLimitConfig struct {
	Requests      int
	WindowSeconds int
	Burst         int
}

// PostgresConfig holds Neon PostgreSQL connection pool parameters.
type PostgresConfig struct {
	DatabaseURL     string
	DirectURL       string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// MongoDBConfig holds MongoDB Atlas connection parameters.
type MongoDBConfig struct {
	URI      string
	Database string
}

// FirebaseConfig holds Firebase Admin SDK verification configuration.
// Precedence: CredentialsJSON > CredentialsFile > (ProjectID + ClientEmail + PrivateKey).
type FirebaseConfig struct {
	ProjectID       string
	ClientEmail     string
	PrivateKey      string
	CredentialsFile string
	CredentialsJSON string
}

// CloudinaryConfig holds media storage, upload signing, and webhook verification settings.
// Precedence: explicit CLOUDINARY_CLOUD_NAME/API_KEY/API_SECRET override values parsed from CLOUDINARY_URL.
type CloudinaryConfig struct {
	URL                     string
	CloudName               string
	APIKey                  string
	APISecret               string
	UploadFolder            string
	WebhookToleranceSeconds int64
}

// GeminiConfig holds Google Gemini model and embedding parameters.
type GeminiConfig struct {
	APIKey                string
	VisionModel           string
	AssistantModel        string
	EmbeddingModel        string
	EmbeddingDimensions   int32
	RequestTimeout        time.Duration
	MaxConcurrentRequests int
}

// WorkerConfig controls background AI and cleanup job execution.
type WorkerConfig struct {
	Enabled      bool
	Concurrency  int
	PollInterval time.Duration
	MaxRetries   int
	JobTimeout   time.Duration
}

// StorageConfig defines upload, quota, and trash retention policies.
type StorageConfig struct {
	DefaultQuotaBytes    int64
	MaxUploadSizeBytes   int64
	MaxBatchUploadFiles  int
	UploadReservationTTL time.Duration
	TrashRetentionDays   int
}

// SearchConfig configures hybrid semantic + FTS search behavior.
type SearchConfig struct {
	DefaultLimit        int
	MaxLimit            int
	SimilarityThreshold float64
}

// SharingConfig configures signed sharing tokens and link defaults.
type SharingConfig struct {
	TokenSecret        string
	DefaultExpiryHours int
}

// FeatureConfig toggles optional AI and biometric modules.
type FeatureConfig struct {
	AIAssistantEnabled        bool
	AIImageAnalysisEnabled    bool
	DuplicateDetectionEnabled bool
	FaceRecognitionEnabled    bool
	FaceRecognitionProvider   string
	FaceRecognitionAPIURL     string
	FaceRecognitionAPIKey     string
}

// Load reads environment variables (loading .env automatically in non-production environments),
// applies safe defaults, and validates the resulting configuration.
func Load() (*Config, error) {
	if env := strings.TrimSpace(os.Getenv("APP_ENV")); env != EnvProduction {
		_ = godotenv.Load()
	}

	visionModel := getEnvFirst([]string{"GEMINI_MODEL", "GEMINI_VISION_MODEL"}, "gemini-3.5-flash")
	assistantModel := getEnvFirst([]string{"GEMINI_ASSISTANT_MODEL", "GEMINI_MODEL"}, visionModel)

	maxUploadBytes := getEnvInt64("MAX_UPLOAD_FILE_SIZE_BYTES", 0)
	if maxUploadBytes <= 0 {
		maxUploadMB := getEnvInt64("MAX_UPLOAD_SIZE_MB", 25)
		maxUploadBytes = maxUploadMB * 1024 * 1024
	}

	rateRequests := getEnvInt("RATE_LIMIT_REQUESTS", 0)
	if rateRequests <= 0 {
		rateRequests = getEnvInt("RATE_LIMIT_REQUESTS_PER_MINUTE", 100)
	}
	rateWindow := getEnvInt("RATE_LIMIT_WINDOW_SECONDS", 60)
	rateBurst := getEnvInt("RATE_LIMIT_BURST", 30)

	cldCfg := CloudinaryConfig{
		URL:                     strings.TrimSpace(os.Getenv("CLOUDINARY_URL")),
		CloudName:               strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME")),
		APIKey:                  strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY")),
		APISecret:               strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET")),
		UploadFolder:            getEnvFirst([]string{"CLOUDINARY_FOLDER", "CLOUDINARY_UPLOAD_FOLDER"}, "ai-gallery"),
		WebhookToleranceSeconds: int64(getEnvInt("CLOUDINARY_WEBHOOK_TOLERANCE_SECONDS", 7200)),
	}
	if cldCfg.URL != "" {
		if parsed, err := url.Parse(cldCfg.URL); err == nil && parsed.Scheme == "cloudinary" {
			if cldCfg.CloudName == "" {
				cldCfg.CloudName = parsed.Host
			}
			if parsed.User != nil {
				if cldCfg.APIKey == "" {
					cldCfg.APIKey = parsed.User.Username()
				}
				if pass, ok := parsed.User.Password(); ok && cldCfg.APISecret == "" {
					cldCfg.APISecret = pass
				}
			}
		}
	}

	appEnv := strings.ToLower(getEnvString("APP_ENV", EnvDevelopment))
	onRender := strings.TrimSpace(os.Getenv("RENDER")) != "" || strings.TrimSpace(os.Getenv("RENDER_EXTERNAL_URL")) != ""

	defaultFrontendURL := "http://localhost:3000"
	if appEnv == EnvProduction || appEnv == EnvStaging || onRender {
		defaultFrontendURL = "https://ai-gallar.vercel.app"
	}

	defaultAppURL := "http://localhost:8080"
	if renderExt := strings.TrimSpace(os.Getenv("RENDER_EXTERNAL_URL")); renderExt != "" {
		defaultAppURL = renderExt
	} else if appEnv == EnvProduction {
		defaultAppURL = "https://ai-gallary.onrender.com"
	}

	corsOrigins := splitCSV(getEnvString("CORS_ALLOWED_ORIGINS", "http://localhost:3000,https://ai-gallar.vercel.app"))
	frontendURL := getEnvString("FRONTEND_URL", defaultFrontendURL)
	if frontendURL != "" && !slices.Contains(corsOrigins, frontendURL) {
		corsOrigins = append(corsOrigins, frontendURL)
	}

	cfg := &Config{
		App: AppConfig{
			Name:        getEnvString("APP_NAME", "AI Gallery"),
			Env:         appEnv,
			Version:     getEnvString("APP_VERSION", "1.0.0"),
			AppURL:      getEnvString("APP_URL", defaultAppURL),
			FrontendURL: frontendURL,
			LogLevel:    strings.ToLower(getEnvString("LOG_LEVEL", "info")),
			LogFormat:   strings.ToLower(getEnvString("LOG_FORMAT", "json")),
		},
		Server: ServerConfig{
			Port:            getEnvString("PORT", "8080"),
			ReadTimeout:     time.Duration(getEnvInt("READ_TIMEOUT_SECONDS", 15)) * time.Second,
			WriteTimeout:    time.Duration(getEnvInt("WRITE_TIMEOUT_SECONDS", 60)) * time.Second,
			IdleTimeout:     time.Duration(getEnvInt("IDLE_TIMEOUT_SECONDS", 60)) * time.Second,
			ShutdownTimeout: time.Duration(getEnvInt("SHUTDOWN_TIMEOUT_SECONDS", 15)) * time.Second,
			TrustedProxies:  splitCSV(os.Getenv("TRUSTED_PROXIES")),
		},
		CORS: CORSConfig{
			AllowedOrigins: corsOrigins,
		},
		RateLimit: RateLimitConfig{
			Requests:      rateRequests,
			WindowSeconds: rateWindow,
			Burst:         rateBurst,
		},
		Postgres: PostgresConfig{
			DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
			DirectURL:       strings.TrimSpace(os.Getenv("DATABASE_DIRECT_URL")),
			MaxConns:        int32(getEnvIntFirst([]string{"DB_MAX_CONNECTIONS", "DB_MAX_CONNS"}, 10)),
			MinConns:        int32(getEnvIntFirst([]string{"DB_MIN_CONNECTIONS", "DB_MIN_CONNS"}, 2)),
			MaxConnLifetime: time.Duration(getEnvInt("DB_MAX_CONN_LIFETIME_MINUTES", 30)) * time.Minute,
			MaxConnIdleTime: time.Duration(getEnvInt("DB_MAX_CONN_IDLE_MINUTES", 5)) * time.Minute,
		},
		MongoDB: MongoDBConfig{
			URI:      strings.TrimSpace(os.Getenv("MONGODB_URI")),
			Database: getEnvString("MONGODB_DATABASE", "ai_gallery"),
		},
		Firebase: FirebaseConfig{
			ProjectID:       strings.TrimSpace(os.Getenv("FIREBASE_PROJECT_ID")),
			ClientEmail:     strings.TrimSpace(os.Getenv("FIREBASE_CLIENT_EMAIL")),
			PrivateKey:      strings.ReplaceAll(strings.TrimSpace(os.Getenv("FIREBASE_PRIVATE_KEY")), `\n`, "\n"),
			CredentialsFile: strings.TrimSpace(os.Getenv("FIREBASE_CREDENTIALS_FILE")),
			CredentialsJSON: strings.TrimSpace(os.Getenv("FIREBASE_CREDENTIALS_JSON")),
		},
		Cloudinary: cldCfg,
		Gemini: GeminiConfig{
			APIKey:                strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
			VisionModel:           visionModel,
			AssistantModel:        assistantModel,
			EmbeddingModel:        getEnvString("GEMINI_EMBEDDING_MODEL", "gemini-embedding-001"),
			EmbeddingDimensions:   int32(getEnvInt("GEMINI_EMBEDDING_DIMENSIONS", 768)),
			RequestTimeout:        time.Duration(getEnvIntFirst([]string{"GEMINI_TIMEOUT_SECONDS", "GEMINI_REQUEST_TIMEOUT_SECONDS"}, 60)) * time.Second,
			MaxConcurrentRequests: getEnvInt("GEMINI_MAX_CONCURRENT_REQUESTS", 2),
		},
		Worker: WorkerConfig{
			Enabled:      getEnvBool("WORKER_ENABLED", true),
			Concurrency:  getEnvInt("WORKER_CONCURRENCY", 2),
			PollInterval: time.Duration(getEnvInt("WORKER_POLL_INTERVAL_SECONDS", 10)) * time.Second,
			MaxRetries:   getEnvInt("WORKER_MAX_RETRIES", 5),
			JobTimeout:   time.Duration(getEnvInt("WORKER_JOB_TIMEOUT_SECONDS", 120)) * time.Second,
		},
		Storage: StorageConfig{
			DefaultQuotaBytes:    getEnvInt64First([]string{"DEFAULT_STORAGE_LIMIT_BYTES", "DEFAULT_STORAGE_QUOTA_BYTES"}, 1024*1024*1024),
			MaxUploadSizeBytes:   maxUploadBytes,
			MaxBatchUploadFiles:  getEnvInt("MAX_BATCH_UPLOAD_FILES", 50),
			UploadReservationTTL: time.Duration(getEnvInt("UPLOAD_RESERVATION_TTL_MINUTES", 30)) * time.Minute,
			TrashRetentionDays:   getEnvInt("TRASH_RETENTION_DAYS", 30),
		},
		Search: SearchConfig{
			DefaultLimit:        getEnvInt("SEARCH_DEFAULT_LIMIT", 30),
			MaxLimit:            getEnvInt("SEARCH_MAX_LIMIT", 100),
			SimilarityThreshold: getEnvFloat("SEARCH_SIMILARITY_THRESHOLD", 0.45),
		},
		Sharing: SharingConfig{
			TokenSecret:        strings.TrimSpace(os.Getenv("SHARE_TOKEN_SECRET")),
			DefaultExpiryHours: getEnvInt("DEFAULT_SHARE_EXPIRY_HOURS", 168),
		},
		Features: FeatureConfig{
			AIAssistantEnabled:        getEnvBool("AI_ASSISTANT_ENABLED", true),
			AIImageAnalysisEnabled:    getEnvBool("AI_IMAGE_ANALYSIS_ENABLED", true),
			DuplicateDetectionEnabled: getEnvBool("DUPLICATE_DETECTION_ENABLED", true),
			FaceRecognitionEnabled:    getEnvBool("FACE_RECOGNITION_ENABLED", false),
			FaceRecognitionProvider:   strings.TrimSpace(os.Getenv("FACE_RECOGNITION_PROVIDER")),
			FaceRecognitionAPIURL:     strings.TrimSpace(os.Getenv("FACE_RECOGNITION_API_URL")),
			FaceRecognitionAPIKey:     strings.TrimSpace(os.Getenv("FACE_RECOGNITION_API_KEY")),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks invariants across environments and fails fast on unsafe settings.
func (c *Config) Validate() error {
	var errs []error

	validEnvs := []string{EnvDevelopment, EnvTest, EnvStaging, EnvProduction}
	if !slices.Contains(validEnvs, c.App.Env) {
		errs = append(errs, fmt.Errorf("invalid APP_ENV %q: must be one of %v", c.App.Env, validEnvs))
	}

	port, err := strconv.Atoi(c.Server.Port)
	if err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("invalid PORT %q: must be between 1 and 65535", c.Server.Port))
	}

	if c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server timeouts must be positive"))
	}

	if c.RateLimit.Requests <= 0 || c.RateLimit.WindowSeconds <= 0 || c.RateLimit.Burst <= 0 {
		errs = append(errs, errors.New("rate limit requests, window, and burst must be positive"))
	}

	if c.Postgres.MaxConns <= 0 || c.Postgres.MinConns < 0 || c.Postgres.MinConns > c.Postgres.MaxConns {
		errs = append(errs, errors.New("invalid database pool sizing: ensure 0 <= DB_MIN_CONNECTIONS <= DB_MAX_CONNECTIONS and DB_MAX_CONNECTIONS > 0"))
	}

	if c.Gemini.EmbeddingDimensions <= 0 || c.Gemini.EmbeddingDimensions > 3072 {
		errs = append(errs, fmt.Errorf("invalid GEMINI_EMBEDDING_DIMENSIONS %d: must be between 1 and 3072", c.Gemini.EmbeddingDimensions))
	}

	if c.Worker.Concurrency <= 0 || c.Worker.PollInterval <= 0 || c.Worker.MaxRetries < 0 || c.Worker.JobTimeout <= 0 {
		errs = append(errs, errors.New("worker concurrency, poll interval, and job timeout must be positive"))
	}

	if c.Storage.DefaultQuotaBytes <= 0 || c.Storage.MaxUploadSizeBytes <= 0 || c.Storage.TrashRetentionDays < 1 {
		errs = append(errs, errors.New("storage quotas, upload limit, and trash retention days must be positive"))
	}

	if c.Search.DefaultLimit <= 0 || c.Search.MaxLimit < c.Search.DefaultLimit {
		errs = append(errs, errors.New("invalid search pagination bounds"))
	}

	if c.IsStrictEnv() {
		for _, origin := range c.CORS.AllowedOrigins {
			if origin == "*" {
				errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS cannot contain '*' in staging or production"))
			}
		}
		if len(c.CORS.AllowedOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must specify at least one origin in staging or production"))
		}
		if c.Postgres.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required in staging or production"))
		}
		if c.MongoDB.URI == "" {
			errs = append(errs, errors.New("MONGODB_URI is required in staging or production"))
		}
		if !c.Firebase.IsConfigured() {
			errs = append(errs, errors.New("Firebase configuration (FIREBASE_PROJECT_ID + credentials) is required in staging or production"))
		}
		if !c.Cloudinary.IsConfigured() {
			errs = append(errs, errors.New("CLOUDINARY_CLOUD_NAME, CLOUDINARY_API_KEY, and CLOUDINARY_API_SECRET (or CLOUDINARY_URL) are required in staging or production"))
		}
		if c.Gemini.APIKey == "" {
			errs = append(errs, errors.New("GEMINI_API_KEY is required in staging or production"))
		}
	}

	return errors.Join(errs...)
}

// IsProduction returns true when running in production mode.
func (c *Config) IsProduction() bool {
	return c.App.Env == EnvProduction
}

// IsStrictEnv returns true when running in staging or production mode.
func (c *Config) IsStrictEnv() bool {
	return c.App.Env == EnvStaging || c.App.Env == EnvProduction
}

// IsConfigured reports whether Firebase Admin credentials are available.
func (f FirebaseConfig) IsConfigured() bool {
	if f.CredentialsJSON != "" || f.CredentialsFile != "" {
		return true
	}
	return f.ProjectID != "" && f.ClientEmail != "" && f.PrivateKey != ""
}

// ResolveCredentialsJSON returns raw service account JSON bytes when provided inline or via split fields.
func (f FirebaseConfig) ResolveCredentialsJSON() ([]byte, error) {
	if f.CredentialsJSON != "" {
		trimmed := strings.TrimSpace(f.CredentialsJSON)
		if strings.HasPrefix(trimmed, "{") {
			return []byte(trimmed), nil
		}
		decoded, err := base64.StdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, fmt.Errorf("failed to decode base64 FIREBASE_CREDENTIALS_JSON: %w", err)
		}
		return decoded, nil
	}
	if f.ClientEmail != "" && f.PrivateKey != "" && f.ProjectID != "" {
		payload := map[string]string{
			"type":         "service_account",
			"project_id":   f.ProjectID,
			"client_email": f.ClientEmail,
			"private_key":  f.PrivateKey,
		}
		return json.Marshal(payload)
	}
	return nil, nil
}

// IsConfigured reports whether Cloudinary upload signing and delivery are configured.
func (c CloudinaryConfig) IsConfigured() bool {
	return c.CloudName != "" && c.APIKey != "" && c.APISecret != ""
}

// IsConfigured reports whether Gemini AI API access is configured.
func (g GeminiConfig) IsConfigured() bool {
	return g.APIKey != ""
}

// IsConfigured reports whether an external biometric face provider is configured.
func (f FeatureConfig) IsFaceConfigured() bool {
	return f.FaceRecognitionEnabled && f.FaceRecognitionProvider != "" && f.FaceRecognitionAPIURL != ""
}

// LogValue implements slog.LogValuer so logging Config never leaks credentials or connection strings.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("app_name", c.App.Name),
		slog.String("app_env", c.App.Env),
		slog.String("app_version", c.App.Version),
		slog.String("port", c.Server.Port),
		slog.Any("cors_allowed_origins", c.CORS.AllowedOrigins),
		slog.Bool("postgres_configured", c.Postgres.DatabaseURL != ""),
		slog.Bool("mongodb_configured", c.MongoDB.URI != ""),
		slog.Bool("firebase_configured", c.Firebase.IsConfigured()),
		slog.Bool("cloudinary_configured", c.Cloudinary.IsConfigured()),
		slog.Bool("gemini_configured", c.Gemini.IsConfigured()),
		slog.Bool("face_recognition_configured", c.Features.IsFaceConfigured()),
		slog.Int("worker_concurrency", c.Worker.Concurrency),
	)
}

func getEnvString(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		trimmed := strings.TrimSpace(val)
		if trimmed != "" {
			return trimmed
		}
	}
	return fallback
}

func getEnvFirst(keys []string, fallback string) string {
	for _, key := range keys {
		if val, ok := os.LookupEnv(key); ok {
			trimmed := strings.TrimSpace(val)
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvIntFirst(keys []string, fallback int) int {
	for _, key := range keys {
		if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
			if parsed, err := strconv.Atoi(strings.TrimSpace(val)); err == nil {
				return parsed
			}
		}
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvInt64First(keys []string, fallback int64) int64 {
	for _, key := range keys {
		if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
			if parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
				return parsed
			}
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(val))
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
