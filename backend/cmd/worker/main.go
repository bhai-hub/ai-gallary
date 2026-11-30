package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/integrations/gemini"
	"github.com/gallerygo/backend/internal/jobs"
	"github.com/gallerygo/backend/internal/modules/ai"
	"github.com/gallerygo/backend/internal/modules/albums"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/gallerygo/backend/internal/modules/search"
	"github.com/gallerygo/backend/internal/modules/sharing"
	"github.com/gallerygo/backend/internal/modules/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load worker configuration", slog.Any("error", err))
		os.Exit(1)
	}

	logger := config.NewLogger(config.AppConfig{
		Name:      cfg.App.Name + "-worker",
		Env:       cfg.App.Env,
		Version:   cfg.App.Version,
		LogLevel:  cfg.App.LogLevel,
		LogFormat: cfg.App.LogFormat,
	}, os.Stdout)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPostgresPool(ctx, cfg.Postgres)
	if err != nil {
		logger.Error("worker failed connecting to PostgreSQL", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	var mongoStore *database.MongoStore
	if cfg.MongoDB.URI != "" {
		mongoStore, err = database.NewMongoStore(ctx, cfg.MongoDB)
		if err != nil {
			logger.Warn("worker failed connecting to MongoDB; continuing without Mongo logs", slog.Any("error", err))
		} else {
			defer func() {
				dCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = mongoStore.Close(dCtx)
			}()
		}
	}

	cldClient, err := cloudinary.NewClient(cfg.Cloudinary)
	if err != nil {
		logger.Error("worker failed initializing Cloudinary", slog.Any("error", err))
		os.Exit(1)
	}
	geminiClient, err := gemini.NewClient(ctx, cfg.Gemini)
	if err != nil {
		logger.Error("worker failed initializing Gemini", slog.Any("error", err))
		os.Exit(1)
	}

	storageSvc := storage.NewService(pool, cldClient, cfg)
	albumsSvc := albums.NewService(pool, cldClient)
	sharingSvc := sharing.NewService(pool, cldClient, cfg)
	photosSvc := photos.NewService(pool, mongoStore, cldClient, cfg, nil)
	searchSvc := search.NewService(pool, geminiClient, cldClient, photosSvc, cfg)
	aiSvc := ai.NewService(pool, mongoStore, cldClient, geminiClient, photosSvc, albumsSvc, searchSvc, sharingSvc, storageSvc, cfg)

	runner := jobs.NewRunner(pool, aiSvc, photosSvc, cfg, logger)
	runner.Start(ctx)
}
