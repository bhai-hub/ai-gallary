package database

import (
	"context"
	"fmt"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

// NewPostgresPool ensures the pgvector extension exists once before creating a pgxpool.Pool
// with pgvector type registration on every pooled connection.
func NewPostgresPool(ctx context.Context, cfg config.PostgresConfig) (*pgxpool.Pool, error) {
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is not configured")
	}

	// Ensure pgvector is enabled on a single connection first so concurrent pool AfterConnect hooks
	// never race on CREATE EXTENSION IF NOT EXISTS vector.
	bootCtx, bootCancel := context.WithTimeout(ctx, 15*time.Second)
	defer bootCancel()
	bootConn, err := pgx.Connect(bootCtx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres bootstrap: %w", err)
	}
	if _, extErr := bootConn.Exec(bootCtx, "CREATE EXTENSION IF NOT EXISTS vector"); extErr != nil {
		_ = bootConn.Close(bootCtx)
		return nil, fmt.Errorf("enable pgvector extension: %w", extErr)
	}
	_ = bootConn.Close(bootCtx)

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse postgres connection string: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = 30 * time.Second

	poolCfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvector.RegisterTypes(ctx, conn)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return pool, nil
}
