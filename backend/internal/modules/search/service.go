package search

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/integrations/gemini"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

// SearchRequest represents hybrid semantic + full-text + attribute filtering criteria.
type SearchRequest struct {
	Query    string     `json:"query"`
	Category string     `json:"category"`
	AlbumID  *uuid.UUID `json:"album_id"`
	Location string     `json:"location"`
	DateFrom *time.Time `json:"date_from"`
	DateTo   *time.Time `json:"date_to"`
	MinSim   *float64   `json:"min_similarity"`
	Limit    int        `json:"limit"`
	Offset   int        `json:"offset"`
}

// SearchHit pairs a PhotoDTO with hybrid relevance telemetry.
type SearchHit struct {
	Photo            photos.PhotoDTO `json:"photo"`
	Score            float64         `json:"score"`
	VectorSimilarity float64         `json:"vector_similarity,omitempty"`
	MatchedVia       []string        `json:"matched_via"`
}

// SearchResponse returns ranked photo matches and applied search modes.
type SearchResponse struct {
	Query      string      `json:"query"`
	Mode       string      `json:"mode"` // "hybrid" | "fulltext" | "filter"
	TotalCount int         `json:"total_count"`
	Results    []SearchHit `json:"results"`
}

// Service implements hybrid pgvector + PostgreSQL full-text search strictly scoped to owner_id.
type Service struct {
	queries    *db.Queries
	gemini     *gemini.Client
	cloudinary *cloudinary.Client
	photosSvc  *photos.Service
	cfg        *config.Config
}

// NewService constructs a search Service.
func NewService(
	pool *pgxpool.Pool,
	gem *gemini.Client,
	cld *cloudinary.Client,
	photosSvc *photos.Service,
	cfg *config.Config,
) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{
		queries:    q,
		gemini:     gem,
		cloudinary: cld,
		photosSvc:  photosSvc,
		cfg:        cfg,
	}
}

