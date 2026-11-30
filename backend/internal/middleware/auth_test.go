package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	fb "github.com/gallerygo/backend/internal/integrations/firebase"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type stubVerifier struct {
	configured bool
	tokenInfo  *fb.TokenInfo
	err        error
}

func (s stubVerifier) IsConfigured() bool { return s.configured }
func (s stubVerifier) VerifyIDToken(_ context.Context, _ string) (*fb.TokenInfo, error) {
	return s.tokenInfo, s.err
}
func (s stubVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (*fb.TokenInfo, error) {
	return s.tokenInfo, s.err
}

type stubResolver struct {
	user *AuthUser
	err  error
}

func (r stubResolver) ResolveFromFirebase(_ context.Context, _ *fb.TokenInfo) (*AuthUser, error) {
	return r.user, r.err
}

func TestFirebaseAuthMiddleware(t *testing.T) {
	uid := uuid.New()

	t.Run("rejects unconfigured verifier with 503", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestID(), FirebaseAuth(stubVerifier{configured: false}, stubResolver{}, false))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer abc")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})

	t.Run("rejects missing bearer token with 401", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestID(), FirebaseAuth(stubVerifier{configured: true}, stubResolver{}, false))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("rejects invalid token with 401", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestID(), FirebaseAuth(stubVerifier{configured: true, err: errors.New("expired")}, stubResolver{}, false))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer invalid")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("injects authenticated user on valid token", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestID(), FirebaseAuth(
			stubVerifier{configured: true, tokenInfo: &fb.TokenInfo{UID: "fb-123", Email: "u@example.com"}},
			stubResolver{user: &AuthUser{ID: uid, FirebaseUID: "fb-123", Email: "u@example.com"}},
			false,
		))
		r.GET("/me", func(c *gin.Context) {
			u := MustAuthUser(c)
			if u == nil || u.ID != uid {
				t.Fatalf("missing expected user in context")
			}
			c.Status(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}
