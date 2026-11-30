package photos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var allowedMimeTypes = map[string]string{
	"image/jpeg": "jpg",
	"image/jpg":  "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/heic": "heic",
	"image/heif": "heif",
	"image/avif": "avif",
	"image/gif":  "gif",
}

// JobNotifier triggers immediate background worker wake-up when new jobs are enqueued.
type JobNotifier interface {
	Notify()
}

// PhotoDTO is the full API representation of a photograph including signed Cloudinary URLs.
type PhotoDTO struct {
	ID                   uuid.UUID               `json:"id"`
	OwnerID              uuid.UUID               `json:"owner_id"`
	CloudinaryAssetID    string                  `json:"cloudinary_asset_id"`
	CloudinaryPublicID   string                  `json:"cloudinary_public_id"`
	OriginalFilename     string                  `json:"original_filename"`
	MimeType             string                  `json:"mime_type"`
	Format               string                  `json:"format"`
	FileSizeBytes        int64                   `json:"file_size_bytes"`
	Width                int32                   `json:"width"`
	Height               int32                   `json:"height"`
	Title                string                  `json:"title"`
	ShortCaption         string                  `json:"short_caption"`
	DetailedDescription  string                  `json:"detailed_description"`
	PrimaryCategory      string                  `json:"primary_category"`
	SceneDescription     string                  `json:"scene_description"`
	QualityAssessment    string                  `json:"quality_assessment"`
	ExtractedText        string                  `json:"extracted_text"`
	DominantColors       []string                `json:"dominant_colors"`
	DetectedObjects      []string                `json:"detected_objects"`
	ExifMetadata         map[string]any          `json:"exif_metadata"`
	CameraMake           string                  `json:"camera_make"`
	CameraModel          string                  `json:"camera_model"`
	LocationName         string                  `json:"location_name"`
	Latitude             *float64                `json:"latitude,omitempty"`
	Longitude            *float64                `json:"longitude,omitempty"`
	Sha256Checksum       string                  `json:"sha256_checksum"`
	HasPeople            bool                    `json:"has_people"`
	IsScreenshot         bool                    `json:"is_screenshot"`
	IsDocument           bool                    `json:"is_document"`
	ProcessingStatus     string                  `json:"processing_status"`
	AnalysisVersion      int32                   `json:"analysis_version"`
	EditedTransformation string                  `json:"edited_transformation"`
	IsFavorite           bool                    `json:"is_favorite"`
	CapturedAt           *time.Time              `json:"captured_at,omitempty"`
	UploadedAt           time.Time               `json:"uploaded_at"`
	DeletedAt            *time.Time              `json:"deleted_at,omitempty"`
	PurgeAfter           *time.Time              `json:"purge_after,omitempty"`
	URLs                 cloudinary.DeliveryURLs `json:"urls"`
}

// PhotoDetailDTO extends PhotoDTO with tags, album memberships, and full MongoDB AI document.
type PhotoDetailDTO struct {
	Photo      PhotoDTO              `json:"photo"`
	Tags       []db.ListPhotoTagsRow `json:"tags"`
	Albums     []db.Album            `json:"albums"`
	AIAnalysis any                   `json:"ai_analysis,omitempty"`
}

// UploadSignatureRequest initiates a quota-checked direct upload reservation.
type UploadSignatureRequest struct {
	Filename       string `json:"filename" binding:"required,min=1,max=255"`
	MimeType       string `json:"mime_type" binding:"required"`
	SizeBytes      int64  `json:"size_bytes" binding:"required,gt=0"`
	Sha256Checksum string `json:"sha256_checksum" binding:"max=64"`
}

// UploadSignatureResponse returns reservation details and signed Cloudinary upload fields.
type UploadSignatureResponse struct {
	ReservationID uuid.UUID                     `json:"reservation_id"`
	PhotoID       uuid.UUID                     `json:"photo_id"`
	ExpiresAt     time.Time                     `json:"expires_at"`
	Upload        cloudinary.SignedUploadParams `json:"upload"`
}

// CompleteUploadRequest allows authenticated direct upload confirmation with Cloudinary signature verification.
type CompleteUploadRequest struct {
	PublicID       string         `json:"public_id" binding:"required"`
	AssetID        string         `json:"asset_id" binding:"required"`
	Version        int64          `json:"version" binding:"required"`
	Signature      string         `json:"signature" binding:"required"`
	Format         string         `json:"format" binding:"required"`
	Width          int32          `json:"width"`
	Height         int32          `json:"height"`
	Bytes          int64          `json:"bytes" binding:"required,gt=0"`
	OriginalName   string         `json:"original_filename"`
	Sha256Checksum string         `json:"sha256_checksum"`
	Exif           map[string]any `json:"exif"`
}

// ListPhotosFilter controls gallery queries and cursor pagination.
type ListPhotosFilter struct {
	Category      string
	FavoritesOnly *bool
	IsScreenshot  *bool
	IsDocument    *bool
	HasPeople     *bool
	DateFrom      *time.Time
	DateTo        *time.Time
	Cursor        string
	Limit         int
}

// UpdateMetadataRequest edits user-editable photo metadata.
type UpdateMetadataRequest struct {
	Title               *string    `json:"title"`
	ShortCaption        *string    `json:"short_caption"`
	DetailedDescription *string    `json:"detailed_description"`
	LocationName        *string    `json:"location_name"`
	CapturedAt          *time.Time `json:"captured_at"`
}