// Search executes hybrid semantic + full-text + structured filter search for the authenticated user.
func (s *Service) Search(ctx context.Context, ownerID uuid.UUID, req SearchRequest) (*SearchResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = s.cfg.Search.DefaultLimit
	}
	if limit > s.cfg.Search.MaxLimit {
		limit = s.cfg.Search.MaxLimit
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	minSim := s.cfg.Search.SimilarityThreshold
	if req.MinSim != nil && *req.MinSim >= 0 && *req.MinSim <= 1 {
		minSim = *req.MinSim
	}

	qText := strings.TrimSpace(req.Query)
	hints := InferQueryHints(qText, time.Now().UTC())

	categoryFilter := pgtype.Text{}
	if strings.TrimSpace(req.Category) != "" {
		categoryFilter = pgtype.Text{String: strings.TrimSpace(req.Category), Valid: true}
	}
	albumFilter := pgtype.UUID{}
	if req.AlbumID != nil {
		albumFilter = pgtype.UUID{Bytes: *req.AlbumID, Valid: true}
	}
	locationFilter := pgtype.Text{}
	if strings.TrimSpace(req.Location) != "" {
		locationFilter = pgtype.Text{String: strings.TrimSpace(req.Location), Valid: true}
	}
	dateFromFilter := pgtype.Timestamptz{}
	if req.DateFrom != nil {
		dateFromFilter = pgtype.Timestamptz{Time: *req.DateFrom, Valid: true}
	} else if hints.DateFrom != nil {
		dateFromFilter = pgtype.Timestamptz{Time: *hints.DateFrom, Valid: true}
	}
	dateToFilter := pgtype.Timestamptz{}
	if req.DateTo != nil {
		dateToFilter = pgtype.Timestamptz{Time: *req.DateTo, Valid: true}
	} else if hints.DateTo != nil {
		dateToFilter = pgtype.Timestamptz{Time: *hints.DateTo, Valid: true}
	}

	// If query is empty, fall back to structured gallery filtering.
	if qText == "" {
		list, _, _, err := s.photosSvc.ListPhotos(ctx, ownerID, photos.ListPhotosFilter{
			Category: req.Category,
			DateFrom: req.DateFrom,
			DateTo:   req.DateTo,
			Limit:    limit,
		})
		if err != nil {
			return nil, err
		}
		hits := make([]SearchHit, 0, len(list))
		for _, p := range list {
			hits = append(hits, SearchHit{
				Photo:      p,
				Score:      1.0,
				MatchedVia: []string{"filter"},
			})
		}
		return &SearchResponse{
			Query:      "",
			Mode:       "filter",
			TotalCount: len(hits),
			Results:    hits,
		}, nil
	}

	candidateCap := int32(limit + offset + 30)
	if candidateCap > 200 {
		candidateCap = 200
	}

	var vectorIDs []uuid.UUID
	vectorSims := make(map[uuid.UUID]float64)
	photoMap := make(map[uuid.UUID]photos.PhotoDTO)
	mode := "fulltext"

	if s.gemini != nil && s.gemini.IsConfigured() {
		if vec, _, err := s.gemini.EmbedText(ctx, qText, "RETRIEVAL_QUERY"); err == nil && len(vec) > 0 {
			mode = "hybrid"
			vRows, vErr := s.queries.SearchPhotosVector(ctx, db.SearchPhotosVectorParams{
				QueryEmbedding: pgvector.NewVector(vec),
				OwnerID:        ownerID,
				MinSimilarity:  minSim,
				Category:       categoryFilter,
				AlbumID:        albumFilter,
				LocationQ:      locationFilter,
				DateFrom:       dateFromFilter,
				DateTo:         dateToFilter,
				ResultLimit:    candidateCap,
			})
			if vErr == nil {
				for _, r := range vRows {
					vectorIDs = append(vectorIDs, r.ID)
					vectorSims[r.ID] = r.Similarity
					photoMap[r.ID] = s.vectorRowToDTO(r)
				}
			}
		}
	}

	var ftsIDs []uuid.UUID
	ftsRows, ftsErr := s.queries.SearchPhotosFullText(ctx, db.SearchPhotosFullTextParams{
		QueryText:   qText,
		OwnerID:     ownerID,
		Category:    categoryFilter,
		AlbumID:     albumFilter,
		LocationQ:   locationFilter,
		DateFrom:    dateFromFilter,
		DateTo:      dateToFilter,
		ResultLimit: candidateCap,
	})
	if ftsErr == nil {
		for _, r := range ftsRows {
			ftsIDs = append(ftsIDs, r.ID)
			if _, ok := photoMap[r.ID]; !ok {
				photoMap[r.ID] = s.ftsRowToDTO(r)
			}
		}
	}

	fused := FuseRRF(vectorIDs, vectorSims, ftsIDs, 60.0, 1.2, 1.0)
	total := len(fused)
	if offset >= total {
		return &SearchResponse{
			Query:      qText,
			Mode:       mode,
			TotalCount: total,
			Results:    []SearchHit{},
		}, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}
	page := fused[offset:end]

	hits := make([]SearchHit, 0, len(page))
	for _, item := range page {
		dto, ok := photoMap[item.PhotoID]
		if !ok {
			continue
		}
		via := make([]string, 0, 2)
		if item.VectorRank > 0 {
			via = append(via, "semantic_vector")
		}
		if item.FTSRank > 0 {
			via = append(via, "fulltext")
		}
		hits = append(hits, SearchHit{
			Photo:            dto,
			Score:            item.Score,
			VectorSimilarity: item.VectorSimilarity,
			MatchedVia:       via,
		})
	}

	return &SearchResponse{
		Query:      qText,
		Mode:       mode,
		TotalCount: total,
		Results:    hits,
	}, nil
}

