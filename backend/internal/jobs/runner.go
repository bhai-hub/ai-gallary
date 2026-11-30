package jobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/modules/ai"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Runner executes persistent PostgreSQL-backed background jobs with bounded concurrency,
// exponential backoff, rate-limit cooldowns, stale lease recovery, and trash/reservation cleanup.
type Runner struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	aiSvc     *ai.Service
	photosSvc *photos.Service
	cfg       *config.Config
	logger    *slog.Logger
	workerID  string
	notifyCh  chan struct{}
}

// NewRunner constructs a background job Runner.
func NewRunner(
	pool *pgxpool.Pool,
	aiSvc *ai.Service,
	photosSvc *photos.Service,
	cfg *config.Config,
	logger *slog.Logger,
) *Runner {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Runner{
		pool:      pool,
		queries:   q,
		aiSvc:     aiSvc,
		photosSvc: photosSvc,
		cfg:       cfg,
		logger:    logger,
		workerID:  "worker-" + uuid.NewString()[:8],
		notifyCh:  make(chan struct{}, 1),
	}
}

// Notify wakes the runner immediately when new jobs are enqueued.
func (r *Runner) Notify() {
	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}

// Start runs the polling, lease recovery, and maintenance loops until ctx is cancelled.
func (r *Runner) Start(ctx context.Context) {
	if r.pool == nil {
		r.logger.Warn("postgres not configured; background job runner staying idle")
		<-ctx.Done()
		return
	}

	r.logger.Info("starting persistent job runner",
		slog.String("worker_id", r.workerID),
		slog.Int("concurrency", r.cfg.Worker.Concurrency),
		slog.Duration("poll_interval", r.cfg.Worker.PollInterval),
	)

	// Recover any jobs interrupted by a previous crash or Render free-tier sleep on startup.
	r.recoverStale(ctx)

	pollTicker := time.NewTicker(r.cfg.Worker.PollInterval)
	maintTicker := time.NewTicker(5 * time.Minute)
	defer pollTicker.Stop()
	defer maintTicker.Stop()

	sem := make(chan struct{}, r.cfg.Worker.Concurrency)
	var wg sync.WaitGroup

	drainBatch := func() {
		freeSlots := cap(sem) - len(sem)
		if freeSlots <= 0 {
			return
		}
		jobs, err := r.queries.ClaimNextProcessingJobs(ctx, db.ClaimNextProcessingJobsParams{
			Limit:    int32(freeSlots),
			LockedBy: r.workerID,
		})
		if err != nil {
			r.logger.Error("failed claiming processing jobs", slog.Any("error", err))
			return
		}
		for _, job := range jobs {
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func(j db.ProcessingJob) {
					defer wg.Done()
					defer func() { <-sem }()
					r.executeJob(ctx, j)
				}(job)
			case <-ctx.Done():
				return
			}
		}
	}

	// Perform initial catch-up immediately on startup.
	drainBatch()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("shutting down job runner; waiting for in-flight jobs")
			wg.Wait()
			r.logger.Info("job runner stopped cleanly")
			return
		case <-r.notifyCh:
			drainBatch()
		case <-pollTicker.C:
			drainBatch()
		case <-maintTicker.C:
			r.recoverStale(ctx)
			r.runMaintenance(ctx)
		}
	}
}

func (r *Runner) executeJob(parentCtx context.Context, job db.ProcessingJob) {
	ctx, cancel := context.WithTimeout(parentCtx, r.cfg.Worker.JobTimeout)
	defer cancel()

	var err error
	switch job.JobType {
	case "analyze_photo", "generate_embedding":
		if !job.PhotoID.Valid {
			err = nil
		} else {
			var payload struct {
				Force bool `json:"force"`
			}
			_ = json.Unmarshal(job.Payload, &payload)
			err = r.aiSvc.ProcessPhotoAnalysis(ctx, job.OwnerID, uuid.UUID(job.PhotoID.Bytes), job.ID, payload.Force)
		}
	case "cleanup_expired_uploads":
		r.expireUploadReservations(ctx)
	case "purge_expired_trash":
		r.purgeExpiredTrash(ctx)
	case "reconcile_storage":
		_, err = r.queries.RecalculateStorageUsage(ctx, job.OwnerID)
	default:
		r.logger.Warn("unknown job type", slog.String("job_type", job.JobType))
	}

	if err == nil {
		if cErr := r.queries.CompleteProcessingJob(context.Background(), job.ID); cErr != nil {
			r.logger.Error("failed marking job complete", slog.String("job_id", job.ID.String()), slog.Any("error", cErr))
		}
		return
	}

	delay := computeBackoff(int(job.Attempts), err)
	nextRun := time.Now().UTC().Add(delay)
	r.logger.Warn("job attempt failed; scheduling retry",
		slog.String("job_id", job.ID.String()),
		slog.String("job_type", job.JobType),
		slog.Int("attempts", int(job.Attempts)),
		slog.Duration("backoff", delay),
		slog.Any("error", err),
	)
	_ = r.queries.FailProcessingJob(context.Background(), db.FailProcessingJobParams{
		ID:        job.ID,
		NextRunAt: pgtype.Timestamptz{Time: nextRun, Valid: true},
		LastError: err.Error(),
	})
}

func (r *Runner) recoverStale(ctx context.Context) {
	staleThreshold := time.Now().UTC().Add(-10 * time.Minute)
	recovered, err := r.queries.RecoverStaleProcessingJobs(ctx, pgtype.Timestamptz{Time: staleThreshold, Valid: true})
	if err != nil {
		r.logger.Error("stale job recovery failed", slog.Any("error", err))
		return
	}
	if len(recovered) > 0 {
		r.logger.Info("recovered stale processing jobs", slog.Int("count", len(recovered)))
	}
}

func (r *Runner) runMaintenance(ctx context.Context) {
	r.expireUploadReservations(ctx)
	r.purgeExpiredTrash(ctx)
}

func (r *Runner) expireUploadReservations(ctx context.Context) {
	expired, err := r.queries.ExpireStaleUploadReservations(ctx)
	if err != nil {
		r.logger.Error("failed expiring stale upload reservations", slog.Any("error", err))
		return
	}
	for _, res := range expired {
		_ = r.queries.ReleaseReservedBytes(ctx, db.ReleaseReservedBytesParams{
			Bytes:  res.ReservedBytes,
			UserID: res.OwnerID,
		})
	}
}

func (r *Runner) purgeExpiredTrash(ctx context.Context) {
	expired, err := r.queries.ListExpiredTrashPhotos(ctx, 25)
	if err != nil {
		r.logger.Error("failed listing expired trash photos", slog.Any("error", err))
		return
	}
	for _, p := range expired {
		if err := r.photosSvc.PermanentDelete(ctx, p.OwnerID, p.ID); err != nil {
			r.logger.Warn("failed purging expired trash photo", slog.String("photo_id", p.ID.String()), slog.Any("error", err))
		}
	}
}

func computeBackoff(attempt int, err error) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := 15 * time.Second
	if err != nil && (strings.Contains(err.Error(), "429") || strings.Contains(strings.ToLower(err.Error()), "resource_exhausted")) {
		base = 60 * time.Second
	}
	secs := float64(base.Seconds()) * math.Pow(2, float64(attempt-1))
	if secs > 1800 {
		secs = 1800
	}
	return time.Duration(secs) * time.Second
}
