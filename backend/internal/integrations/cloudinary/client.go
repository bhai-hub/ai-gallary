package cloudinary

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/cloudinary/cloudinary-go/v2/transformation"
	"github.com/gallerygo/backend/internal/config"
)

var ErrNotConfigured = errors.New("cloudinary integration is not configured")

const maxAnalysisImageBytes = 10 * 1024 * 1024 // 10 MiB cap for AI analysis download

// Client manages signed uploads, webhook signature verification, authenticated CDN URLs,
// non-destructive edit transformation validation, and asset deletion.
type Client struct {
	cld        *cloudinary.Cloudinary
	cfg        config.CloudinaryConfig
	httpClient *http.Client
}

// SignedUploadParams contains parameters returned to the frontend for direct-to-Cloudinary upload.
type SignedUploadParams struct {
	UploadURL       string `json:"upload_url"`
	CloudName       string `json:"cloud_name"`
	APIKey          string `json:"api_key"`
	Timestamp       string `json:"timestamp"`
	Signature       string `json:"signature"`
	Folder          string `json:"folder"`
	PublicID        string `json:"public_id"`
	DeliveryType    string `json:"type"`
	Context         string `json:"context"`
	NotificationURL string `json:"notification_url,omitempty"`
}

// DeliveryURLs provides signed, responsive URLs for authenticated Cloudinary assets.
type DeliveryURLs struct {
	Thumbnail string `json:"thumbnail"`
	Preview   string `json:"preview"`
	Original  string `json:"original"`
	Download  string `json:"download"`
	Edited    string `json:"edited,omitempty"`
}

// EditOptions defines safe, bounded parameters for non-destructive Cloudinary transformations.
type EditOptions struct {
	Crop             *CropRect `json:"crop,omitempty"`
	Rotate           *int      `json:"rotate,omitempty"`
	FlipHorizontal   bool      `json:"flip_horizontal,omitempty"`
	FlipVertical     bool      `json:"flip_vertical,omitempty"`
	Width            *int      `json:"width,omitempty"`
	Height           *int      `json:"height,omitempty"`
	Brightness       *int      `json:"brightness,omitempty"`
	Contrast         *int      `json:"contrast,omitempty"`
	Saturation       *int      `json:"saturation,omitempty"`
	Grayscale        bool      `json:"grayscale,omitempty"`
	Blur             *int      `json:"blur,omitempty"`
	Sharpen          *int      `json:"sharpen,omitempty"`
	Filter           string    `json:"filter,omitempty"`
	Enhance          bool      `json:"enhance,omitempty"`
	BackgroundRemove bool      `json:"background_remove,omitempty"`
}

// CropRect specifies pixel/relative crop dimensions.
type CropRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// NewClient initializes the Cloudinary v2 Go SDK from configuration.
func NewClient(cfg config.CloudinaryConfig) (*Client, error) {
	if !cfg.IsConfigured() {
		return &Client{cfg: cfg}, nil
	}

	cld, err := cloudinary.NewFromParams(cfg.CloudName, cfg.APIKey, cfg.APISecret)
	if err != nil {
		return nil, fmt.Errorf("initialize cloudinary sdk: %w", err)
	}
	cld.Config.URL.Secure = true
	cld.Config.URL.SignURL = true

	return &Client{
		cld: cld,
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}, nil
}

// IsConfigured reports whether Cloudinary credentials are available.
func (c *Client) IsConfigured() bool {
	return c != nil && c.cld != nil && c.cfg.IsConfigured()
}