func (s *Service) vectorRowToDTO(r db.SearchPhotosVectorRow) photos.PhotoDTO {
	dto := photos.PhotoDTO{
		ID:                   r.ID,
		OwnerID:              r.OwnerID,
		CloudinaryAssetID:    r.CloudinaryAssetID,
		CloudinaryPublicID:   r.CloudinaryPublicID,
		OriginalFilename:     r.OriginalFilename,
		MimeType:             r.MimeType,
		Format:               r.Format,
		FileSizeBytes:        r.FileSizeBytes,
		Width:                r.Width,
		Height:               r.Height,
		Title:                r.Title,
		ShortCaption:         r.ShortCaption,
		DetailedDescription:  r.DetailedDescription,
		PrimaryCategory:      r.PrimaryCategory,
		SceneDescription:     r.SceneDescription,
		QualityAssessment:    r.QualityAssessment,
		ExtractedText:        r.ExtractedText,
		CameraMake:           r.CameraMake,
		CameraModel:          r.CameraModel,
		LocationName:         r.LocationName,
		Sha256Checksum:       r.Sha256Checksum,
		HasPeople:            r.HasPeople,
		IsScreenshot:         r.IsScreenshot,
		IsDocument:           r.IsDocument,
		ProcessingStatus:     r.ProcessingStatus,
		AnalysisVersion:      r.AnalysisVersion,
		EditedTransformation: r.EditedTransformation,
		IsFavorite:           r.IsFavorite,
		UploadedAt:           r.UploadedAt.Time,
		URLs:                 s.cloudinary.BuildDeliveryURLs(r.CloudinaryPublicID, r.CloudinaryDeliveryType, r.CloudinaryVersion, r.EditedTransformation),
	}
	if r.CapturedAt.Valid {
		t := r.CapturedAt.Time
		dto.CapturedAt = &t
	}
	return dto
}

func (s *Service) ftsRowToDTO(r db.SearchPhotosFullTextRow) photos.PhotoDTO {
	dto := photos.PhotoDTO{
		ID:                   r.ID,
		OwnerID:              r.OwnerID,
		CloudinaryAssetID:    r.CloudinaryAssetID,
		CloudinaryPublicID:   r.CloudinaryPublicID,
		OriginalFilename:     r.OriginalFilename,
		MimeType:             r.MimeType,
		Format:               r.Format,
		FileSizeBytes:        r.FileSizeBytes,
		Width:                r.Width,
		Height:               r.Height,
		Title:                r.Title,
		ShortCaption:         r.ShortCaption,
		DetailedDescription:  r.DetailedDescription,
		PrimaryCategory:      r.PrimaryCategory,
		SceneDescription:     r.SceneDescription,
		QualityAssessment:    r.QualityAssessment,
		ExtractedText:        r.ExtractedText,
		CameraMake:           r.CameraMake,
		CameraModel:          r.CameraModel,
		LocationName:         r.LocationName,
		Sha256Checksum:       r.Sha256Checksum,
		HasPeople:            r.HasPeople,
		IsScreenshot:         r.IsScreenshot,
		IsDocument:           r.IsDocument,
		ProcessingStatus:     r.ProcessingStatus,
		AnalysisVersion:      r.AnalysisVersion,
		EditedTransformation: r.EditedTransformation,
		IsFavorite:           r.IsFavorite,
		UploadedAt:           r.UploadedAt.Time,
		URLs:                 s.cloudinary.BuildDeliveryURLs(r.CloudinaryPublicID, r.CloudinaryDeliveryType, r.CloudinaryVersion, r.EditedTransformation),
	}
	if r.CapturedAt.Valid {
		t := r.CapturedAt.Time
		dto.CapturedAt = &t
	}
	return dto
}

// Handler exposes POST /search and GET /search endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a search Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) PostSearch(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req SearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid search request."))
		return
	}
	resp, err := h.service.Search(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, resp, nil)
}

func (h *Handler) GetSearch(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	req := SearchRequest{
		Query:    c.Query("q"),
		Category: c.Query("category"),
		Location: c.Query("location"),
		Limit:    limit,
		Offset:   offset,
	}
	if rawAlbum := c.Query("album_id"); rawAlbum != "" {
		if id, err := uuid.Parse(rawAlbum); err == nil {
			req.AlbumID = &id
		}
	}
	if rawFrom := c.Query("date_from"); rawFrom != "" {
		if t, err := time.Parse(time.RFC3339, rawFrom); err == nil {
			req.DateFrom = &t
		}
	}
	if rawTo := c.Query("date_to"); rawTo != "" {
		if t, err := time.Parse(time.RFC3339, rawTo); err == nil {
			req.DateTo = &t
		}
	}
	resp, err := h.service.Search(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, resp, nil)
}
