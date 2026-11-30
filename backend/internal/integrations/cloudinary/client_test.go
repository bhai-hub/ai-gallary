package cloudinary

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gallerygo/backend/internal/config"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "test_cloudinary_secret"
	client, err := NewClient(config.CloudinaryConfig{
		CloudName:               "demo-cloud",
		APIKey:                  "123456",
		APISecret:               secret,
		WebhookToleranceSeconds: 7200,
	})
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	rawBody := []byte(`{"notification_type":"upload","public_id":"ai-gallery/u1/p1"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	// Valid SHA-1 webhook signature
	mac1 := hmac.New(sha1.New, []byte(secret))
	mac1.Write(rawBody)
	mac1.Write([]byte(ts))
	sig1 := hex.EncodeToString(mac1.Sum(nil))
	if err := client.VerifyWebhookSignature(rawBody, ts, sig1); err != nil {
		t.Fatalf("expected valid SHA-1 signature, got error: %v", err)
	}

	// Valid SHA-256 webhook signature
	mac256 := hmac.New(sha256.New, []byte(secret))
	mac256.Write(rawBody)
	mac256.Write([]byte(ts))
	sig256 := hex.EncodeToString(mac256.Sum(nil))
	if err := client.VerifyWebhookSignature(rawBody, ts, sig256); err != nil {
		t.Fatalf("expected valid SHA-256 signature, got error: %v", err)
	}

	// Tampered body fails
	if err := client.VerifyWebhookSignature([]byte(`{"tampered":true}`), ts, sig256); err == nil {
		t.Fatal("expected signature verification to fail for tampered body")
	}

	// Expired timestamp fails
	oldTS := strconv.FormatInt(time.Now().Add(-3*time.Hour).Unix(), 10)
	macOld := hmac.New(sha256.New, []byte(secret))
	macOld.Write(rawBody)
	macOld.Write([]byte(oldTS))
	if err := client.VerifyWebhookSignature(rawBody, oldTS, hex.EncodeToString(macOld.Sum(nil))); err == nil {
		t.Fatal("expected expired timestamp to fail")
	}
}

func TestVerifyUploadResponseSignature(t *testing.T) {
	secret := "test_cloudinary_secret"
	client, err := NewClient(config.CloudinaryConfig{
		CloudName: "demo-cloud",
		APIKey:    "123456",
		APISecret: secret,
	})
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	publicID := "ai-gallery/u1/p1"
	version := int64(1796040315)
	payload := "public_id=" + publicID + "&version=" + strconv.FormatInt(version, 10) + secret

	sum1 := sha1.Sum([]byte(payload))
	sig1 := hex.EncodeToString(sum1[:])
	if err := client.VerifyUploadResponseSignature(publicID, version, sig1); err != nil {
		t.Fatalf("expected valid SHA-1 response signature, got error: %v", err)
	}
	// Case-insensitive hex should also pass.
	if err := client.VerifyUploadResponseSignature(publicID, version, strings.ToUpper(sig1)); err != nil {
		t.Fatalf("expected uppercase SHA-1 response signature to verify, got error: %v", err)
	}

	sum256 := sha256.Sum256([]byte(payload))
	sig256 := hex.EncodeToString(sum256[:])
	if err := client.VerifyUploadResponseSignature(publicID, version, sig256); err != nil {
		t.Fatalf("expected valid SHA-256 response signature, got error: %v", err)
	}

	// Tampered version or public_id fails.
	if err := client.VerifyUploadResponseSignature(publicID, version+1, sig1); err == nil {
		t.Fatal("expected tampered version to fail verification")
	}
	if err := client.VerifyUploadResponseSignature("ai-gallery/u1/other", version, sig1); err == nil {
		t.Fatal("expected tampered public_id to fail verification")
	}
	if err := client.VerifyUploadResponseSignature(publicID, version, "deadbeef"); err == nil {
		t.Fatal("expected invalid digest length to fail verification")
	}
}

func TestValidateAndBuildEditTransformation(t *testing.T) {
	rotate := 90
	bright := 15
	w := 1200

	tr, err := ValidateAndBuildEditTransformation(EditOptions{
		Crop:           &CropRect{X: 10, Y: 20, Width: 400, Height: 300},
		Width:          &w,
		Rotate:         &rotate,
		FlipHorizontal: true,
		Brightness:     &bright,
		Filter:         "vignette",
		Enhance:        true,
	})
	if err != nil {
		t.Fatalf("expected valid transform, got error: %v", err)
	}
	for _, expected := range []string{"c_crop,x_10,y_20,w_400,h_300", "c_limit,w_1200", "a_90", "a_hflip", "e_brightness:15", "e_vignette:40", "e_improve:outdoor"} {
		if !strings.Contains(tr, expected) {
			t.Errorf("expected transform %q to contain %q", tr, expected)
		}
	}

	// Reject unsupported filter / injection attempt
	if _, err := ValidateAndBuildEditTransformation(EditOptions{Filter: "sepia/fl_script"}); err == nil {
		t.Fatal("expected unsupported filter to be rejected")
	}
	badBright := 200
	if _, err := ValidateAndBuildEditTransformation(EditOptions{Brightness: &badBright}); err == nil {
		t.Fatal("expected out-of-range brightness to be rejected")
	}
}
