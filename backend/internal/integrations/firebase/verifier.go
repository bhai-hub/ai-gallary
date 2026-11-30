package firebase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/gallerygo/backend/internal/config"
	"google.golang.org/api/option"
)

var ErrNotConfigured = errors.New("firebase authentication is not configured")

// TokenInfo holds verified identity claims extracted from a Firebase ID token.
type TokenInfo struct {
	UID            string
	Email          string
	EmailVerified  bool
	DisplayName    string
	AvatarURL      string
	SignInProvider string
}

// TokenVerifier defines the authentication verification contract used by middleware and tests.
type TokenVerifier interface {
	IsConfigured() bool
	VerifyIDToken(ctx context.Context, idToken string) (*TokenInfo, error)
	VerifyIDTokenAndCheckRevoked(ctx context.Context, idToken string) (*TokenInfo, error)
}

// Verifier wraps the official Firebase Admin Go SDK auth client.
type Verifier struct {
	client *auth.Client
}

// NewVerifier initializes the Firebase Admin SDK from JSON credentials, file path, or split fields.
// If Firebase credentials are missing in development, it returns a gracefully unconfigured Verifier.
func NewVerifier(ctx context.Context, cfg config.FirebaseConfig) (*Verifier, error) {
	if !cfg.IsConfigured() {
		return &Verifier{client: nil}, nil
	}

	var opts []option.ClientOption
	rawJSON, err := cfg.ResolveCredentialsJSON()
	if err != nil {
		return nil, err
	}

	switch {
	case len(rawJSON) > 0:
		opts = append(opts, option.WithCredentialsJSON(rawJSON))
	case cfg.CredentialsFile != "":
		opts = append(opts, option.WithCredentialsFile(cfg.CredentialsFile))
	}

	var fbCfg *firebase.Config
	if cfg.ProjectID != "" {
		fbCfg = &firebase.Config{ProjectID: cfg.ProjectID}
	}

	app, err := firebase.NewApp(ctx, fbCfg, opts...)
	if err != nil {
		return nil, fmt.Errorf("initialize firebase app: %w", err)
	}

	authClient, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize firebase auth client: %w", err)
	}

	return &Verifier{client: authClient}, nil
}

// IsConfigured reports whether Firebase Admin verification is active.
func (v *Verifier) IsConfigured() bool {
	return v != nil && v.client != nil
}

// VerifyIDToken verifies signature, audience, issuer, and expiration of a Firebase ID token.
func (v *Verifier) VerifyIDToken(ctx context.Context, idToken string) (*TokenInfo, error) {
	if !v.IsConfigured() {
		return nil, ErrNotConfigured
	}
	token, err := v.client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return nil, err
	}
	return mapToken(token), nil
}

// VerifyIDTokenAndCheckRevoked additionally verifies the token has not been revoked.
func (v *Verifier) VerifyIDTokenAndCheckRevoked(ctx context.Context, idToken string) (*TokenInfo, error) {
	if !v.IsConfigured() {
		return nil, ErrNotConfigured
	}
	token, err := v.client.VerifyIDTokenAndCheckRevoked(ctx, idToken)
	if err != nil {
		return nil, err
	}
	return mapToken(token), nil
}

func mapToken(token *auth.Token) *TokenInfo {
	info := &TokenInfo{
		UID:            token.UID,
		SignInProvider: token.Firebase.SignInProvider,
	}
	if email, ok := token.Claims["email"].(string); ok {
		info.Email = strings.TrimSpace(email)
	}
	if verified, ok := token.Claims["email_verified"].(bool); ok {
		info.EmailVerified = verified
	}
	if name, ok := token.Claims["name"].(string); ok {
		info.DisplayName = strings.TrimSpace(name)
	}
	if pic, ok := token.Claims["picture"].(string); ok {
		info.AvatarURL = strings.TrimSpace(pic)
	}
	if info.Email == "" {
		info.Email = token.UID + "@firebase.local"
	}
	return info
}
