package albums

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AlbumDTO enriches an album row with cover image delivery URL.
type AlbumDTO struct {
	ID           uuid.UUID  `json:"id"`
	OwnerID      uuid.UUID  `json:"owner_id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	CoverPhotoID *uuid.UUID `json:"cover_photo_id,omitempty"`
	CoverURL     string     `json:"cover_url,omitempty"`
	IsSmart      bool       `json:"is_smart"`
	SmartStatus  string     `json:"smart_status"`
	Rule         any        `json:"rule,omitempty"`
	PhotoCount   int32      `json:"photo_count"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// AlbumPhotoDTO represents a photo inside an album with signed delivery URLs.
type AlbumPhotoDTO struct {
	db.ListAlbumPhotosCursorRow
	URLs cloudinary.DeliveryURLs `json:"urls"`
}

// SmartAlbumSuggestion proposes a rule-based album generated from library metadata.
type SmartAlbumSuggestion struct {
	Key         string         `json:"key"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Reason      string         `json:"reason"`
	PhotoCount  int            `json:"photo_count"`
	PhotoIDs    []uuid.UUID    `json:"photo_ids"`
	CoverURL    string         `json:"cover_url,omitempty"`
	Rule        map[string]any `json:"rule"`
}

// CreateAlbumRequest holds input for manual or smart album creation.
type CreateAlbumRequest struct {
	Title        string         `json:"title" binding:"required,min=1,max=120"`
	Description  string         `json:"description" binding:"max=500"`
	CoverPhotoID *uuid.UUID     `json:"cover_photo_id"`
	PhotoIDs     []uuid.UUID    `json:"photo_ids"`
	IsSmart      bool           `json:"is_smart"`
	Rule         map[string]any `json:"rule"`
}

// UpdateAlbumRequest modifies album title, description, cover, or smart approval status.
type UpdateAlbumRequest struct {
	Title        *string    `json:"title"`
	Description  *string    `json:"description"`
	CoverPhotoID *uuid.UUID `json:"cover_photo_id"`
	SmartStatus  *string    `json:"smart_status"`
}

// ModifyAlbumPhotosRequest adds or removes photo IDs from an album.
type ModifyAlbumPhotosRequest struct {
	PhotoIDs []uuid.UUID `json:"photo_ids" binding:"required,min=1"`
}

// Service manages manual and smart albums.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	cloudinary *cloudinary.Client
}

// NewService constructs an albums Service.
func NewService(pool *pgxpool.Pool, cld *cloudinary.Client) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{pool: pool, queries: q, cloudinary: cld}
}

// ListAlbums lists user albums with optional search and smart filters.
func (s *Service) ListAlbums(ctx context.Context, ownerID uuid.UUID, searchQ string, isSmart *bool) ([]AlbumDTO, error) {
	params := db.ListAlbumsByOwnerParams{OwnerID: ownerID}
	if strings.TrimSpace(searchQ) != "" {
		params.SearchQ = pgtype.Text{String: strings.TrimSpace(searchQ), Valid: true}
	}
	if isSmart != nil {
		params.IsSmart = pgtype.Bool{Bool: *isSmart, Valid: true}
	}

	rows, err := s.queries.ListAlbumsByOwner(ctx, params)
	if err != nil {
		return nil, err
	}

	out := make([]AlbumDTO, 0, len(rows))
	for _, r := range rows {
		dto := AlbumDTO{
			ID:          r.ID,
			OwnerID:     r.OwnerID,
			Title:       r.Title,
			Description: r.Description,
			IsSmart:     r.IsSmart,
			SmartStatus: r.SmartStatus,
			PhotoCount:  r.PhotoCount,
			CreatedAt:   r.CreatedAt.Time,
			UpdatedAt:   r.UpdatedAt.Time,
		}
		if len(r.RuleJson) > 0 {
			var parsed any
			_ = json.Unmarshal(r.RuleJson, &parsed)
			dto.Rule = parsed
		}

		var coverID uuid.UUID
		if r.EffectiveCoverPhotoID.Valid {
			coverID = uuid.UUID(r.EffectiveCoverPhotoID.Bytes)
		} else if r.CoverPhotoID.Valid {
			coverID = uuid.UUID(r.CoverPhotoID.Bytes)
		}
		if coverID != uuid.Nil {
			dto.CoverPhotoID = &coverID
			if p, pErr := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: coverID, OwnerID: ownerID}); pErr == nil {
				dto.CoverURL = s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation).Thumbnail
			}
		}
		out = append(out, dto)
	}
	return out, nil
}

// CreateAlbum creates an album and attaches initial photos transactionally.
func (s *Service) CreateAlbum(ctx context.Context, ownerID uuid.UUID, req CreateAlbumRequest) (*AlbumDTO, error) {
	ruleBytes := []byte(`{}`)
	if req.Rule != nil {
		if encoded, err := json.Marshal(req.Rule); err == nil {
			ruleBytes = encoded
		}
	}

	var cover pgtype.UUID
	if req.CoverPhotoID != nil {
		cover = pgtype.UUID{Bytes: *req.CoverPhotoID, Valid: true}
	} else if len(req.PhotoIDs) > 0 {
		cover = pgtype.UUID{Bytes: req.PhotoIDs[0], Valid: true}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	created, err := qtx.CreateAlbum(ctx, db.CreateAlbumParams{
		OwnerID:      ownerID,
		Title:        strings.TrimSpace(req.Title),
		Description:  strings.TrimSpace(req.Description),
		CoverPhotoID: cover,
		IsSmart:      req.IsSmart,
		SmartStatus:  "accepted",
		RuleJson:     ruleBytes,
	})
	if err != nil {
		return nil, err
	}

	for _, pid := range req.PhotoIDs {
		if err := qtx.AddPhotoToAlbum(ctx, db.AddPhotoToAlbumParams{
			ID:      created.ID,
			OwnerID: ownerID,
			ID_2:    pid,
		}); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetAlbum(ctx, ownerID, created.ID)
}

// GetAlbum returns album details by ID.
func (s *Service) GetAlbum(ctx context.Context, ownerID, albumID uuid.UUID) (*AlbumDTO, error) {
	row, err := s.queries.GetAlbumByID(ctx, db.GetAlbumByIDParams{ID: albumID, OwnerID: ownerID})
	if err != nil {
		return nil, err
	}

	dto := &AlbumDTO{
		ID:          row.ID,
		OwnerID:     row.OwnerID,
		Title:       row.Title,
		Description: row.Description,
		IsSmart:     row.IsSmart,
		SmartStatus: row.SmartStatus,
		PhotoCount:  row.PhotoCount,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
	if row.CoverPhotoID.Valid {
		id := uuid.UUID(row.CoverPhotoID.Bytes)
		dto.CoverPhotoID = &id
		if p, pErr := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: id, OwnerID: ownerID}); pErr == nil {
			dto.CoverURL = s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation).Thumbnail
		}
	}
	if len(row.RuleJson) > 0 {
		var parsed any
		_ = json.Unmarshal(row.RuleJson, &parsed)
		dto.Rule = parsed
	}
	return dto, nil
}

// UpdateAlbum modifies album metadata or smart approval state.
func (s *Service) UpdateAlbum(ctx context.Context, ownerID, albumID uuid.UUID, req UpdateAlbumRequest) (*AlbumDTO, error) {
	params := db.UpdateAlbumParams{
		ID:      albumID,
		OwnerID: ownerID,
	}
	if req.Title != nil {
		params.Title = pgtype.Text{String: strings.TrimSpace(*req.Title), Valid: true}
	}
	if req.Description != nil {
		params.Description = pgtype.Text{String: strings.TrimSpace(*req.Description), Valid: true}
	}
	if req.CoverPhotoID != nil {
		params.CoverPhotoID = pgtype.UUID{Bytes: *req.CoverPhotoID, Valid: true}
	}
	if req.SmartStatus != nil {
		if *req.SmartStatus != "suggested" && *req.SmartStatus != "accepted" && *req.SmartStatus != "rejected" {
			return nil, middleware.BadRequest("smart_status must be suggested, accepted, or rejected")
		}
		params.SmartStatus = pgtype.Text{String: *req.SmartStatus, Valid: true}
	}

	if _, err := s.queries.UpdateAlbum(ctx, params); err != nil {
		return nil, err
	}
	return s.GetAlbum(ctx, ownerID, albumID)
}

// DeleteAlbum removes an album (does not delete photos).
func (s *Service) DeleteAlbum(ctx context.Context, ownerID, albumID uuid.UUID) error {
	return s.queries.DeleteAlbum(ctx, db.DeleteAlbumParams{ID: albumID, OwnerID: ownerID})
}

// AddPhotos attaches photos to an album inside a transaction.
func (s *Service) AddPhotos(ctx context.Context, ownerID, albumID uuid.UUID, photoIDs []uuid.UUID) error {
	if _, err := s.queries.GetAlbumByID(ctx, db.GetAlbumByIDParams{ID: albumID, OwnerID: ownerID}); err != nil {
		return err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	for _, pid := range photoIDs {
		if err := qtx.AddPhotoToAlbum(ctx, db.AddPhotoToAlbumParams{
			ID:      albumID,
			OwnerID: ownerID,
			ID_2:    pid,
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RemovePhotos detaches photos from an album.
func (s *Service) RemovePhotos(ctx context.Context, ownerID, albumID uuid.UUID, photoIDs []uuid.UUID) error {
	for _, pid := range photoIDs {
		if err := s.queries.RemovePhotoFromAlbum(ctx, db.RemovePhotoFromAlbumParams{
			ID:      albumID,
			OwnerID: ownerID,
			PhotoID: pid,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ListAlbumPhotos returns cursor-paginated photos within an album.
func (s *Service) ListAlbumPhotos(ctx context.Context, ownerID, albumID uuid.UUID, cursor string, limit int) ([]AlbumPhotoDTO, string, bool, error) {
	if _, err := s.queries.GetAlbumByID(ctx, db.GetAlbumByIDParams{ID: albumID, OwnerID: ownerID}); err != nil {
		return nil, "", false, err
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}

	params := db.ListAlbumPhotosCursorParams{
		AlbumID:   albumID,
		OwnerID:   ownerID,
		PageLimit: int32(limit + 1),
	}
	if ct, cid, ok := parseCursor(cursor); ok {
		params.CursorTime = pgtype.Timestamptz{Time: ct, Valid: true}
		params.CursorID = pgtype.UUID{Bytes: cid, Valid: true}
	}

	rows, err := s.queries.ListAlbumPhotosCursor(ctx, params)
	if err != nil {
		return nil, "", false, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]AlbumPhotoDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, AlbumPhotoDTO{
			ListAlbumPhotosCursorRow: row,
			URLs:                     s.cloudinary.BuildDeliveryURLs(row.CloudinaryPublicID, row.CloudinaryDeliveryType, row.CloudinaryVersion, row.EditedTransformation),
		})
	}

	var nextCursor string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor = formatCursor(last.UploadedAt.Time, last.ID)
	}
	return items, nextCursor, hasMore, nil
}

// SuggestSmartAlbums computes dynamic album suggestions grouped by AI category, location, and month.
func (s *Service) SuggestSmartAlbums(ctx context.Context, ownerID uuid.UUID) ([]SmartAlbumSuggestion, error) {
	photos, err := s.queries.ListPhotosWithHashesByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	existingAlbums, err := s.queries.ListAlbumsByOwner(ctx, db.ListAlbumsByOwnerParams{OwnerID: ownerID})
	if err != nil {
		return nil, err
	}
	existingTitles := make(map[string]struct{}, len(existingAlbums))
	for _, a := range existingAlbums {
		existingTitles[strings.ToLower(a.Title)] = struct{}{}
	}

	catBuckets := make(map[string][]db.Photo)
	locBuckets := make(map[string][]db.Photo)
	monthBuckets := make(map[string][]db.Photo)

	for _, p := range photos {
		if p.PrimaryCategory != "" && p.PrimaryCategory != "Other" {
			catBuckets[p.PrimaryCategory] = append(catBuckets[p.PrimaryCategory], p)
		}
		if p.LocationName != "" {
			locBuckets[p.LocationName] = append(locBuckets[p.LocationName], p)
		}
		refTime := p.UploadedAt.Time
		if p.CapturedAt.Valid {
			refTime = p.CapturedAt.Time
		}
		if !refTime.IsZero() {
			mKey := refTime.Format("January 2006")
			monthBuckets[mKey] = append(monthBuckets[mKey], p)
		}
	}

	suggestions := make([]SmartAlbumSuggestion, 0)

	addSuggestion := func(key, title, desc, reason string, items []db.Photo, rule map[string]any) {
		if len(items) < 2 {
			return
		}
		if _, exists := existingTitles[strings.ToLower(title)]; exists {
			return
		}
		ids := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		cover := s.cloudinary.BuildDeliveryURLs(items[0].CloudinaryPublicID, items[0].CloudinaryDeliveryType, items[0].CloudinaryVersion, items[0].EditedTransformation).Thumbnail
		suggestions = append(suggestions, SmartAlbumSuggestion{
			Key:         key,
			Title:       title,
			Description: desc,
			Reason:      reason,
			PhotoCount:  len(items),
			PhotoIDs:    ids,
			CoverURL:    cover,
			Rule:        rule,
		})
	}

	for cat, items := range catBuckets {
		addSuggestion(
			"category:"+strings.ToLower(cat),
			cat+" Highlights",
			fmt.Sprintf("Smart collection of your %s photographs", strings.ToLower(cat)),
			fmt.Sprintf("Grouped %d photos classified under %s", len(items), cat),
			items,
			map[string]any{"type": "category", "category": cat},
		)
	}
	for loc, items := range locBuckets {
		addSuggestion(
			"location:"+strings.ToLower(loc),
			loc,
			fmt.Sprintf("Photographs captured around %s", loc),
			fmt.Sprintf("Grouped %d photos by location", len(items)),
			items,
			map[string]any{"type": "location", "location": loc},
		)
	}
	for month, items := range monthBuckets {
		addSuggestion(
			"month:"+strings.ToLower(month),
			month+" Memories",
			fmt.Sprintf("Highlights from %s", month),
			fmt.Sprintf("Grouped %d photos by capture date", len(items)),
			items,
			map[string]any{"type": "month", "month": month},
		)
	}

	if len(suggestions) > 12 {
		suggestions = suggestions[:12]
	}
	return suggestions, nil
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

// Handler exposes HTTP endpoints for albums and smart albums.
type Handler struct {
	service *Service
}

// NewHandler creates an albums Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var isSmart *bool
	if raw := c.Query("is_smart"); raw != "" {
		v := raw == "true"
		isSmart = &v
	}
	items, err := h.service.ListAlbums(c.Request.Context(), user.ID, c.Query("q"), isSmart)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) Suggestions(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.SuggestSmartAlbums(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) Create(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req CreateAlbumRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album creation payload."))
		return
	}
	created, err := h.service.CreateAlbum(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, created, nil)
}

func (h *Handler) Get(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	albumID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album ID."))
		return
	}
	album, err := h.service.GetAlbum(c.Request.Context(), user.ID, albumID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Album not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	cursor := c.Query("cursor")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	photos, nextCursor, hasMore, err := h.service.ListAlbumPhotos(c.Request.Context(), user.ID, albumID, cursor, limit)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{
		"album":  album,
		"photos": photos,
	}, &middleware.Meta{
		NextCursor: nextCursor,
		HasMore:    hasMore,
		Limit:      limit,
	})
}

func (h *Handler) Update(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	albumID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album ID."))
		return
	}
	var req UpdateAlbumRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album update payload."))
		return
	}
	updated, err := h.service.UpdateAlbum(c.Request.Context(), user.ID, albumID, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Album not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) Delete(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	albumID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album ID."))
		return
	}
	if err := h.service.DeleteAlbum(c.Request.Context(), user.ID, albumID); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"deleted": true}, nil)
}

func (h *Handler) AddPhotos(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	albumID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album ID."))
		return
	}
	var req ModifyAlbumPhotosRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo IDs payload."))
		return
	}
	if err := h.service.AddPhotos(c.Request.Context(), user.ID, albumID, req.PhotoIDs); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Album not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"added": len(req.PhotoIDs)}, nil)
}

func (h *Handler) RemovePhotos(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	albumID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid album ID."))
		return
	}
	var req ModifyAlbumPhotosRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo IDs payload."))
		return
	}
	if err := h.service.RemovePhotos(c.Request.Context(), user.ID, albumID, req.PhotoIDs); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"removed": len(req.PhotoIDs)}, nil)
}
