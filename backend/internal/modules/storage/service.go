package storage

import (
	"context"
	"net/http"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LargePhotoItem summarizes a high-footprint photo for storage cleanup views.
type LargePhotoItem struct {
	ID               uuid.UUID               `json:"id"`
	OriginalFilename string                  `json:"original_filename"`
	FileSizeBytes    int64                   `json:"file_size_bytes"`
	Format           string                  `json:"format"`
	Width            int32                   `json:"width"`
	Height           int32                   `json:"height"`
	URLs             cloudinary.DeliveryURLs `json:"urls"`
}

// UsageReport holds quota usage, breakdown, largest photos, and duplicate savings estimate.
type UsageReport struct {
	Usage                 db.StorageUsage                  `json:"usage"`
	UsedPercent           float64                          `json:"used_percent"`
	AvailableBytes        int64                            `json:"available_bytes"`
	EstimatedSavingsBytes int64                            `json:"estimated_savings_bytes"`
	LargestPhotos         []LargePhotoItem                 `json:"largest_photos"`
	CategoryBreakdown     []db.ListCategoriesWithCountsRow `json:"category_breakdown"`
}

// Service manages storage quota accounting and analytics.
type Service struct {
	queries    *db.Queries
	cloudinary *cloudinary.Client
	cfg        *config.Config
}

// NewService constructs a storage Service.
func NewService(pool *pgxpool.Pool, cld *cloudinary.Client, cfg *config.Config) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{queries: q, cloudinary: cld, cfg: cfg}
}

// GetUsageReport returns detailed storage metrics for the authenticated user.
func (s *Service) GetUsageReport(ctx context.Context, userID uuid.UUID) (*UsageReport, error) {
	usage, err := s.queries.EnsureStorageUsage(ctx, db.EnsureStorageUsageParams{
		UserID:     userID,
		QuotaBytes: s.cfg.Storage.DefaultQuotaBytes,
	})
	if err != nil {
		return nil, err
	}

	largestRows, err := s.queries.ListLargestPhotos(ctx, db.ListLargestPhotosParams{
		OwnerID: userID,
		Limit:   12,
	})
	if err != nil {
		return nil, err
	}

	largest := make([]LargePhotoItem, 0, len(largestRows))
	for _, row := range largestRows {
		largest = append(largest, LargePhotoItem{
			ID:               row.ID,
			OriginalFilename: row.OriginalFilename,
			FileSizeBytes:    row.FileSizeBytes,
			Format:           row.Format,
			Width:            row.Width,
			Height:           row.Height,
			URLs:             s.cloudinary.BuildDeliveryURLs(row.CloudinaryPublicID, row.CloudinaryDeliveryType, row.CloudinaryVersion, row.EditedTransformation),
		})
	}

	cats, err := s.queries.ListCategoriesWithCounts(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Estimate exact SHA-256 duplicate savings.
	allPhotos, err := s.queries.ListPhotosWithHashesByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	seenSHA := make(map[string]int64)
	var savings int64
	for _, p := range allPhotos {
		if p.Sha256Checksum == "" {
			continue
		}
		if _, exists := seenSHA[p.Sha256Checksum]; exists {
			savings += p.FileSizeBytes
		} else {
			seenSHA[p.Sha256Checksum] = p.FileSizeBytes
		}
	}

	avail := usage.QuotaBytes - usage.UsedBytes - usage.ReservedBytes
	if avail < 0 {
		avail = 0
	}
	var pct float64
	if usage.QuotaBytes > 0 {
		pct = float64(usage.UsedBytes) * 100.0 / float64(usage.QuotaBytes)
	}

	return &UsageReport{
		Usage:                 usage,
		UsedPercent:           pct,
		AvailableBytes:        avail,
		EstimatedSavingsBytes: savings,
		LargestPhotos:         largest,
		CategoryBreakdown:     cats,
	}, nil
}

// Recalculate reconciles storage_usage counters directly from active/trashed photos.
func (s *Service) Recalculate(ctx context.Context, userID uuid.UUID) (db.StorageUsage, error) {
	return s.queries.RecalculateStorageUsage(ctx, userID)
}

// Handler exposes storage REST endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a storage Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetUsage(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	report, err := h.service.GetUsageReport(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, report, nil)
}

func (h *Handler) Recalculate(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	usage, err := h.service.Recalculate(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, usage, nil)
}
