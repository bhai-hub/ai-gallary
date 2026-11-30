package router

import (
	"context"
	_ "embed"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gallerygo/backend/internal/config"
	fb "github.com/gallerygo/backend/internal/integrations/firebase"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gallerygo/backend/internal/modules/ai"
	"github.com/gallerygo/backend/internal/modules/albums"
	"github.com/gallerygo/backend/internal/modules/people"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/gallerygo/backend/internal/modules/search"
	"github.com/gallerygo/backend/internal/modules/sharing"
	"github.com/gallerygo/backend/internal/modules/storage"
	"github.com/gallerygo/backend/internal/modules/users"
	"github.com/gin-gonic/gin"
)

//go:embed openapi.yaml
var openAPISpec []byte

// ReadinessCheck evaluates whether an external dependency is healthy.
type ReadinessCheck func(ctx context.Context) error

// Dependencies holds injected components needed to construct the HTTP router.
type Dependencies struct {
	Config              *config.Config
	Logger              *slog.Logger
	ReadinessChecks     map[string]ReadinessCheck
	StartedAt           time.Time
	DatabaseUnavailable bool

	FirebaseVerifier fb.TokenVerifier
	UserResolver     middleware.UserResolver
	UsersHandler     *users.Handler
	PhotosHandler    *photos.Handler
	AlbumsHandler    *albums.Handler
	SearchHandler    *search.Handler
	SharingHandler   *sharing.Handler
	PeopleHandler    *people.Handler
	StorageHandler   *storage.Handler
	AIHandler        *ai.Handler
}

