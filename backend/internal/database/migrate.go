package database

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/gallerygo/backend/migrations"
	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

// StripNeonPooler converts a Neon pooled hostname (ep-<id>-pooler.<region>.aws.neon.tech)
// into its direct compute hostname (ep-<id>.<region>.aws.neon.tech). Session-level
// advisory locks used by golang-migrate deadlock or leak over transaction poolers.
func StripNeonPooler(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return trimmed
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if strings.HasSuffix(strings.ToLower(host), ".neon.tech") {
		labels := strings.Split(host, ".")
		if len(labels) > 1 && strings.HasPrefix(labels[0], "ep-") && strings.HasSuffix(labels[0], "-pooler") {
			labels[0] = strings.TrimSuffix(labels[0], "-pooler")
			directHost := strings.Join(labels, ".")
			if port != "" {
				parsed.Host = net.JoinHostPort(directHost, port)
			} else {
				parsed.Host = directHost
			}
		}
	}
	return parsed.String()
}

func resolveMigrationURL(pool *pgxpool.Pool, directURL string) string {
	candidate := strings.TrimSpace(directURL)
	if candidate == "" && pool != nil && pool.Config() != nil {
		candidate = strings.TrimSpace(pool.Config().ConnString())
	}
	return StripNeonPooler(candidate)
}

// RunMigrations applies all pending up migrations from the embedded migrations directory.
// If directURL is provided (recommended for Neon pooled setups), it executes DDL against it;
// Neon -pooler hostnames are normalized to direct endpoints so pg_advisory_lock operates on a
// pinned backend session instead of a transaction pooler.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, directURL string) error {
	var targetPool *pgxpool.Pool
	if migrationURL := resolveMigrationURL(pool, directURL); migrationURL != "" {
		cfg, err := pgxpool.ParseConfig(migrationURL)
		if err != nil {
			return fmt.Errorf("parse migration postgres URL: %w", err)
		}
		cfg.MaxConns = 2
		cfg.MinConns = 0
		if cfg.ConnConfig.ConnectTimeout == 0 {
			cfg.ConnConfig.ConnectTimeout = 15 * time.Second
		}
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			return fmt.Errorf("connect direct postgres for migrations: %w", err)
		}
		defer p.Close()
		pingCtx, pingCancel := context.WithTimeout(ctx, 15*time.Second)
		err = p.Ping(pingCtx)
		pingCancel()
		if err != nil {
			return fmt.Errorf("ping direct postgres for migrations: %w", err)
		}
		targetPool = p
	} else {
		targetPool = pool
	}

	if targetPool == nil {
		return errors.New("no postgres connection available for migrations")
	}

	sqlDB := stdlib.OpenDBFromPool(targetPool)
	defer sqlDB.Close()

	dbDriver, err := pgxmigrate.WithInstance(sqlDB, &pgxmigrate.Config{
		StatementTimeout: 60 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("create pgx5 migrate driver: %w", err)
	}
	// Close the migrate driver (releasing its pinned *sql.Conn) before defer p.Close()
	// executes, otherwise pgxpool.Pool.Close blocks indefinitely waiting for that conn.
	defer func() {
		_ = dbDriver.Close()
	}()

	sourceDriver, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("create embedded migration source: %w", err)
	}
	defer func() {
		_ = sourceDriver.Close()
	}()

	m, err := migrate.NewWithInstance("iofs", sourceDriver, "pgx5", dbDriver)
	if err != nil {
		return fmt.Errorf("initialize migrator: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply up migrations: %w", err)
	}

	return nil
}
