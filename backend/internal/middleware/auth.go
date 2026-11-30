package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	fb "github.com/gallerygo/backend/internal/integrations/firebase"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const authUserCtxKey = "auth_user"

// AuthUser represents the verified, database-backed application user attached to each protected request.
type AuthUser struct {
	ID            uuid.UUID  `json:"id"`
	FirebaseUID   string     `json:"firebase_uid"`
	Email         string     `json:"email"`
	EmailVerified bool       `json:"email_verified"`
	DisplayName   string     `json:"display_name"`
	AvatarURL     string     `json:"avatar_url"`
	Role          string     `json:"role"`
	OnboardedAt   *time.Time `json:"onboarded_at,omitempty"`
}

// UserResolver synchronizes or loads the PostgreSQL user record for a verified Firebase token.
type UserResolver interface {
	ResolveFromFirebase(ctx context.Context, info *fb.TokenInfo) (*AuthUser, error)
}

// FirebaseAuth verifies Firebase ID tokens, provisions/loads the local user, and enforces authorization context.
func FirebaseAuth(verifier fb.TokenVerifier, resolver UserResolver, checkRevoked bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if verifier == nil || !verifier.IsConfigured() {
			RespondError(c, NewAPIError(
				http.StatusServiceUnavailable,
				"AUTH_NOT_CONFIGURED",
				"Firebase authentication is not configured on the backend.",
			))
			return
		}

		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if header == "" || !strings.HasPrefix(strings.ToLower(header), "bearer ") {
			RespondError(c, Unauthorized("Missing or malformed Authorization Bearer token."))
			return
		}

		idToken := strings.TrimSpace(header[len("Bearer "):])
		if idToken == "" {
			RespondError(c, Unauthorized("Empty authentication token."))
			return
		}

		var (
			tokenInfo *fb.TokenInfo
			err       error
		)
		if checkRevoked {
			tokenInfo, err = verifier.VerifyIDTokenAndCheckRevoked(c.Request.Context(), idToken)
		} else {
			tokenInfo, err = verifier.VerifyIDToken(c.Request.Context(), idToken)
		}
		if err != nil {
			if errors.Is(err, fb.ErrNotConfigured) {
				RespondError(c, NewAPIError(http.StatusServiceUnavailable, "AUTH_NOT_CONFIGURED", "Firebase authentication is not configured."))
				return
			}
			RespondError(c, Unauthorized("Invalid or expired authentication token."))
			return
		}

		user, err := resolver.ResolveFromFirebase(c.Request.Context(), tokenInfo)
		if err != nil {
			RespondError(c, Internal("Failed to resolve authenticated user profile."))
			return
		}

		c.Set(authUserCtxKey, user)
		c.Set("user_id", user.ID.String())
		c.Next()
	}
}

// GetAuthUser extracts the authenticated user from Gin context.
func GetAuthUser(c *gin.Context) (*AuthUser, bool) {
	val, ok := c.Get(authUserCtxKey)
	if !ok {
		return nil, false
	}
	user, ok := val.(*AuthUser)
	return user, ok && user != nil
}

// MustAuthUser returns the authenticated user or writes a 401 response and returns nil.
func MustAuthUser(c *gin.Context) *AuthUser {
	user, ok := GetAuthUser(c)
	if !ok {
		RespondError(c, Unauthorized("Authentication required."))
		return nil
	}
	return user
}