// BulkPhotoRequest executes batch gallery actions.
type BulkPhotoRequest struct {
	Action   string      `json:"action" binding:"required"`
	PhotoIDs []uuid.UUID `json:"photo_ids" binding:"required,min=1,max=100"`
	AlbumID  *uuid.UUID  `json:"album_id"`
}

// DuplicateGroup summarizes exact or visually similar duplicates with reclaimable storage bytes.
type DuplicateGroup struct {
	GroupKey         string     `json:"group_key"`
	MatchType        string     `json:"match_type"` // "exact_sha256" | "perceptual_hash"
	EstimatedSavings int64      `json:"estimated_savings_bytes"`
	Photos           []PhotoDTO `json:"photos"`
}

// Service handles upload authorization, webhook ingestion, CRUD, trash, editing, and duplicate detection.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	mongo      *database.MongoStore
	cloudinary *cloudinary.Client
	cfg        *config.Config
	notifier   JobNotifier
}

// NewService constructs a photos Service.
func NewService(
	pool *pgxpool.Pool,
	mongo *database.MongoStore,
	cld *cloudinary.Client,
	cfg *config.Config,
	notifier JobNotifier,
) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{
		pool:       pool,
		queries:    q,
		mongo:      mongo,
		cloudinary: cld,
		cfg:        cfg,
		notifier:   notifier,
	}
}