// New constructs and configures the Gin engine with core middleware, health probes, and versioned API routes.
func New(deps Dependencies) (*gin.Engine, error) {
	if deps.Config.IsStrictEnv() {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	if err := engine.SetTrustedProxies(deps.Config.Server.TrustedProxies); err != nil {
		return nil, err
	}

	startedAt := deps.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}

	engine.Use(
		middleware.RequestID(),
		middleware.Recovery(deps.Logger),
		middleware.Logger(deps.Logger),
		middleware.SecurityHeaders(),
		middleware.CORS(deps.Config.CORS.AllowedOrigins),
		middleware.ErrorHandler(),
	)

	engine.GET("/healthz", func(c *gin.Context) {
		middleware.RespondSuccess(c, http.StatusOK, gin.H{
			"status":         "ok",
			"service":        deps.Config.App.Name,
			"version":        deps.Config.App.Version,
			"env":            deps.Config.App.Env,
			"uptime_seconds": int64(time.Since(startedAt).Seconds()),
		}, nil)
	})

	engine.GET("/readyz", readyHandler(deps.ReadinessChecks))

	engine.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openAPISpec)
	})

	window := deps.Config.RateLimit.WindowSeconds
	if window <= 0 {
		window = 60
	}
	rpm := (deps.Config.RateLimit.Requests * 60) / window
	if rpm <= 0 {
		rpm = 60
	}
	limiter := middleware.NewRateLimiter(rpm, deps.Config.RateLimit.Burst)

	apiV1 := engine.Group("/api/v1")
	apiV1.Use(limiter.Middleware())
	apiV1.GET("/ping", func(c *gin.Context) {
		middleware.RespondSuccess(c, http.StatusOK, gin.H{
			"message": "pong",
			"version": deps.Config.App.Version,
		}, nil)
	})

	// Public webhooks and public share viewers (no Firebase auth header)
	if deps.PhotosHandler != nil {
		apiV1.POST("/webhooks/cloudinary", deps.PhotosHandler.CloudinaryWebhook)
	}
	if deps.SharingHandler != nil {
		apiV1.GET("/public/shares/:token", deps.SharingHandler.PublicGet)
		apiV1.POST("/public/shares/:token/unlock", deps.SharingHandler.PublicUnlock)
	}

	// Protected API routes
	if deps.UserResolver != nil {
		protected := apiV1.Group("")
		protected.Use(middleware.FirebaseAuth(deps.FirebaseVerifier, deps.UserResolver, false))

		strictProtected := apiV1.Group("")
		strictProtected.Use(middleware.FirebaseAuth(deps.FirebaseVerifier, deps.UserResolver, true))

		if deps.UsersHandler != nil {
			protected.POST("/auth/session", deps.UsersHandler.Session)
			protected.GET("/users/me", deps.UsersHandler.GetMe)
			protected.PATCH("/users/me", deps.UsersHandler.UpdateMe)
			protected.POST("/users/me/onboarding", deps.UsersHandler.CompleteOnboarding)
			protected.GET("/users/me/settings", deps.UsersHandler.GetSettings)
			protected.PATCH("/users/me/settings", deps.UsersHandler.UpdateSettings)
			protected.POST("/users/me/export", deps.UsersHandler.ExportData)
			strictProtected.DELETE("/users/me", deps.UsersHandler.DeleteAccount)

			protected.GET("/notifications", deps.UsersHandler.ListNotifications)
			protected.PATCH("/notifications/:id/read", deps.UsersHandler.MarkNotificationRead)
			protected.POST("/notifications/read-all", deps.UsersHandler.MarkAllNotificationsRead)
		}

		if deps.StorageHandler != nil {
			protected.GET("/storage/usage", deps.StorageHandler.GetUsage)
			protected.POST("/storage/recalculate", deps.StorageHandler.Recalculate)
		}

		if deps.PhotosHandler != nil {
			protected.POST("/photos/upload-signature", deps.PhotosHandler.RequestUploadSignature)
			protected.POST("/photos/uploads/complete", deps.PhotosHandler.CompleteClientUpload)
			protected.GET("/photos", deps.PhotosHandler.List)
			protected.POST("/photos/bulk", deps.PhotosHandler.Bulk)
			protected.GET("/photos/duplicates", deps.PhotosHandler.Duplicates)
			protected.GET("/photos/:id", deps.PhotosHandler.Get)
			protected.PATCH("/photos/:id", deps.PhotosHandler.UpdateMetadata)
			protected.DELETE("/photos/:id", deps.PhotosHandler.Delete)
			protected.POST("/photos/:id/restore", deps.PhotosHandler.Restore)
			protected.PUT("/photos/:id/favorite", deps.PhotosHandler.SetFavorite)
			protected.POST("/photos/:id/edit/preview", deps.PhotosHandler.PreviewEdit)
			protected.PUT("/photos/:id/edit", deps.PhotosHandler.SaveEdit)
			protected.POST("/photos/:id/reprocess", deps.PhotosHandler.ReprocessAI)

			protected.GET("/categories", deps.PhotosHandler.Categories)
			protected.GET("/places", deps.PhotosHandler.Places)
			protected.GET("/trash", deps.PhotosHandler.ListTrash)
			protected.POST("/trash/empty", deps.PhotosHandler.EmptyTrash)
		}

		if deps.AlbumsHandler != nil {
			protected.GET("/albums", deps.AlbumsHandler.List)
			protected.GET("/albums/suggestions", deps.AlbumsHandler.Suggestions)
			protected.POST("/albums", deps.AlbumsHandler.Create)
			protected.GET("/albums/:id", deps.AlbumsHandler.Get)
			protected.PATCH("/albums/:id", deps.AlbumsHandler.Update)
			protected.DELETE("/albums/:id", deps.AlbumsHandler.Delete)
			protected.POST("/albums/:id/photos", deps.AlbumsHandler.AddPhotos)
			protected.DELETE("/albums/:id/photos", deps.AlbumsHandler.RemovePhotos)
		}

		if deps.SearchHandler != nil {
			protected.POST("/search", deps.SearchHandler.PostSearch)
			protected.GET("/search", deps.SearchHandler.GetSearch)
		}

		if deps.SharingHandler != nil {
			protected.GET("/shares", deps.SharingHandler.List)
			protected.POST("/shares", deps.SharingHandler.Create)
			protected.DELETE("/shares/:id", deps.SharingHandler.Revoke)
		}

		if deps.PeopleHandler != nil {
			protected.GET("/people/status", deps.PeopleHandler.Status)
			protected.GET("/people", deps.PeopleHandler.List)
			protected.PATCH("/people/:id", deps.PeopleHandler.Rename)
			protected.POST("/people/merge", deps.PeopleHandler.Merge)
			protected.DELETE("/people/faces/:faceId", deps.PeopleHandler.DetachFace)
			protected.DELETE("/people/biometrics", deps.PeopleHandler.DeleteBiometrics)
		}

		if deps.AIHandler != nil {
			protected.GET("/ai/status", deps.AIHandler.Status)
			protected.GET("/ai/conversations", deps.AIHandler.ListConversations)
			protected.GET("/ai/conversations/:id", deps.AIHandler.GetConversation)
			protected.DELETE("/ai/conversations/:id", deps.AIHandler.DeleteConversation)
			protected.POST("/ai/chat", deps.AIHandler.Chat)
			protected.POST("/ai/chat/confirm", deps.AIHandler.ConfirmAction)
		}
	}

	engine.NoRoute(func(c *gin.Context) {
		if deps.DatabaseUnavailable && strings.HasPrefix(c.Request.URL.Path, "/api/v1/") {
			middleware.RespondError(c, middleware.NewAPIError(
				http.StatusServiceUnavailable,
				"DATABASE_UNAVAILABLE",
				"PostgreSQL database is not connected. Verify DATABASE_URL and startup logs.",
			))
			return
		}
		middleware.RespondError(c, middleware.NotFound("The requested endpoint does not exist."))
	})

	engine.NoMethod(func(c *gin.Context) {
		middleware.RespondError(c, middleware.NewAPIError(
			http.StatusMethodNotAllowed,
			"METHOD_NOT_ALLOWED",
			"HTTP method not allowed for this endpoint.",
		))
	})

	return engine, nil
}

func readyHandler(checks map[string]ReadinessCheck) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()

		if len(checks) == 0 {
			middleware.RespondSuccess(c, http.StatusOK, gin.H{
				"status": "ready",
				"checks": map[string]string{},
			}, nil)
			return
		}

		results := make(map[string]string, len(checks))
		var mu sync.Mutex
		var wg sync.WaitGroup
		allHealthy := true

		for name, check := range checks {
			wg.Add(1)
			go func(depName string, fn ReadinessCheck) {
				defer wg.Done()
				err := fn(ctx)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					allHealthy = false
					results[depName] = "unhealthy"
				} else {
					results[depName] = "ok"
				}
			}(name, check)
		}
		wg.Wait()

		status := http.StatusOK
		state := "ready"
		if !allHealthy {
			status = http.StatusServiceUnavailable
			state = "degraded"
		}

		c.JSON(status, middleware.Envelope{
			Success: allHealthy,
			Data: gin.H{
				"status": state,
				"checks": results,
			},
			ReqID: middleware.GetRequestID(c),
		})
	}
}
