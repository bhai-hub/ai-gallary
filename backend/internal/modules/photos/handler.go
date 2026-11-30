package photos

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Handler exposes HTTP endpoints for uploads, webhooks, gallery queries, metadata, editing, duplicates, and trash.
type Handler struct {
	service *Service
}

// NewHandler creates a photos Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RequestUploadSignature(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req UploadSignatureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid upload signature request."))
		return
	}
	resp, err := h.service.RequestUploadSignature(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, resp, nil)
}

func (h *Handler) CompleteClientUpload(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req CompleteUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid upload completion payload."))
		return
	}
	dto, err := h.service.CompleteClientUpload(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, dto, nil)
}

func (h *Handler) CloudinaryWebhook(c *gin.Context) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 2*1024*1024))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Unable to read webhook body."))
		return
	}
	ts := c.GetHeader("X-Cld-Timestamp")
	sig := c.GetHeader("X-Cld-Signature")
	if err := h.service.HandleCloudinaryWebhook(c.Request.Context(), rawBody, ts, sig); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"received": true}, nil)
}

func (h *Handler) List(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	filter := ListPhotosFilter{
		Category: c.Query("category"),
		Cursor:   c.Query("cursor"),
		Limit:    limit,
	}
	if c.Query("favorites_only") == "true" {
		v := true
		filter.FavoritesOnly = &v
	}
	if raw := c.Query("is_screenshot"); raw != "" {
		v := raw == "true"
		filter.IsScreenshot = &v
	}
	if raw := c.Query("is_document"); raw != "" {
		v := raw == "true"
		filter.IsDocument = &v
	}
	if raw := c.Query("has_people"); raw != "" {
		v := raw == "true"
		filter.HasPeople = &v
	}
	if raw := c.Query("date_from"); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			filter.DateFrom = &t
		}
	}
	if raw := c.Query("date_to"); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			filter.DateTo = &t
		}
	}

	items, nextCursor, hasMore, err := h.service.ListPhotos(c.Request.Context(), user.ID, filter)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, &middleware.Meta{
		NextCursor: nextCursor,
		HasMore:    hasMore,
		Limit:      limit,
	})
}

func (h *Handler) Get(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	detail, err := h.service.GetPhotoDetail(c.Request.Context(), user.ID, photoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, detail, nil)
}

func (h *Handler) UpdateMetadata(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	var req UpdateMetadataRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid metadata payload."))
		return
	}
	updated, err := h.service.UpdateMetadata(c.Request.Context(), user.ID, photoID, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) PreviewEdit(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	var opts cloudinary.EditOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid edit parameters."))
		return
	}
	url, transform, err := h.service.PreviewEdit(c.Request.Context(), user.ID, photoID, opts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{
		"preview_url":    url,
		"transformation": transform,
	}, nil)
}

func (h *Handler) SaveEdit(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	var opts cloudinary.EditOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid edit parameters."))
		return
	}
	updated, err := h.service.SaveEdit(c.Request.Context(), user.ID, photoID, opts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) SetFavorite(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	var body struct {
		Favorite bool `json:"favorite"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid favorite payload."))
		return
	}
	if err := h.service.SetFavorite(c.Request.Context(), user.ID, photoID, body.Favorite); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"favorite": body.Favorite}, nil)
}

func (h *Handler) Delete(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	if c.Query("permanent") == "true" {
		if err := h.service.PermanentDelete(c.Request.Context(), user.ID, photoID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				middleware.RespondError(c, middleware.NotFound("Photo not found."))
				return
			}
			middleware.RespondError(c, err)
			return
		}
		middleware.RespondSuccess(c, http.StatusOK, gin.H{"deleted": true, "permanent": true}, nil)
		return
	}

	if err := h.service.MoveToTrash(c.Request.Context(), user.ID, photoID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found or already in Trash."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"trashed": true}, nil)
}

func (h *Handler) Restore(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	restored, err := h.service.RestoreFromTrash(c.Request.Context(), user.ID, photoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Trashed photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, restored, nil)
}

func (h *Handler) Bulk(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req BulkPhotoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid bulk photo request."))
		return
	}
	affected, err := h.service.BulkAction(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"affected": affected}, nil)
}

func (h *Handler) ReprocessAI(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	photoID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid photo ID."))
		return
	}
	if err := h.service.ReprocessAI(c.Request.Context(), user.ID, photoID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Photo not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusAccepted, gin.H{"queued": true}, nil)
}

func (h *Handler) Duplicates(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	groups, savings, err := h.service.FindDuplicates(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{
		"groups":                  groups,
		"estimated_savings_bytes": savings,
	}, nil)
}

func (h *Handler) Categories(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.ListCategories(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) Places(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.ListPlaces(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) ListTrash(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	items, nextCursor, hasMore, err := h.service.ListTrash(c.Request.Context(), user.ID, c.Query("cursor"), limit)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, &middleware.Meta{
		NextCursor: nextCursor,
		HasMore:    hasMore,
		Limit:      limit,
	})
}

func (h *Handler) EmptyTrash(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	purged, err := h.service.EmptyTrash(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"purged": purged}, nil)
}