// GenerateUploadSignature signs direct upload parameters for a user-scoped authenticated asset.
func (c *Client) GenerateUploadSignature(
	ownerID string,
	photoID string,
	publicID string,
	sha256Checksum string,
	notificationURL string,
) (*SignedUploadParams, error) {
	if !c.IsConfigured() {
		return nil, ErrNotConfigured
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	folder := fmt.Sprintf("%s/%s", strings.Trim(c.cfg.UploadFolder, "/"), ownerID)
	contextVal := fmt.Sprintf("owner_id=%s|photo_id=%s", ownerID, photoID)
	if sha256Checksum != "" {
		contextVal += "|sha256=" + sha256Checksum
	}

	params := url.Values{}
	params.Set("context", contextVal)
	params.Set("folder", folder)
	params.Set("public_id", publicID)
	params.Set("timestamp", timestamp)
	params.Set("type", "authenticated")
	if notificationURL != "" {
		params.Set("notification_url", notificationURL)
	}

	sig, err := api.SignParameters(params, c.cfg.APISecret)
	if err != nil {
		return nil, fmt.Errorf("sign cloudinary upload parameters: %w", err)
	}

	return &SignedUploadParams{
		UploadURL:       fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/upload", c.cfg.CloudName),
		CloudName:       c.cfg.CloudName,
		APIKey:          c.cfg.APIKey,
		Timestamp:       timestamp,
		Signature:       sig,
		Folder:          folder,
		PublicID:        publicID,
		DeliveryType:    "authenticated",
		Context:         contextVal,
		NotificationURL: notificationURL,
	}, nil
}

// VerifyUploadResponseSignature validates Cloudinary's direct-upload callback signature
// over public_id and version without injecting a timestamp parameter.
func (c *Client) VerifyUploadResponseSignature(publicID string, version int64, signature string) error {
	if !c.IsConfigured() {
		return ErrNotConfigured
	}
	sigHex := strings.ToLower(strings.TrimSpace(signature))
	if publicID == "" || version <= 0 || sigHex == "" {
		return errors.New("missing public_id, version, or signature")
	}

	payload := fmt.Sprintf("public_id=%s&version=%d%s", publicID, version, c.cfg.APISecret)
	var expectedHex string
	switch len(sigHex) {
	case 40:
		sum := sha1.Sum([]byte(payload))
		expectedHex = hex.EncodeToString(sum[:])
	case 64:
		sum := sha256.Sum256([]byte(payload))
		expectedHex = hex.EncodeToString(sum[:])
	default:
		return errors.New("unsupported upload response signature digest length")
	}

	if subtle.ConstantTimeCompare([]byte(expectedHex), []byte(sigHex)) != 1 {
		return errors.New("invalid upload response signature")
	}
	return nil
}

// VerifyWebhookSignature validates X-Cld-Timestamp replay window and X-Cld-Signature HMAC over raw request body.
func (c *Client) VerifyWebhookSignature(rawBody []byte, timestampHeader, signatureHeader string) error {
	if !c.IsConfigured() {
		return ErrNotConfigured
	}
	if timestampHeader == "" || signatureHeader == "" {
		return errors.New("missing X-Cld-Timestamp or X-Cld-Signature header")
	}

	reqTS, err := strconv.ParseInt(strings.TrimSpace(timestampHeader), 10, 64)
	if err != nil {
		return errors.New("invalid X-Cld-Timestamp header")
	}

	tolerance := c.cfg.WebhookToleranceSeconds
	if tolerance <= 0 {
		tolerance = 7200
	}
	nowTS := time.Now().Unix()
	if nowTS-reqTS > tolerance || reqTS-nowTS > 300 {
		return errors.New("webhook timestamp outside acceptable tolerance window")
	}

	sigHex := strings.ToLower(strings.TrimSpace(signatureHeader))
	payload := make([]byte, 0, len(rawBody)+len(timestampHeader))
	payload = append(payload, rawBody...)
	payload = append(payload, []byte(timestampHeader)...)

	// Cloudinary sends SHA-1 hex (40 chars) by default or SHA-256 hex (64 chars) when enabled.
	var expectedMAC []byte
	switch len(sigHex) {
	case 64:
		mac := hmac.New(sha256.New, []byte(c.cfg.APISecret))
		mac.Write(payload)
		expectedMAC = mac.Sum(nil)
	case 40:
		mac := hmac.New(sha1.New, []byte(c.cfg.APISecret))
		mac.Write(payload)
		expectedMAC = mac.Sum(nil)
	default:
		return errors.New("unsupported webhook signature digest length")
	}

	expectedHex := hex.EncodeToString(expectedMAC)
	if subtle.ConstantTimeCompare([]byte(expectedHex), []byte(sigHex)) != 1 {
		return errors.New("invalid webhook signature")
	}

	return nil
}

// BuildDeliveryURLs generates signed, responsive Cloudinary delivery URLs for private/authenticated photos.
func (c *Client) BuildDeliveryURLs(publicID, deliveryType string, version int64, editedTransform string) DeliveryURLs {
	if !c.IsConfigured() || publicID == "" {
		return DeliveryURLs{}
	}
	if deliveryType == "" {
		deliveryType = "authenticated"
	}

	thumb := c.signURL(publicID, deliveryType, version, combineTransform(editedTransform, "c_limit,w_640,f_auto,q_auto"))
	preview := c.signURL(publicID, deliveryType, version, combineTransform(editedTransform, "c_limit,w_1800,f_auto,q_auto"))
	original := c.signURL(publicID, deliveryType, version, "f_auto,q_auto")
	download := c.signURL(publicID, deliveryType, version, combineTransform(editedTransform, "fl_attachment"))

	var edited string
	if editedTransform != "" {
		edited = c.signURL(publicID, deliveryType, version, editedTransform+"/f_auto,q_auto")
	}

	return DeliveryURLs{
		Thumbnail: thumb,
		Preview:   preview,
		Original:  original,
		Download:  download,
		Edited:    edited,
	}
}

// BuildCustomSignedURL builds a signed URL for an explicitly validated transformation string (used by editor preview).
func (c *Client) BuildCustomSignedURL(publicID, deliveryType string, version int64, transform string) string {
	if !c.IsConfigured() || publicID == "" {
		return ""
	}
	if deliveryType == "" {
		deliveryType = "authenticated"
	}
	return c.signURL(publicID, deliveryType, version, combineTransform(transform, "f_auto,q_auto"))
}

func (c *Client) signURL(publicID, deliveryType string, version int64, transform string) string {
	img, err := c.cld.Image(publicID)
	if err != nil {
		return ""
	}
	img.Config.URL.Secure = true
	img.Config.URL.SignURL = true
	img.DeliveryType = api.DeliveryType(deliveryType)
	if version > 0 {
		img.Version = int(version)
	}
	if transform != "" {
		img.Transformation = transformation.RawTransformation(transform)
	}
	out, err := img.String()
	if err != nil {
		return ""
	}
	return out
}

// DownloadAnalysisDerivative fetches a bounded-resolution JPEG from our own Cloudinary cloud for Gemini analysis.
func (c *Client) DownloadAnalysisDerivative(ctx context.Context, publicID, deliveryType string, version int64) ([]byte, string, error) {
	if !c.IsConfigured() {
		return nil, "", ErrNotConfigured
	}
	if deliveryType == "" {
		deliveryType = "authenticated"
	}

	targetURL := c.signURL(publicID, deliveryType, version, "c_limit,w_1280,h_1280,f_jpg,q_85")
	if targetURL == "" {
		return nil, "", errors.New("failed to sign analysis derivative URL")
	}

	parsed, err := url.Parse(targetURL)
	if err != nil || parsed.Scheme != "https" || !strings.HasSuffix(parsed.Hostname(), "cloudinary.com") {
		return nil, "", errors.New("refused non-cloudinary download URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("cloudinary derivative fetch failed with HTTP %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, maxAnalysisImageBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxAnalysisImageBytes {
		return nil, "", errors.New("analysis derivative exceeded maximum allowed bytes")
	}

	mimeType := resp.Header.Get("Content-Type")
	if mimeType == "" || !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/jpeg"
	}
	return data, mimeType, nil
}

// DestroyAsset permanently deletes a single Cloudinary asset and invalidates CDN caches.
func (c *Client) DestroyAsset(ctx context.Context, publicID, deliveryType string) error {
	if !c.IsConfigured() {
		return ErrNotConfigured
	}
	if deliveryType == "" {
		deliveryType = "authenticated"
	}
	invalidate := true
	res, err := c.cld.Upload.Destroy(ctx, uploader.DestroyParams{
		PublicID:     publicID,
		Type:         deliveryType,
		ResourceType: "image",
		Invalidate:   &invalidate,
	})
	if err != nil {
		return err
	}
	if res.Result != "ok" && res.Result != "not found" {
		return fmt.Errorf("cloudinary destroy returned %q", res.Result)
	}
	return nil
}

// ValidateAndBuildEditTransformation validates user-supplied editor parameters and serializes a safe Cloudinary transform chain.
func ValidateAndBuildEditTransformation(opts EditOptions) (string, error) {
	var parts []string

	if opts.Crop != nil {
		if opts.Crop.Width <= 0 || opts.Crop.Height <= 0 || opts.Crop.X < 0 || opts.Crop.Y < 0 {
			return "", errors.New("invalid crop rectangle")
		}
		parts = append(parts, fmt.Sprintf("c_crop,x_%d,y_%d,w_%d,h_%d", opts.Crop.X, opts.Crop.Y, opts.Crop.Width, opts.Crop.Height))
	}

	if opts.Width != nil || opts.Height != nil {
		var resize []string
		resize = append(resize, "c_limit")
		if opts.Width != nil {
			if *opts.Width < 16 || *opts.Width > 8000 {
				return "", errors.New("width must be between 16 and 8000")
			}
			resize = append(resize, fmt.Sprintf("w_%d", *opts.Width))
		}
		if opts.Height != nil {
			if *opts.Height < 16 || *opts.Height > 8000 {
				return "", errors.New("height must be between 16 and 8000")
			}
			resize = append(resize, fmt.Sprintf("h_%d", *opts.Height))
		}
		parts = append(parts, strings.Join(resize, ","))
	}

	if opts.Rotate != nil {
		if *opts.Rotate < -360 || *opts.Rotate > 360 {
			return "", errors.New("rotation must be between -360 and 360 degrees")
		}
		if *opts.Rotate != 0 {
			parts = append(parts, fmt.Sprintf("a_%d", *opts.Rotate))
		}
	}

	if opts.FlipHorizontal {
		parts = append(parts, "a_hflip")
	}
	if opts.FlipVertical {
		parts = append(parts, "a_vflip")
	}

	if opts.Brightness != nil && *opts.Brightness != 0 {
		if *opts.Brightness < -99 || *opts.Brightness > 100 {
			return "", errors.New("brightness must be between -99 and 100")
		}
		parts = append(parts, fmt.Sprintf("e_brightness:%d", *opts.Brightness))
	}

	if opts.Contrast != nil && *opts.Contrast != 0 {
		if *opts.Contrast < -100 || *opts.Contrast > 100 {
			return "", errors.New("contrast must be between -100 and 100")
		}
		parts = append(parts, fmt.Sprintf("e_contrast:%d", *opts.Contrast))
	}

	if opts.Saturation != nil && *opts.Saturation != 0 {
		if *opts.Saturation < -100 || *opts.Saturation > 100 {
			return "", errors.New("saturation must be between -100 and 100")
		}
		parts = append(parts, fmt.Sprintf("e_saturation:%d", *opts.Saturation))
	}

	if opts.Grayscale {
		parts = append(parts, "e_grayscale")
	}

	if opts.Blur != nil && *opts.Blur > 0 {
		if *opts.Blur > 2000 {
			return "", errors.New("blur must be between 1 and 2000")
		}
		parts = append(parts, fmt.Sprintf("e_blur:%d", *opts.Blur))
	}

	if opts.Sharpen != nil && *opts.Sharpen > 0 {
		if *opts.Sharpen > 2000 {
			return "", errors.New("sharpen must be between 1 and 2000")
		}
		parts = append(parts, fmt.Sprintf("e_sharpen:%d", *opts.Sharpen))
	}

	if opts.Filter != "" && opts.Filter != "none" {
		allowedFilters := map[string]string{
			"sepia":         "e_sepia:80",
			"vignette":      "e_vignette:40",
			"auto_color":    "e_auto_color",
			"auto_contrast": "e_auto_contrast",
			"vibrance":      "e_vibrance:50",
			"art_incognito": "e_art:incognito",
			"art_aurora":    "e_art:aurora",
		}
		mapped, ok := allowedFilters[strings.ToLower(strings.TrimSpace(opts.Filter))]
		if !ok {
			return "", fmt.Errorf("unsupported filter %q", opts.Filter)
		}
		parts = append(parts, mapped)
	}

	if opts.Enhance {
		parts = append(parts, "e_improve:outdoor")
	}
	if opts.BackgroundRemove {
		parts = append(parts, "e_background_removal")
	}

	return strings.Join(parts, "/"), nil
}

func combineTransform(prefix, suffix string) string {
	switch {
	case prefix == "" && suffix == "":
		return ""
	case prefix == "":
		return suffix
	case suffix == "":
		return prefix
	default:
		return prefix + "/" + suffix
	}
}