// RequestUploadSignature validates file rules, reserves storage quota, and signs Cloudinary upload params.
func (s *Service) RequestUploadSignature(ctx context.Context, ownerID uuid.UUID, req UploadSignatureRequest) (*UploadSignatureResponse, error) {
	if s.cloudinary == nil || !s.cloudinary.IsConfigured() {
		return nil, middleware.NewAPIError(http.StatusServiceUnavailable, "CLOUDINARY_NOT_CONFIGURED", "Cloudinary upload integration is not configured.")
	}

	mimeLower := strings.ToLower(strings.TrimSpace(req.MimeType))
	if _, ok := allowedMimeTypes[mimeLower]; !ok {
		return nil, middleware.BadRequest("Unsupported image MIME type. Allowed: JPEG, PNG, WebP, HEIC, AVIF, GIF.")
	}
	if req.SizeBytes > s.cfg.Storage.MaxUploadSizeBytes {
		return nil, middleware.PayloadTooLarge(fmt.Sprintf("File exceeds maximum upload limit of %d MB.", s.cfg.Storage.MaxUploadSizeBytes/(1024*1024)))
	}

	photoID := uuid.New()
	folder := fmt.Sprintf("%s/%s", strings.Trim(s.cfg.Cloudinary.UploadFolder, "/"), ownerID.String())
	publicID := photoID.String()
	fullPublicID := folder + "/" + publicID
	expiresAt := time.Now().UTC().Add(s.cfg.Storage.UploadReservationTTL)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	if _, err := qtx.EnsureStorageUsage(ctx, db.EnsureStorageUsageParams{
		UserID:     ownerID,
		QuotaBytes: s.cfg.Storage.DefaultQuotaBytes,
	}); err != nil {
		return nil, err
	}

	if _, err := qtx.ReserveStorageBytes(ctx, db.ReserveStorageBytesParams{
		Bytes:  req.SizeBytes,
		UserID: ownerID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, middleware.NewAPIError(http.StatusInsufficientStorage, "QUOTA_EXCEEDED", "Storage quota exceeded. Free up space or empty Trash before uploading.")
		}
		return nil, err
	}

	res, err := qtx.CreateUploadReservation(ctx, db.CreateUploadReservationParams{
		OwnerID:            ownerID,
		PhotoID:            photoID,
		CloudinaryPublicID: fullPublicID,
		ExpectedFilename:   req.Filename,
		ExpectedMimeType:   mimeLower,
		ReservedBytes:      req.SizeBytes,
		Sha256Checksum:     strings.ToLower(strings.TrimSpace(req.Sha256Checksum)),
		ExpiresAt:          pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	var notificationURL string
	if strings.HasPrefix(s.cfg.App.AppURL, "https://") {
		notificationURL = strings.TrimRight(s.cfg.App.AppURL, "/") + "/api/v1/webhooks/cloudinary"
	}

	signed, err := s.cloudinary.GenerateUploadSignature(
		ownerID.String(),
		photoID.String(),
		publicID,
		req.Sha256Checksum,
		notificationURL,
	)
	if err != nil {
		return nil, err
	}

	return &UploadSignatureResponse{
		ReservationID: res.ID,
		PhotoID:       photoID,
		ExpiresAt:     expiresAt,
		Upload:        *signed,
	}, nil
}

// CompleteClientUpload verifies Cloudinary's signed upload response and records the photo idempotently.
func (s *Service) CompleteClientUpload(ctx context.Context, ownerID uuid.UUID, req CompleteUploadRequest) (*PhotoDTO, error) {
	if s.cloudinary == nil || !s.cloudinary.IsConfigured() {
		return nil, middleware.NewAPIError(http.StatusServiceUnavailable, "CLOUDINARY_NOT_CONFIGURED", "Cloudinary integration is not configured.")
	}

	if err := s.cloudinary.VerifyUploadResponseSignature(req.PublicID, req.Version, req.Signature); err != nil {
		return nil, middleware.Unauthorized("Invalid Cloudinary upload verification signature.")
	}

	res, err := s.queries.GetUploadReservationByPublicID(ctx, req.PublicID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, middleware.NotFound("Upload reservation not found.")
		}
		return nil, err
	}
	if res.OwnerID != ownerID {
		return nil, middleware.Forbidden("You do not own this upload reservation.")
	}

	filename := req.OriginalName
	if filename == "" {
		filename = res.ExpectedFilename
	}
	sha := strings.ToLower(strings.TrimSpace(req.Sha256Checksum))
	if sha == "" {
		sha = res.Sha256Checksum
	}

	photo, err := s.persistUploadedPhoto(ctx, uploadPersistInput{
		Reservation: res,
		AssetID:     req.AssetID,
		PublicID:    req.PublicID,
		Version:     req.Version,
		Format:      req.Format,
		Bytes:       req.Bytes,
		Width:       req.Width,
		Height:      req.Height,
		Filename:    filename,
		Sha256:      sha,
		Exif:        req.Exif,
	})
	if err != nil {
		return nil, err
	}
	dto := s.toDTO(photo, false)
	return &dto, nil
}

// HandleCloudinaryWebhook verifies signed Cloudinary webhooks and commits uploads idempotently.
func (s *Service) HandleCloudinaryWebhook(ctx context.Context, rawBody []byte, timestampHeader, signatureHeader string) error {
	if err := s.cloudinary.VerifyWebhookSignature(rawBody, timestampHeader, signatureHeader); err != nil {
		return middleware.Unauthorized("Invalid Cloudinary webhook signature.")
	}

	var payload struct {
		NotificationType string         `json:"notification_type"`
		AssetID          string         `json:"asset_id"`
		PublicID         string         `json:"public_id"`
		Version          int64          `json:"version"`
		Format           string         `json:"format"`
		Bytes            int64          `json:"bytes"`
		Width            int32          `json:"width"`
		Height           int32          `json:"height"`
		OriginalFilename string         `json:"original_filename"`
		ImageMetadata    map[string]any `json:"image_metadata"`
		Context          struct {
			Custom map[string]string `json:"custom"`
		} `json:"context"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return middleware.BadRequest("Invalid Cloudinary webhook JSON payload.")
	}

	if payload.NotificationType != "upload" && payload.NotificationType != "" {
		return nil
	}
	if payload.PublicID == "" || payload.AssetID == "" {
		return middleware.BadRequest("Missing asset_id or public_id in webhook payload.")
	}

	res, err := s.queries.GetUploadReservationByPublicID(ctx, payload.PublicID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Ignore untracked external uploads safely.
		}
		return err
	}

	filename := payload.OriginalFilename
	if filename == "" {
		filename = res.ExpectedFilename
	}
	sha := payload.Context.Custom["sha256"]
	if sha == "" {
		sha = res.Sha256Checksum
	}

	_, err = s.persistUploadedPhoto(ctx, uploadPersistInput{
		Reservation: res,
		AssetID:     payload.AssetID,
		PublicID:    payload.PublicID,
		Version:     payload.Version,
		Format:      payload.Format,
		Bytes:       payload.Bytes,
		Width:       payload.Width,
		Height:      payload.Height,
		Filename:    filename,
		Sha256:      sha,
		Exif:        payload.ImageMetadata,
	})
	return err
}

type uploadPersistInput struct {
	Reservation db.UploadReservation
	AssetID     string
	PublicID    string
	Version     int64
	Format      string
	Bytes       int64
	Width       int32
	Height      int32
	Filename    string
	Sha256      string
	Exif        map[string]any
}

func (s *Service) persistUploadedPhoto(ctx context.Context, in uploadPersistInput) (db.Photo, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return db.Photo{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	// Idempotent guard: if photo already exists, return without double-counting quota.
	if existing, err := qtx.GetPhotoByPublicID(ctx, in.PublicID); err == nil {
		if in.Reservation.Status == "reserved" {
			_ = qtx.CompleteUploadReservation(ctx, in.Reservation.ID)
		}
		if err := tx.Commit(ctx); err != nil {
			return db.Photo{}, err
		}
		return existing, nil
	}

	exifBytes := []byte(`{}`)
	if in.Exif != nil {
		if b, mErr := json.Marshal(in.Exif); mErr == nil {
			exifBytes = b
		}
	}
	camMake, camModel, capturedAt := extractEXIFBasics(in.Exif)

	initialStatus := "pending"
	if !s.cfg.Features.AIImageAnalysisEnabled {
		initialStatus = "skipped"
	}

	photo, err := qtx.UpsertPhotoFromWebhook(ctx, db.UpsertPhotoFromWebhookParams{
		ID:                     in.Reservation.PhotoID,
		OwnerID:                in.Reservation.OwnerID,
		CloudinaryAssetID:      in.AssetID,
		CloudinaryPublicID:     in.PublicID,
		CloudinaryDeliveryType: "authenticated",
		CloudinaryVersion:      in.Version,
		OriginalFilename:       in.Filename,
		MimeType:               in.Reservation.ExpectedMimeType,
		Format:                 strings.ToLower(in.Format),
		FileSizeBytes:          in.Bytes,
		Width:                  in.Width,
		Height:                 in.Height,
		ExifMetadata:           exifBytes,
		CameraMake:             camMake,
		CameraModel:            camModel,
		LocationName:           "",
		Sha256Checksum:         in.Sha256,
		ProcessingStatus:       initialStatus,
		CapturedAt:             capturedAt,
	})
	if err != nil {
		return db.Photo{}, err
	}

	if in.Reservation.Status == "reserved" {
		if err := qtx.CompleteUploadReservation(ctx, in.Reservation.ID); err != nil {
			return db.Photo{}, err
		}
		if err := qtx.CommitUploadedBytes(ctx, db.CommitUploadedBytesParams{
			ReservedBytes: in.Reservation.ReservedBytes,
			ActualBytes:   in.Bytes,
			UserID:        in.Reservation.OwnerID,
		}); err != nil {
			return db.Photo{}, err
		}
	}

	if initialStatus == "pending" {
		idemKey := fmt.Sprintf("analyze:%s:%s:%d", photo.ID.String(), in.Sha256, in.Version)
		if _, err := qtx.EnqueueProcessingJob(ctx, db.EnqueueProcessingJobParams{
			OwnerID:        in.Reservation.OwnerID,
			PhotoID:        pgtype.UUID{Bytes: photo.ID, Valid: true},
			JobType:        "analyze_photo",
			Priority:       10,
			MaxAttempts:    int32(s.cfg.Worker.MaxRetries),
			Payload:        []byte(`{}`),
			IdempotencyKey: idemKey,
			NextRunAt:      pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		}); err != nil {
			return db.Photo{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return db.Photo{}, err
	}

	if s.notifier != nil && initialStatus == "pending" {
		s.notifier.Notify()
	}

	return photo, nil
}

// ListPhotos returns cursor-paginated gallery items owned by the user.
func (s *Service) ListPhotos(ctx context.Context, ownerID uuid.UUID, f ListPhotosFilter) ([]PhotoDTO, string, bool, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 30
	}

	params := db.ListPhotosCursorParams{
		OwnerID:   ownerID,
		PageLimit: int32(f.Limit + 1),
	}
	if f.Category != "" {
		params.Category = pgtype.Text{String: f.Category, Valid: true}
	}
	if f.FavoritesOnly != nil {
		params.FavoritesOnly = pgtype.Bool{Bool: *f.FavoritesOnly, Valid: true}
	}
	if f.IsScreenshot != nil {
		params.IsScreenshot = pgtype.Bool{Bool: *f.IsScreenshot, Valid: true}
	}
	if f.IsDocument != nil {
		params.IsDocument = pgtype.Bool{Bool: *f.IsDocument, Valid: true}
	}
	if f.HasPeople != nil {
		params.HasPeople = pgtype.Bool{Bool: *f.HasPeople, Valid: true}
	}
	if f.DateFrom != nil {
		params.DateFrom = pgtype.Timestamptz{Time: *f.DateFrom, Valid: true}
	}
	if f.DateTo != nil {
		params.DateTo = pgtype.Timestamptz{Time: *f.DateTo, Valid: true}
	}
	if ct, cid, ok := parseCursor(f.Cursor); ok {
		params.CursorTime = pgtype.Timestamptz{Time: ct, Valid: true}
		params.CursorID = pgtype.UUID{Bytes: cid, Valid: true}
	}

	rows, err := s.queries.ListPhotosCursor(ctx, params)
	if err != nil {
		return nil, "", false, err
	}

	hasMore := len(rows) > f.Limit
	if hasMore {
		rows = rows[:f.Limit]
	}

	items := make([]PhotoDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.rowToDTO(r))
	}

	var nextCursor string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor = formatCursor(last.UploadedAt.Time, last.ID)
	}
	return items, nextCursor, hasMore, nil
}

// GetPhotoDetail retrieves photo metadata, tags, albums, signed URLs, and full MongoDB AI document.
func (s *Service) GetPhotoDetail(ctx context.Context, ownerID, photoID uuid.UUID) (*PhotoDetailDTO, error) {
	row, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID})
	if err != nil {
		return nil, err
	}

	tags, err := s.queries.ListPhotoTags(ctx, photoID)
	if err != nil {
		return nil, err
	}
	albums, err := s.queries.ListPhotoAlbums(ctx, db.ListPhotoAlbumsParams{PhotoID: photoID, OwnerID: ownerID})
	if err != nil {
		return nil, err
	}

	var analysisDoc bson.M
	if s.mongo != nil {
		_ = s.mongo.DB.Collection(database.CollectionPhotoAIAnalysis).
			FindOne(ctx, bson.M{"photo_id": photoID.String(), "owner_id": ownerID.String()}).
			Decode(&analysisDoc)
	}

	dto := s.photoRowToDTO(db.Photo{
		ID:                     row.ID,
		OwnerID:                row.OwnerID,
		CloudinaryAssetID:      row.CloudinaryAssetID,
		CloudinaryPublicID:     row.CloudinaryPublicID,
		CloudinaryDeliveryType: row.CloudinaryDeliveryType,
		CloudinaryVersion:      row.CloudinaryVersion,
		OriginalFilename:       row.OriginalFilename,
		MimeType:               row.MimeType,
		Format:                 row.Format,
		FileSizeBytes:          row.FileSizeBytes,
		Width:                  row.Width,
		Height:                 row.Height,
		Title:                  row.Title,
		ShortCaption:           row.ShortCaption,
		DetailedDescription:    row.DetailedDescription,
		PrimaryCategory:        row.PrimaryCategory,
		SceneDescription:       row.SceneDescription,
		QualityAssessment:      row.QualityAssessment,
		ExtractedText:          row.ExtractedText,
		DominantColors:         row.DominantColors,
		DetectedObjects:        row.DetectedObjects,
		ExifMetadata:           row.ExifMetadata,
		CameraMake:             row.CameraMake,
		CameraModel:            row.CameraModel,
		LocationName:           row.LocationName,
		Latitude:               row.Latitude,
		Longitude:              row.Longitude,
		Sha256Checksum:         row.Sha256Checksum,
		HasPeople:              row.HasPeople,
		IsScreenshot:           row.IsScreenshot,
		IsDocument:             row.IsDocument,
		ProcessingStatus:       row.ProcessingStatus,
		AnalysisVersion:        row.AnalysisVersion,
		EditedTransformation:   row.EditedTransformation,
		CapturedAt:             row.CapturedAt,
		UploadedAt:             row.UploadedAt,
		DeletedAt:              row.DeletedAt,
		PurgeAfter:             row.PurgeAfter,
	}, row.IsFavorite)

	return &PhotoDetailDTO{
		Photo:      dto,
		Tags:       tags,
		Albums:     albums,
		AIAnalysis: analysisDoc,
	}, nil
}

// UpdateMetadata updates user-editable photo fields.
func (s *Service) UpdateMetadata(ctx context.Context, ownerID, photoID uuid.UUID, req UpdateMetadataRequest) (*PhotoDTO, error) {
	params := db.UpdatePhotoUserMetadataParams{
		ID:      photoID,
		OwnerID: ownerID,
	}
	if req.Title != nil {
		params.Title = pgtype.Text{String: strings.TrimSpace(*req.Title), Valid: true}
	}
	if req.ShortCaption != nil {
		params.ShortCaption = pgtype.Text{String: strings.TrimSpace(*req.ShortCaption), Valid: true}
	}
	if req.DetailedDescription != nil {
		params.DetailedDescription = pgtype.Text{String: strings.TrimSpace(*req.DetailedDescription), Valid: true}
	}
	if req.LocationName != nil {
		params.LocationName = pgtype.Text{String: strings.TrimSpace(*req.LocationName), Valid: true}
	}
	if req.CapturedAt != nil {
		params.CapturedAt = pgtype.Timestamptz{Time: *req.CapturedAt, Valid: true}
	}

	updated, err := s.queries.UpdatePhotoUserMetadata(ctx, params)
	if err != nil {
		return nil, err
	}
	row, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: updated.ID, OwnerID: ownerID})
	if err != nil {
		return nil, err
	}
	dto := s.toDTO(updated, row.IsFavorite)
	return &dto, nil
}

// PreviewEdit builds a live signed preview URL for validated Cloudinary edit parameters without mutating the database.
func (s *Service) PreviewEdit(ctx context.Context, ownerID, photoID uuid.UUID, opts cloudinary.EditOptions) (string, string, error) {
	row, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID})
	if err != nil {
		return "", "", err
	}
	transform, err := cloudinary.ValidateAndBuildEditTransformation(opts)
	if err != nil {
		return "", "", middleware.BadRequest(err.Error())
	}
	url := s.cloudinary.BuildCustomSignedURL(row.CloudinaryPublicID, row.CloudinaryDeliveryType, row.CloudinaryVersion, transform)
	return url, transform, nil
}

// SaveEdit validates and persists non-destructive Cloudinary edit transformations on the photo.
func (s *Service) SaveEdit(ctx context.Context, ownerID, photoID uuid.UUID, opts cloudinary.EditOptions) (*PhotoDTO, error) {
	transform, err := cloudinary.ValidateAndBuildEditTransformation(opts)
	if err != nil {
		return nil, middleware.BadRequest(err.Error())
	}
	updated, err := s.queries.UpdatePhotoEditTransform(ctx, db.UpdatePhotoEditTransformParams{
		EditedTransformation: transform,
		ID:                   photoID,
		OwnerID:              ownerID,
	})
	if err != nil {
		return nil, err
	}
	dto := s.toDTO(updated, false)
	return &dto, nil
}

// SetFavorite stars or unstars a photo for the authenticated user.
func (s *Service) SetFavorite(ctx context.Context, ownerID, photoID uuid.UUID, favorite bool) error {
	if _, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID}); err != nil {
		return err
	}
	if favorite {
		return s.queries.UpsertFavorite(ctx, db.UpsertFavoriteParams{UserID: ownerID, PhotoID: photoID})
	}
	return s.queries.DeleteFavorite(ctx, db.DeleteFavoriteParams{UserID: ownerID, PhotoID: photoID})
}

// MoveToTrash soft-deletes a photo and moves its byte count to trashed_bytes.
func (s *Service) MoveToTrash(ctx context.Context, ownerID, photoID uuid.UUID) error {
	retentionDays := s.cfg.Storage.TrashRetentionDays
	if settings, err := s.queries.GetUserSettings(ctx, ownerID); err == nil && settings.TrashRetentionDays > 0 {
		retentionDays = int(settings.TrashRetentionDays)
	}
	purgeAfter := time.Now().UTC().AddDate(0, 0, retentionDays)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	deleted, err := qtx.SoftDeletePhoto(ctx, db.SoftDeletePhotoParams{
		PurgeAfter: pgtype.Timestamptz{Time: purgeAfter, Valid: true},
		ID:         photoID,
		OwnerID:    ownerID,
	})
	if err != nil {
		return err
	}

	if err := qtx.MoveUsedToTrashedBytes(ctx, db.MoveUsedToTrashedBytesParams{
		Bytes:  deleted.FileSizeBytes,
		UserID: ownerID,
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// RestoreFromTrash restores a soft-deleted photo back to active gallery.
func (s *Service) RestoreFromTrash(ctx context.Context, ownerID, photoID uuid.UUID) (*PhotoDTO, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	restored, err := qtx.RestorePhoto(ctx, db.RestorePhotoParams{
		ID:      photoID,
		OwnerID: ownerID,
	})
	if err != nil {
		return nil, err
	}

	if err := qtx.RestoreTrashedToUsedBytes(ctx, db.RestoreTrashedToUsedBytesParams{
		Bytes:  restored.FileSizeBytes,
		UserID: ownerID,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	dto := s.toDTO(restored, false)
	return &dto, nil
}

// PermanentDelete removes a photo from Cloudinary, PostgreSQL, and MongoDB.
func (s *Service) PermanentDelete(ctx context.Context, ownerID, photoID uuid.UUID) error {
	row, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID})
	if err != nil {
		return err
	}

	if s.cloudinary != nil && s.cloudinary.IsConfigured() {
		if err := s.cloudinary.DestroyAsset(ctx, row.CloudinaryPublicID, row.CloudinaryDeliveryType); err != nil {
			return fmt.Errorf("delete cloudinary asset: %w", err)
		}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	deleted, err := qtx.DeletePhotoPermanent(ctx, db.DeletePhotoPermanentParams{ID: photoID, OwnerID: ownerID})
	if err != nil {
		return err
	}

	if deleted.DeletedAt.Valid {
		err = qtx.PurgeTrashedBytes(ctx, db.PurgeTrashedBytesParams{Bytes: deleted.FileSizeBytes, UserID: ownerID})
	} else {
		err = qtx.PurgeActiveBytes(ctx, db.PurgeActiveBytesParams{Bytes: deleted.FileSizeBytes, UserID: ownerID})
	}
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if s.mongo != nil {
		_, _ = s.mongo.DB.Collection(database.CollectionPhotoAIAnalysis).DeleteMany(ctx, bson.M{"photo_id": photoID.String()})
		_, _ = s.mongo.DB.Collection(database.CollectionAIProcessingLogs).DeleteMany(ctx, bson.M{"photo_id": photoID.String()})
	}
	return nil
}

// ListTrash returns cursor-paginated trashed photos.
func (s *Service) ListTrash(ctx context.Context, ownerID uuid.UUID, cursor string, limit int) ([]PhotoDTO, string, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	params := db.ListTrashedPhotosCursorParams{
		OwnerID:   ownerID,
		PageLimit: int32(limit + 1),
	}
	if ct, cid, ok := parseCursor(cursor); ok {
		params.CursorTime = pgtype.Timestamptz{Time: ct, Valid: true}
		params.CursorID = pgtype.UUID{Bytes: cid, Valid: true}
	}

	rows, err := s.queries.ListTrashedPhotosCursor(ctx, params)
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	out := make([]PhotoDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toDTO(r, false))
	}
	var nextCursor string
	if hasMore && len(rows) > 0 && rows[len(rows)-1].DeletedAt.Valid {
		last := rows[len(rows)-1]
		nextCursor = formatCursor(last.DeletedAt.Time, last.ID)
	}
	return out, nextCursor, hasMore, nil
}

// EmptyTrash permanently deletes all photos in the user's Trash.
func (s *Service) EmptyTrash(ctx context.Context, ownerID uuid.UUID) (int, error) {
	trashed, err := s.queries.ListAllTrashedPhotosByOwner(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, p := range trashed {
		if err := s.PermanentDelete(ctx, ownerID, p.ID); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// BulkAction runs batch operations over user-owned photo IDs.
func (s *Service) BulkAction(ctx context.Context, ownerID uuid.UUID, req BulkPhotoRequest) (int, error) {
	affected := 0
	switch req.Action {
	case "favorite":
		for _, id := range req.PhotoIDs {
			if err := s.SetFavorite(ctx, ownerID, id, true); err == nil {
				affected++
			}
		}
	case "unfavorite":
		for _, id := range req.PhotoIDs {
			if err := s.SetFavorite(ctx, ownerID, id, false); err == nil {
				affected++
			}
		}
	case "trash":
		for _, id := range req.PhotoIDs {
			if err := s.MoveToTrash(ctx, ownerID, id); err == nil {
				affected++
			}
		}
	case "restore":
		for _, id := range req.PhotoIDs {
			if _, err := s.RestoreFromTrash(ctx, ownerID, id); err == nil {
				affected++
			}
		}
	case "delete_permanent":
		for _, id := range req.PhotoIDs {
			if err := s.PermanentDelete(ctx, ownerID, id); err == nil {
				affected++
			}
		}
	case "add_to_album":
		if req.AlbumID == nil {
			return 0, middleware.BadRequest("album_id is required for add_to_album action")
		}
		if _, err := s.queries.GetAlbumByID(ctx, db.GetAlbumByIDParams{ID: *req.AlbumID, OwnerID: ownerID}); err != nil {
			return 0, err
		}
		for _, id := range req.PhotoIDs {
			if err := s.queries.AddPhotoToAlbum(ctx, db.AddPhotoToAlbumParams{
				ID:      *req.AlbumID,
				OwnerID: ownerID,
				ID_2:    id,
			}); err == nil {
				affected++
			}
		}
	default:
		return 0, middleware.BadRequest("Unsupported bulk action: " + req.Action)
	}
	return affected, nil
}

// ReprocessAI queues a fresh Gemini analysis job for a photo owned by the user.
func (s *Service) ReprocessAI(ctx context.Context, ownerID, photoID uuid.UUID) error {
	if _, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID}); err != nil {
		return err
	}
	if err := s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
		ID:               photoID,
		OwnerID:          ownerID,
		ProcessingStatus: "pending",
	}); err != nil {
		return err
	}
	_, err := s.queries.EnqueueProcessingJob(ctx, db.EnqueueProcessingJobParams{
		OwnerID:        ownerID,
		PhotoID:        pgtype.UUID{Bytes: photoID, Valid: true},
		JobType:        "analyze_photo",
		Priority:       20,
		MaxAttempts:    int32(s.cfg.Worker.MaxRetries),
		Payload:        []byte(`{"force":true}`),
		IdempotencyKey: fmt.Sprintf("reprocess:%s:%d", photoID.String(), time.Now().UnixNano()),
		NextRunAt:      pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		return err
	}
	if s.notifier != nil {
		s.notifier.Notify()
	}
	return nil
}

// FindDuplicates detects exact SHA-256 and perceptual dHash duplicate clusters without mutating data.
func (s *Service) FindDuplicates(ctx context.Context, ownerID uuid.UUID) ([]DuplicateGroup, int64, error) {
	all, err := s.queries.ListPhotosWithHashesByOwner(ctx, ownerID)
	if err != nil {
		return nil, 0, err
	}

	groups := make([]DuplicateGroup, 0)
	groupedExact := make(map[uuid.UUID]bool)
	var totalSavings int64

	// 1. Exact SHA-256 duplicate clusters
	bySHA := make(map[string][]db.Photo)
	for _, p := range all {
		if p.Sha256Checksum != "" {
			bySHA[p.Sha256Checksum] = append(bySHA[p.Sha256Checksum], p)
		}
	}
	for sha, items := range bySHA {
		if len(items) < 2 {
			continue
		}
		var savings int64
		dtos := make([]PhotoDTO, 0, len(items))
		for idx, item := range items {
			groupedExact[item.ID] = true
			dtos = append(dtos, s.toDTO(item, false))
			if idx > 0 {
				savings += item.FileSizeBytes
			}
		}
		totalSavings += savings
		groups = append(groups, DuplicateGroup{
			GroupKey:         "sha256:" + sha[:12],
			MatchType:        "exact_sha256",
			EstimatedSavings: savings,
			Photos:           dtos,
		})
	}

	// 2. Perceptual hash clusters (Hamming distance <= 6)
	visited := make(map[uuid.UUID]bool)
	for i := 0; i < len(all); i++ {
		if groupedExact[all[i].ID] || visited[all[i].ID] || !all[i].Phash.Valid {
			continue
		}
		cluster := []db.Photo{all[i]}
		visited[all[i].ID] = true
		for j := i + 1; j < len(all); j++ {
			if groupedExact[all[j].ID] || visited[all[j].ID] || !all[j].Phash.Valid {
				continue
			}
			if HammingDistance(all[i].Phash.Int64, all[j].Phash.Int64) <= 6 {
				visited[all[j].ID] = true
				cluster = append(cluster, all[j])
			}
		}
		if len(cluster) >= 2 {
			// Keep largest resolution/size first as suggested original
			slices.SortFunc(cluster, func(a, b db.Photo) int {
				areaA := int64(a.Width) * int64(a.Height)
				areaB := int64(b.Width) * int64(b.Height)
				if areaB > areaA {
					return 1
				}
				if areaB < areaA {
					return -1
				}
				return int(b.FileSizeBytes - a.FileSizeBytes)
			})
			var savings int64
			dtos := make([]PhotoDTO, 0, len(cluster))
			for idx, item := range cluster {
				dtos = append(dtos, s.toDTO(item, false))
				if idx > 0 {
					savings += item.FileSizeBytes
				}
			}
			totalSavings += savings
			groups = append(groups, DuplicateGroup{
				GroupKey:         fmt.Sprintf("phash:%x", uint64(cluster[0].Phash.Int64)),
				MatchType:        "perceptual_hash",
				EstimatedSavings: savings,
				Photos:           dtos,
			})
		}
	}

	return groups, totalSavings, nil
}

// ListCategories returns category summaries with user photo counts.
func (s *Service) ListCategories(ctx context.Context, ownerID uuid.UUID) ([]db.ListCategoriesWithCountsRow, error) {
	return s.queries.ListCategoriesWithCounts(ctx, ownerID)
}

// ListPlaces returns location clusters with cover thumbnails.
func (s *Service) ListPlaces(ctx context.Context, ownerID uuid.UUID) ([]map[string]any, error) {
	rows, err := s.queries.ListPlacesSummary(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var coverURL string
		if p, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: r.CoverPhotoID, OwnerID: ownerID}); err == nil {
			coverURL = s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation).Thumbnail
		}
		out = append(out, map[string]any{
			"location_name":  r.LocationName,
			"photo_count":    r.PhotoCount,
			"latest_at":      r.LatestAt,
			"cover_photo_id": r.CoverPhotoID,
			"cover_url":      coverURL,
		})
	}
	return out, nil
}

func (s *Service) rowToDTO(r db.ListPhotosCursorRow) PhotoDTO {
	return s.photoRowToDTO(db.Photo{
		ID:                     r.ID,
		OwnerID:                r.OwnerID,
		CloudinaryAssetID:      r.CloudinaryAssetID,
		CloudinaryPublicID:     r.CloudinaryPublicID,
		CloudinaryDeliveryType: r.CloudinaryDeliveryType,
		CloudinaryVersion:      r.CloudinaryVersion,
		OriginalFilename:       r.OriginalFilename,
		MimeType:               r.MimeType,
		Format:                 r.Format,
		FileSizeBytes:          r.FileSizeBytes,
		Width:                  r.Width,
		Height:                 r.Height,
		Title:                  r.Title,
		ShortCaption:           r.ShortCaption,
		DetailedDescription:    r.DetailedDescription,
		PrimaryCategory:        r.PrimaryCategory,
		SceneDescription:       r.SceneDescription,
		QualityAssessment:      r.QualityAssessment,
		ExtractedText:          r.ExtractedText,
		DominantColors:         r.DominantColors,
		DetectedObjects:        r.DetectedObjects,
		ExifMetadata:           r.ExifMetadata,
		CameraMake:             r.CameraMake,
		CameraModel:            r.CameraModel,
		LocationName:           r.LocationName,
		Latitude:               r.Latitude,
		Longitude:              r.Longitude,
		Sha256Checksum:         r.Sha256Checksum,
		HasPeople:              r.HasPeople,
		IsScreenshot:           r.IsScreenshot,
		IsDocument:             r.IsDocument,
		ProcessingStatus:       r.ProcessingStatus,
		AnalysisVersion:        r.AnalysisVersion,
		EditedTransformation:   r.EditedTransformation,
		CapturedAt:             r.CapturedAt,
		UploadedAt:             r.UploadedAt,
		DeletedAt:              r.DeletedAt,
		PurgeAfter:             r.PurgeAfter,
	}, r.IsFavorite)
}

func (s *Service) toDTO(p db.Photo, isFav bool) PhotoDTO {
	return s.photoRowToDTO(p, isFav)
}

func (s *Service) photoRowToDTO(p db.Photo, isFav bool) PhotoDTO {
	var colors []string
	_ = json.Unmarshal(p.DominantColors, &colors)
	if colors == nil {
		colors = []string{}
	}
	var objects []string
	_ = json.Unmarshal(p.DetectedObjects, &objects)
	if objects == nil {
		objects = []string{}
	}
	exifMap := map[string]any{}
	if len(p.ExifMetadata) > 0 {
		_ = json.Unmarshal(p.ExifMetadata, &exifMap)
	}

	dto := PhotoDTO{
		ID:                   p.ID,
		OwnerID:              p.OwnerID,
		CloudinaryAssetID:    p.CloudinaryAssetID,
		CloudinaryPublicID:   p.CloudinaryPublicID,
		OriginalFilename:     p.OriginalFilename,
		MimeType:             p.MimeType,
		Format:               p.Format,
		FileSizeBytes:        p.FileSizeBytes,
		Width:                p.Width,
		Height:               p.Height,
		Title:                p.Title,
		ShortCaption:         p.ShortCaption,
		DetailedDescription:  p.DetailedDescription,
		PrimaryCategory:      p.PrimaryCategory,
		SceneDescription:     p.SceneDescription,
		QualityAssessment:    p.QualityAssessment,
		ExtractedText:        p.ExtractedText,
		DominantColors:       colors,
		DetectedObjects:      objects,
		ExifMetadata:         exifMap,
		CameraMake:           p.CameraMake,
		CameraModel:          p.CameraModel,
		LocationName:         p.LocationName,
		Sha256Checksum:       p.Sha256Checksum,
		HasPeople:            p.HasPeople,
		IsScreenshot:         p.IsScreenshot,
		IsDocument:           p.IsDocument,
		ProcessingStatus:     p.ProcessingStatus,
		AnalysisVersion:      p.AnalysisVersion,
		EditedTransformation: p.EditedTransformation,
		IsFavorite:           isFav,
		UploadedAt:           p.UploadedAt.Time,
		URLs:                 s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation),
	}
	if p.Latitude.Valid {
		v := p.Latitude.Float64
		dto.Latitude = &v
	}
	if p.Longitude.Valid {
		v := p.Longitude.Float64
		dto.Longitude = &v
	}
	if p.CapturedAt.Valid {
		t := p.CapturedAt.Time
		dto.CapturedAt = &t
	}
	if p.DeletedAt.Valid {
		t := p.DeletedAt.Time
		dto.DeletedAt = &t
	}
	if p.PurgeAfter.Valid {
		t := p.PurgeAfter.Time
		dto.PurgeAfter = &t
	}
	return dto
}

func extractEXIFBasics(exif map[string]any) (string, string, pgtype.Timestamptz) {
	if exif == nil {
		return "", "", pgtype.Timestamptz{}
	}
	strVal := func(keys ...string) string {
		for _, k := range keys {
			if raw, ok := exif[k]; ok {
				if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
		return ""
	}
	makeStr := strVal("Make", "make")
	modelStr := strVal("Model", "model")
	var captured pgtype.Timestamptz
	if dt := strVal("DateTimeOriginal", "CreateDate", "DateTime"); dt != "" {
		for _, layout := range []string{"2006:01:02 15:04:05", time.RFC3339, "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, dt); err == nil {
				captured = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
				break
			}
		}
	}
	return makeStr, modelStr, captured
}

func formatCursor(t time.Time, id uuid.UUID) string {
	return strconv.FormatInt(t.UnixNano(), 10) + "_" + id.String()
}

func parseCursor(raw string) (time.Time, uuid.UUID, bool) {
	parts := strings.SplitN(strings.TrimSpace(raw), "_", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.Nil, false
	}
	ns, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	return time.Unix(0, ns).UTC(), id, true
}
