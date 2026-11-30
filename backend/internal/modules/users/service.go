package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	fb "github.com/gallerygo/backend/internal/integrations/firebase"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Service manages user accounts, onboarding, consent settings, notifications, export, and deletion.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	mongo      *database.MongoStore
	cloudinary *cloudinary.Client
	cfg        *config.Config
}

// NewService constructs a users Service.
func NewService(
	pool *pgxpool.Pool,
	mongo *database.MongoStore,
	cld *cloudinary.Client,
	cfg *config.Config,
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
	}
}

// ProfileResponse combines user profile, settings, and storage summary for authenticated bootstrap.
type ProfileResponse struct {
	User     db.User         `json:"user"`
	Settings db.UserSetting  `json:"settings"`
	Storage  db.StorageUsage `json:"storage"`
}

// UpdateProfileRequest holds user-editable profile fields.
type UpdateProfileRequest struct {
	DisplayName *string `json:"display_name"`
	AvatarURL   *string `json:"avatar_url"`
}

// UpdateSettingsRequest holds user-editable privacy, consent, and UI settings.
type UpdateSettingsRequest struct {
	AIAnalysisEnabled   *bool   `json:"ai_analysis_enabled"`
	FaceGroupingConsent *bool   `json:"face_grouping_consent"`
	AutoSmartAlbums     *bool   `json:"auto_smart_albums"`
	EmailNotifications  *bool   `json:"email_notifications"`
	UploadNotifications *bool   `json:"upload_notifications"`
	Theme               *string `json:"theme"`
	DefaultGalleryView  *string `json:"default_gallery_view"`
	TrashRetentionDays  *int32  `json:"trash_retention_days"`
}

// OnboardingRequest captures initial privacy consents and profile setup.
type OnboardingRequest struct {
	DisplayName         *string `json:"display_name"`
	AIAnalysisEnabled   bool    `json:"ai_analysis_enabled"`
	FaceGroupingConsent bool    `json:"face_grouping_consent"`
	AutoSmartAlbums     bool    `json:"auto_smart_albums"`
}

// ResolveFromFirebase implements middleware.UserResolver by syncing the verified Firebase user in a transaction.
func (s *Service) ResolveFromFirebase(ctx context.Context, info *fb.TokenInfo) (*middleware.AuthUser, error) {
	if s.pool == nil {
		return nil, errors.New("postgres is not configured")
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	user, err := qtx.UpsertUserByFirebaseUID(ctx, db.UpsertUserByFirebaseUIDParams{
		FirebaseUid:   info.UID,
		Email:         info.Email,
		EmailVerified: info.EmailVerified,
		DisplayName:   info.DisplayName,
		AvatarUrl:     info.AvatarURL,
		AuthProvider:  info.SignInProvider,
	})
	if err != nil {
		return nil, err
	}

	if _, err := qtx.EnsureUserSettings(ctx, user.ID); err != nil {
		return nil, err
	}
	if _, err := qtx.EnsureStorageUsage(ctx, db.EnsureStorageUsageParams{
		UserID:     user.ID,
		QuotaBytes: s.cfg.Storage.DefaultQuotaBytes,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	var onboarded *time.Time
	if user.OnboardedAt.Valid {
		t := user.OnboardedAt.Time
		onboarded = &t
	}

	return &middleware.AuthUser{
		ID:            user.ID,
		FirebaseUID:   user.FirebaseUid,
		Email:         user.Email,
		EmailVerified: user.EmailVerified,
		DisplayName:   user.DisplayName,
		AvatarURL:     user.AvatarUrl,
		Role:          user.Role,
		OnboardedAt:   onboarded,
	}, nil
}

// GetSessionProfile returns full user profile, settings, and storage usage.
func (s *Service) GetSessionProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	u, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	settings, err := s.queries.EnsureUserSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	storage, err := s.queries.EnsureStorageUsage(ctx, db.EnsureStorageUsageParams{
		UserID:     userID,
		QuotaBytes: s.cfg.Storage.DefaultQuotaBytes,
	})
	if err != nil {
		return nil, err
	}
	return &ProfileResponse{
		User:     u,
		Settings: settings,
		Storage:  storage,
	}, nil
}

// UpdateProfile updates user display name and avatar.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (db.User, error) {
	params := db.UpdateUserProfileParams{ID: userID}
	if req.DisplayName != nil {
		params.DisplayName = pgtype.Text{String: *req.DisplayName, Valid: true}
	}
	if req.AvatarURL != nil {
		params.AvatarUrl = pgtype.Text{String: *req.AvatarURL, Valid: true}
	}
	return s.queries.UpdateUserProfile(ctx, params)
}

// CompleteOnboarding applies initial AI/biometric consents and marks onboarding completed.
func (s *Service) CompleteOnboarding(ctx context.Context, userID uuid.UUID, req OnboardingRequest) (*ProfileResponse, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	if req.DisplayName != nil && *req.DisplayName != "" {
		if _, err := qtx.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
			ID:          userID,
			DisplayName: pgtype.Text{String: *req.DisplayName, Valid: true},
		}); err != nil {
			return nil, err
		}
	}

	if _, err := qtx.UpdateUserSettings(ctx, db.UpdateUserSettingsParams{
		UserID:              userID,
		AiAnalysisEnabled:   pgtype.Bool{Bool: req.AIAnalysisEnabled, Valid: true},
		FaceGroupingConsent: pgtype.Bool{Bool: req.FaceGroupingConsent, Valid: true},
		AutoSmartAlbums:     pgtype.Bool{Bool: req.AutoSmartAlbums, Valid: true},
	}); err != nil {
		return nil, err
	}

	if _, err := qtx.CompleteUserOnboarding(ctx, userID); err != nil {
		return nil, err
	}

	meta, _ := json.Marshal(map[string]any{
		"ai_analysis_enabled":   req.AIAnalysisEnabled,
		"face_grouping_consent": req.FaceGroupingConsent,
	})
	_ = qtx.InsertAuditLog(ctx, db.InsertAuditLogParams{
		UserID:       pgtype.UUID{Bytes: userID, Valid: true},
		Action:       "user.onboarding_completed",
		ResourceType: "user",
		ResourceID:   userID.String(),
		Metadata:     meta,
	})

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetSessionProfile(ctx, userID)
}

