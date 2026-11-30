package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/integrations/face"
	fb "github.com/gallerygo/backend/internal/integrations/firebase"
	"github.com/gallerygo/backend/internal/integrations/gemini"
	"github.com/gallerygo/backend/internal/jobs"
	"github.com/gallerygo/backend/internal/modules/ai"
	"github.com/gallerygo/backend/internal/modules/albums"
	"github.com/gallerygo/backend/internal/modules/people"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/gallerygo/backend/internal/modules/search"
	"github.com/gallerygo/backend/internal/modules/sharing"
	"github.com/gallerygo/backend/internal/modules/storage"
	"github.com/gallerygo/backend/internal/modules/users"
	"github.com/gallerygo/backend/internal/router"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load configuration", slog.Any("error", err))
		os.Exit(1)
	}

	logger := config.NewLogger(cfg.App, os.Stdout)
	logger.Info("starting api server", slog.Any("config", *cfg))

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	readiness := make(map[string]router.ReadinessCheck)

	// 1. Neon PostgreSQL + pgvector + embedded migrations
	var pgPool *pgxpool.Pool
	if cfg.Postgres.DatabaseURL != "" {
		pool, err := database.NewPostgresPool(rootCtx, cfg.Postgres)
		if err != nil {
			logger.Error("failed connecting to PostgreSQL", slog.Any("error", err))
			if cfg.IsStrictEnv() {
				os.Exit(1)
			}
		} else {
			pgPool = pool
			defer pgPool.Close()
			if err := database.RunMigrations(rootCtx, pgPool, cfg.Postgres.DirectURL); err != nil {
				logger.Error("failed running database migrations", slog.Any("error", err))
				if cfg.IsStrictEnv() {
					os.Exit(1)
				}
			} else {
				logger.Info("database migrations up to date")
			}
			readiness["postgres"] = func(ctx context.Context) error {
				return pgPool.Ping(ctx)
			}
		}
	} else {
		logger.Warn("DATABASE_URL not set; running without PostgreSQL connection")
	}

	// 2. MongoDB Atlas
	var mongoStore *database.MongoStore
	if cfg.MongoDB.URI != "" {
		store, err := database.NewMongoStore(rootCtx, cfg.MongoDB)
		if err != nil {
			logger.Error("failed connecting to MongoDB", slog.Any("error", err))
			if cfg.IsStrictEnv() {
				os.Exit(1)
			}
		} else {
			mongoStore = store
			defer func() {
				dCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = mongoStore.Close(dCtx)
			}()
			readiness["mongodb"] = func(ctx context.Context) error {
				return mongoStore.Ping(ctx)
			}
		}
	} else {
		logger.Warn("MONGODB_URI not set; running without MongoDB persistence")
	}

	// 3. External SDK integrations
	fbVerifier, err := fb.NewVerifier(rootCtx, cfg.Firebase)
	if err != nil {
		logger.Error("failed initializing Firebase verifier", slog.Any("error", err))
		if cfg.IsStrictEnv() {
			os.Exit(1)
		}
	}
	cldClient, err := cloudinary.NewClient(cfg.Cloudinary)
	if err != nil {
		logger.Error("failed initializing Cloudinary client", slog.Any("error", err))
		if cfg.IsStrictEnv() {
			os.Exit(1)
		}
	}
	geminiClient, err := gemini.NewClient(rootCtx, cfg.Gemini)
	if err != nil {
		logger.Error("failed initializing Gemini client", slog.Any("error", err))
		if cfg.IsStrictEnv() {
			os.Exit(1)
		}
	}
	faceProvider, err := face.NewProvider(cfg.Features)
	if err != nil {
		logger.Warn("face recognition provider configuration warning", slog.Any("error", err))
		faceProvider = face.DisabledProvider{}
	}

	// 4. Domain Services & Job Runner
	usersSvc := users.NewService(pgPool, mongoStore, cldClient, cfg)
	storageSvc := storage.NewService(pgPool, cldClient, cfg)
	albumsSvc := albums.NewService(pgPool, cldClient)
	sharingSvc := sharing.NewService(pgPool, cldClient, cfg)
	peopleSvc := people.NewService(pgPool, cldClient, faceProvider)

	// Circular notifier wiring between photosSvc and jobRunner via lightweight channel wrapper
	notifier := &lazyNotifier{}
	photosSvc := photos.NewService(pgPool, mongoStore, cldClient, cfg, notifier)
	searchSvc := search.NewService(pgPool, geminiClient, cldClient, photosSvc, cfg)
	aiSvc := ai.NewService(pgPool, mongoStore, cldClient, geminiClient, photosSvc, albumsSvc, searchSvc, sharingSvc, storageSvc, cfg)

	var workerWG sync.WaitGroup
	if cfg.Worker.Enabled && pgPool != nil {
		runner := jobs.NewRunner(pgPool, aiSvc, photosSvc, cfg, logger)
		notifier.Set(runner)
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			runner.Start(rootCtx)
		}()
	}

	// 5. Router Assembly
	var userResolver = usersSvc
	var usersHandler = users.NewHandler(usersSvc)
	var photosHandler = photos.NewHandler(photosSvc)
	var albumsHandler = albums.NewHandler(albumsSvc)
	var searchHandler = search.NewHandler(searchSvc)
	var sharingHandler = sharing.NewHandler(sharingSvc)
	var peopleHandler = people.NewHandler(peopleSvc)
	var storageHandler = storage.NewHandler(storageSvc)
	var aiHandler = ai.NewHandler(aiSvc)

	if pgPool == nil {
		// In no-DB bootstrap mode, keep health probes active while omitting DB-backed routes.
		userResolver = nil
		usersHandler = nil
		photosHandler = nil
		albumsHandler = nil
		searchHandler = nil
		sharingHandler = nil
		peopleHandler = nil
		storageHandler = nil
		aiHandler = nil
	}

	engine, err := router.New(router.Dependencies{
		Config:              cfg,
		Logger:              logger,
		ReadinessChecks:     readiness,
		StartedAt:           time.Now(),
		DatabaseUnavailable: pgPool == nil,
		FirebaseVerifier:    fbVerifier,
		UserResolver:        userResolver,
		UsersHandler:        usersHandler,
		PhotosHandler:       photosHandler,
		AlbumsHandler:       albumsHandler,
		SearchHandler:       searchHandler,
		SharingHandler:      sharingHandler,
		PeopleHandler:       peopleHandler,
		StorageHandler:      storageHandler,
		AIHandler:           aiHandler,
	})
	if err != nil {
		logger.Error("failed to initialize router", slog.Any("error", err))
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Server.Port,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		if serveErr != nil {
			logger.Error("http server terminated unexpectedly", slog.Any("error", serveErr))
			stop()
			workerWG.Wait()
			os.Exit(1)
		}
	case <-rootCtx.Done():
		logger.Info("shutdown signal received, draining connections")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", slog.Any("error", err))
		}
		workerWG.Wait()
		logger.Info("api server stopped cleanly")
	}
}

type lazyNotifier struct {
	mu     sync.RWMutex
	target photos.JobNotifier
}

func (l *lazyNotifier) Set(t photos.JobNotifier) {
	l.mu.Lock()
	l.target = t
	l.mu.Unlock()
}

func (l *lazyNotifier) Notify() {
	l.mu.RLock()
	t := l.target
	l.mu.RUnlock()
	if t != nil {
		t.Notify()
	}
}
