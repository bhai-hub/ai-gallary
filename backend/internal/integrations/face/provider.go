package face

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gallerygo/backend/internal/config"
)

var ErrProviderNotConfigured = errors.New("biometric face recognition provider is not configured")

// DetectedFace represents a detected face region and optional embedding returned by a dedicated biometric model.
type DetectedFace struct {
	BoxX       float32   `json:"box_x"`
	BoxY       float32   `json:"box_y"`
	BoxW       float32   `json:"box_w"`
	BoxH       float32   `json:"box_h"`
	Confidence float32   `json:"confidence"`
	Embedding  []float32 `json:"embedding"`
}

// Provider defines the contract for dedicated facial detection and embedding engines (never Gemini).
type Provider interface {
	Name() string
	IsConfigured() bool
	DetectAndEmbed(ctx context.Context, imageBytes []byte) ([]DetectedFace, error)
}

// DisabledProvider gracefully reports that biometric grouping is unconfigured without fabricating results.
type DisabledProvider struct{}

func (DisabledProvider) Name() string       { return "unconfigured" }
func (DisabledProvider) IsConfigured() bool { return false }
func (DisabledProvider) DetectAndEmbed(_ context.Context, _ []byte) ([]DetectedFace, error) {
	return nil, ErrProviderNotConfigured
}

// HTTPProvider calls a user-configured dedicated face-embedding microservice (e.g. InsightFace / CompreFace).
type HTTPProvider struct {
	name       string
	endpoint   string
	apiKey     string
	httpClient *http.Client
}

// NewProvider builds the configured facial recognition provider or returns DisabledProvider when unconfigured.
func NewProvider(cfg config.FeatureConfig) (Provider, error) {
	if !cfg.IsFaceConfigured() {
		return DisabledProvider{}, nil
	}

	parsed, err := url.Parse(cfg.FaceRecognitionAPIURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid FACE_RECOGNITION_API_URL %q", cfg.FaceRecognitionAPIURL)
	}

	return &HTTPProvider{
		name:     cfg.FaceRecognitionProvider,
		endpoint: cfg.FaceRecognitionAPIURL,
		apiKey:   cfg.FaceRecognitionAPIKey,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}, nil
}

func (p *HTTPProvider) Name() string       { return p.name }
func (p *HTTPProvider) IsConfigured() bool { return true }

func (p *HTTPProvider) DetectAndEmbed(ctx context.Context, imageBytes []byte) ([]DetectedFace, error) {
	payload, err := json.Marshal(map[string]any{
		"image_bytes": imageBytes,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("X-API-Key", p.apiKey)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("face provider returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Faces []DetectedFace `json:"faces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.Faces, nil
}