// GetSettings retrieves current user settings.
func (s *Service) GetSettings(ctx context.Context, userID uuid.UUID) (db.UserSetting, error) {
	return s.queries.EnsureUserSettings(ctx, userID)
}

// UpdateSettings updates preferences and deletes stored biometric data if face grouping consent is revoked.
func (s *Service) UpdateSettings(ctx context.Context, userID uuid.UUID, req UpdateSettingsRequest) (db.UserSetting, error) {
	if req.Theme != nil && *req.Theme != "light" && *req.Theme != "dark" && *req.Theme != "system" {
		return db.UserSetting{}, middleware.BadRequest("theme must be one of: light, dark, system")
	}
	if req.DefaultGalleryView != nil && *req.DefaultGalleryView != "masonry" && *req.DefaultGalleryView != "grid" && *req.DefaultGalleryView != "list" {
		return db.UserSetting{}, middleware.BadRequest("default_gallery_view must be one of: masonry, grid, list")
	}
	if req.TrashRetentionDays != nil && (*req.TrashRetentionDays < 1 || *req.TrashRetentionDays > 365) {
		return db.UserSetting{}, middleware.BadRequest("trash_retention_days must be between 1 and 365")
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return db.UserSetting{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	params := db.UpdateUserSettingsParams{UserID: userID}
	if req.AIAnalysisEnabled != nil {
		params.AiAnalysisEnabled = pgtype.Bool{Bool: *req.AIAnalysisEnabled, Valid: true}
	}
	if req.FaceGroupingConsent != nil {
		params.FaceGroupingConsent = pgtype.Bool{Bool: *req.FaceGroupingConsent, Valid: true}
		if !*req.FaceGroupingConsent {
			if err := qtx.DeleteAllBiometricsByOwner(ctx, userID); err != nil {
				return db.UserSetting{}, err
			}
			if err := qtx.DeleteAllPeopleByOwner(ctx, userID); err != nil {
				return db.UserSetting{}, err
			}
		}
	}
	if req.AutoSmartAlbums != nil {
		params.AutoSmartAlbums = pgtype.Bool{Bool: *req.AutoSmartAlbums, Valid: true}
	}
	if req.EmailNotifications != nil {
		params.EmailNotifications = pgtype.Bool{Bool: *req.EmailNotifications, Valid: true}
	}
	if req.UploadNotifications != nil {
		params.UploadNotifications = pgtype.Bool{Bool: *req.UploadNotifications, Valid: true}
	}
	if req.Theme != nil {
		params.Theme = pgtype.Text{String: *req.Theme, Valid: true}
	}
	if req.DefaultGalleryView != nil {
		params.DefaultGalleryView = pgtype.Text{String: *req.DefaultGalleryView, Valid: true}
	}
	if req.TrashRetentionDays != nil {
		params.TrashRetentionDays = pgtype.Int4{Int32: *req.TrashRetentionDays, Valid: true}
	}

	updated, err := qtx.UpdateUserSettings(ctx, params)
	if err != nil {
		return db.UserSetting{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return db.UserSetting{}, err
	}
	return updated, nil
}

// ListNotifications returns the user's recent notifications.
func (s *Service) ListNotifications(ctx context.Context, userID uuid.UUID, limit int32) ([]db.Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	return s.queries.ListNotificationsByUser(ctx, db.ListNotificationsByUserParams{
		UserID: userID,
		Limit:  limit,
	})
}

// MarkNotificationRead marks a single user-owned notification as read.
func (s *Service) MarkNotificationRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	return s.queries.MarkNotificationRead(ctx, db.MarkNotificationReadParams{
		ID:     notificationID,
		UserID: userID,
	})
}

// MarkAllNotificationsRead marks all unread notifications as read.
func (s *Service) MarkAllNotificationsRead(ctx context.Context, userID uuid.UUID) error {
	return s.queries.MarkAllNotificationsRead(ctx, userID)
}

// ExportData builds a portable JSON export of the user's account, photos metadata, albums, and share records.
func (s *Service) ExportData(ctx context.Context, userID uuid.UUID) (map[string]any, error) {
	profile, err := s.GetSessionProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	photos, err := s.queries.ListPhotosWithHashesByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	albums, err := s.queries.ListAlbumsByOwner(ctx, db.ListAlbumsByOwnerParams{OwnerID: userID})
	if err != nil {
		return nil, err
	}
	shares, err := s.queries.ListSharedLinksByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}

	_ = s.queries.InsertAuditLog(ctx, db.InsertAuditLogParams{
		UserID:       pgtype.UUID{Bytes: userID, Valid: true},
		Action:       "user.data_exported",
		ResourceType: "user",
		ResourceID:   userID.String(),
		Metadata:     []byte(`{}`),
	})

	return map[string]any{
		"exported_at":  time.Now().UTC(),
		"profile":      profile,
		"photos":       photos,
		"albums":       albums,
		"shared_links": shares,
	}, nil
}

// DeleteAccount deletes all owned Cloudinary assets, clears MongoDB records, and deletes the user record.
func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	photos, err := s.queries.ListPhotosWithHashesByOwner(ctx, userID)
	if err != nil {
		return err
	}
	trashed, err := s.queries.ListAllTrashedPhotosByOwner(ctx, userID)
	if err != nil {
		return err
	}
	allPhotos := append(photos, trashed...)

	if s.cloudinary != nil && s.cloudinary.IsConfigured() {
		for _, p := range allPhotos {
			if destroyErr := s.cloudinary.DestroyAsset(ctx, p.CloudinaryPublicID, p.CloudinaryDeliveryType); destroyErr != nil {
				return fmt.Errorf("failed deleting cloud asset %s: %w", p.ID, destroyErr)
			}
		}
	}

	if s.mongo != nil {
		uidStr := userID.String()
		for _, col := range []string{
			database.CollectionPhotoAIAnalysis,
			database.CollectionAIConversations,
			database.CollectionAIMessages,
			database.CollectionAIProcessingLogs,
			database.CollectionAIUsageLogs,
		} {
			_, _ = s.mongo.DB.Collection(col).DeleteMany(ctx, bson.M{"owner_id": uidStr})
		}
	}

	if err := s.queries.SoftDeleteUser(ctx, userID); err != nil {
		return err
	}

	_ = s.queries.InsertAuditLog(ctx, db.InsertAuditLogParams{
		UserID:       pgtype.UUID{Bytes: userID, Valid: true},
		Action:       "user.account_deleted",
		ResourceType: "user",
		ResourceID:   userID.String(),
		Metadata:     []byte(`{}`),
	})
	return nil
}

func isNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

func mapServiceErr(err error) error {
	var apiErr *middleware.APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	if isNotFound(err) {
		return middleware.NewAPIError(http.StatusNotFound, "NOT_FOUND", "Requested user record not found.")
	}
	return err
}
