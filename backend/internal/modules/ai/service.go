package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/integrations/gemini"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gallerygo/backend/internal/modules/albums"
	"github.com/gallerygo/backend/internal/modules/photos"
	"github.com/gallerygo/backend/internal/modules/search"
	"github.com/gallerygo/backend/internal/modules/sharing"
	"github.com/gallerygo/backend/internal/modules/storage"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const CurrentAnalysisVersion = 1

// ChatRequest starts or continues an AI assistant conversation.
type ChatRequest struct {
	ConversationID string `json:"conversation_id"`
	Message        string `json:"message" binding:"required,min=1,max=4000"`
}

// ConfirmActionRequest approves or cancels a pending destructive or public-sharing assistant action.
type ConfirmActionRequest struct {
	ConfirmationID uuid.UUID `json:"confirmation_id" binding:"required"`
	Approve        bool      `json:"approve"`
}

// Service orchestrates Gemini image analysis, vector indexing, MongoDB audit logs, and tool-using assistant chat.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	mongo      *database.MongoStore
	cloudinary *cloudinary.Client
	gemini     *gemini.Client
	photosSvc  *photos.Service
	albumsSvc  *albums.Service
	searchSvc  *search.Service
	sharingSvc *sharing.Service
	storageSvc *storage.Service
	cfg        *config.Config
}

// NewService constructs the AI service.
func NewService(
	pool *pgxpool.Pool,
	mongo *database.MongoStore,
	cld *cloudinary.Client,
	gem *gemini.Client,
	photosSvc *photos.Service,
	albumsSvc *albums.Service,
	searchSvc *search.Service,
	sharingSvc *sharing.Service,
	storageSvc *storage.Service,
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
		gemini:     gem,
		photosSvc:  photosSvc,
		albumsSvc:  albumsSvc,
		searchSvc:  searchSvc,
		sharingSvc: sharingSvc,
		storageSvc: storageSvc,
		cfg:        cfg,
	}
}

// Status returns runtime availability of AI features without exposing secrets.
func (s *Service) Status() map[string]any {
	return map[string]any{
		"gemini_configured":           s.gemini != nil && s.gemini.IsConfigured(),
		"ai_image_analysis_enabled":   s.cfg.Features.AIImageAnalysisEnabled,
		"ai_assistant_enabled":        s.cfg.Features.AIAssistantEnabled,
		"duplicate_detection_enabled": s.cfg.Features.DuplicateDetectionEnabled,
		"vision_model":                s.cfg.Gemini.VisionModel,
		"assistant_model":             s.cfg.Gemini.AssistantModel,
		"embedding_model":             s.cfg.Gemini.EmbeddingModel,
		"embedding_dimensions":        s.cfg.Gemini.EmbeddingDimensions,
	}
}

// ProcessPhotoAnalysis executes idempotent Gemini analysis, perceptual hashing, embedding generation, and dual-DB persistence.
func (s *Service) ProcessPhotoAnalysis(ctx context.Context, ownerID, photoID, jobID uuid.UUID, force bool) error {
	start := time.Now()
	photo, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: photoID, OwnerID: ownerID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Photo deleted before worker ran
		}
		return err
	}

	settings, err := s.queries.EnsureUserSettings(ctx, ownerID)
	if err != nil {
		return err
	}
	if !settings.AiAnalysisEnabled || !s.cfg.Features.AIImageAnalysisEnabled {
		_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
			ID:               photoID,
			OwnerID:          ownerID,
			ProcessingStatus: "skipped",
		})
		return nil
	}

	if !s.gemini.IsConfigured() {
		_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
			ID:               photoID,
			OwnerID:          ownerID,
			ProcessingStatus: "failed",
		})
		return gemini.ErrNotConfigured
	}

	// Avoid repeated analysis of an unchanged image unless forced.
	if !force && photo.ProcessingStatus == "completed" && photo.AnalysisVersion >= CurrentAnalysisVersion &&
		photo.Sha256Checksum != "" && photo.Sha256Checksum == photo.AnalyzedChecksum {
		return nil
	}

	_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
		ID:               photoID,
		OwnerID:          ownerID,
		ProcessingStatus: "processing",
	})

	// Download bounded derivative from authenticated Cloudinary URL to compute dHash/SHA-256 and analyze via Gemini.
	imgBytes, mimeType, err := s.cloudinary.DownloadAnalysisDerivative(
		ctx,
		photo.CloudinaryPublicID,
		photo.CloudinaryDeliveryType,
		photo.CloudinaryVersion,
	)
	if err != nil {
		s.recordProcessingLog(ctx, photoID, ownerID, jobID, "analyze_photo", "failed", "", start, err)
		_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
			ID:               photoID,
			OwnerID:          ownerID,
			ProcessingStatus: "failed",
		})
		return err
	}

	checksum := photo.Sha256Checksum
	if checksum == "" {
		checksum = photos.ComputeSHA256Hex(imgBytes)
	}
	var phash pgtype.Int8
	if dhash, hErr := photos.ComputePerceptualDHash(imgBytes); hErr == nil {
		phash = pgtype.Int8{Int64: dhash, Valid: true}
	}
	_ = s.queries.UpdatePhotoHashes(ctx, db.UpdatePhotoHashesParams{
		ID:      photoID,
		OwnerID: ownerID,
		Column3: checksum,
		Phash:   phash,
	})

	// Check if an identical image by checksum was already analyzed for this user.
	if !force && checksum != "" {
		if existing, fErr := s.queries.FindExistingAnalyzedByChecksum(ctx, db.FindExistingAnalyzedByChecksumParams{
			OwnerID:        ownerID,
			Sha256Checksum: checksum,
			ID:             photoID,
		}); fErr == nil {
			if clonedErr := s.cloneAnalysisFromExisting(ctx, ownerID, photoID, checksum, existing); clonedErr == nil {
				s.recordProcessingLog(ctx, photoID, ownerID, jobID, "analyze_photo", "completed_reused_checksum", s.gemini.VisionModel(), start, nil)
				return nil
			}
		}
	}

	analysis, visionUsage, err := s.gemini.AnalyzePhoto(ctx, imgBytes, mimeType, photo.OriginalFilename)
	if err != nil {
		s.recordProcessingLog(ctx, photoID, ownerID, jobID, "analyze_photo", "failed", s.gemini.VisionModel(), start, err)
		_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
			ID:               photoID,
			OwnerID:          ownerID,
			ProcessingStatus: "failed",
		})
		return err
	}

	// Build canonical semantic embedding document from AI description + tags + scene + OCR text.
	embedDoc := buildEmbeddingSourceText(photo.OriginalFilename, analysis)
	vec, embedUsage, err := s.gemini.EmbedText(ctx, embedDoc, "RETRIEVAL_DOCUMENT")
	if err != nil {
		s.recordProcessingLog(ctx, photoID, ownerID, jobID, "generate_embedding", "failed", s.gemini.EmbeddingModel(), start, err)
		_ = s.queries.UpdatePhotoProcessingStatus(ctx, db.UpdatePhotoProcessingStatusParams{
			ID:               photoID,
			OwnerID:          ownerID,
			ProcessingStatus: "failed",
		})
		return err
	}

	// Write MongoDB full structured AI response idempotently BEFORE committing Postgres completed state.
	if s.mongo != nil {
		now := time.Now().UTC()
		doc := PhotoAIAnalysisDoc{
			PhotoID:         photoID.String(),
			OwnerID:         ownerID.String(),
			Model:           s.gemini.VisionModel(),
			AnalysisVersion: CurrentAnalysisVersion,
			SourceChecksum:  checksum,
			Result:          *analysis,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		_, mErr := s.mongo.DB.Collection(database.CollectionPhotoAIAnalysis).ReplaceOne(
			ctx,
			bson.M{"photo_id": photoID.String()},
			doc,
			options.Replace().SetUpsert(true),
		)
		if mErr != nil {
			s.recordProcessingLog(ctx, photoID, ownerID, jobID, "analyze_photo", "failed_mongo", s.gemini.VisionModel(), start, mErr)
			return mErr
		}
		s.recordUsageLog(ctx, ownerID, "vision_analysis", visionUsage)
		s.recordUsageLog(ctx, ownerID, "embedding", embedUsage)
	}

	colorsJSON, _ := json.Marshal(analysis.DominantColors)
	objectsJSON, _ := json.Marshal(analysis.DetectedObjects)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	if _, err := qtx.UpdatePhotoAIResults(ctx, db.UpdatePhotoAIResultsParams{
		Title:               analysis.Title,
		ShortCaption:        analysis.ShortCaption,
		DetailedDescription: analysis.DetailedDescription,
		PrimaryCategory:     analysis.PrimaryCategory,
		SceneDescription:    analysis.SceneDescription,
		QualityAssessment:   analysis.QualityAssessment,
		ExtractedText:       analysis.ExtractedText,
		DominantColors:      colorsJSON,
		DetectedObjects:     objectsJSON,
		HasPeople:           analysis.HasPeople,
		IsScreenshot:        analysis.IsScreenshot,
		IsDocument:          analysis.IsDocument,
		AnalysisVersion:     CurrentAnalysisVersion,
		AnalyzedChecksum:    checksum,
		ID:                  photoID,
		OwnerID:             ownerID,
	}); err != nil {
		return err
	}

	if err := qtx.ClearPhotoAITags(ctx, photoID); err != nil {
		return err
	}
	for _, tagName := range analysis.Tags {
		tagRow, tErr := qtx.UpsertTag(ctx, tagName)
		if tErr != nil {
			continue
		}
		_ = qtx.AttachPhotoTag(ctx, db.AttachPhotoTagParams{
			PhotoID:    photoID,
			TagID:      tagRow.ID,
			Source:     "ai",
			Confidence: 0.95,
		})
	}

	_ = qtx.AttachPhotoCategory(ctx, db.AttachPhotoCategoryParams{
		PhotoID:    photoID,
		Lower:      analysis.PrimaryCategory,
		IsPrimary:  true,
		Confidence: 0.95,
	})
	for _, secCat := range analysis.SecondaryCategories {
		_ = qtx.AttachPhotoCategory(ctx, db.AttachPhotoCategoryParams{
			PhotoID:    photoID,
			Lower:      secCat,
			IsPrimary:  false,
			Confidence: 0.80,
		})
	}

	if err := qtx.UpsertPhotoEmbedding(ctx, db.UpsertPhotoEmbeddingParams{
		PhotoID:        photoID,
		OwnerID:        ownerID,
		Embedding:      pgvector.NewVector(vec),
		ModelName:      s.gemini.EmbeddingModel(),
		SourceChecksum: checksum,
	}); err != nil {
		return err
	}

	if settings.UploadNotifications {
		metaBytes, _ := json.Marshal(map[string]any{
			"photo_id": photoID.String(),
			"category": analysis.PrimaryCategory,
		})
		_, _ = qtx.CreateNotification(ctx, db.CreateNotificationParams{
			UserID:   ownerID,
			Type:     "ai_analysis_completed",
			Title:    "Photo indexed by AI",
			Message:  fmt.Sprintf("%s was categorized as %s with %d searchable tags.", photo.OriginalFilename, analysis.PrimaryCategory, len(analysis.Tags)),
			Metadata: metaBytes,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	s.recordProcessingLog(ctx, photoID, ownerID, jobID, "analyze_photo", "completed", s.gemini.VisionModel(), start, nil)
	return nil
}

func (s *Service) cloneAnalysisFromExisting(ctx context.Context, ownerID, targetPhotoID uuid.UUID, checksum string, src db.Photo) error {
	if _, err := s.queries.UpdatePhotoAIResults(ctx, db.UpdatePhotoAIResultsParams{
		Title:               src.Title,
		ShortCaption:        src.ShortCaption,
		DetailedDescription: src.DetailedDescription,
		PrimaryCategory:     src.PrimaryCategory,
		SceneDescription:    src.SceneDescription,
		QualityAssessment:   src.QualityAssessment,
		ExtractedText:       src.ExtractedText,
		DominantColors:      src.DominantColors,
		DetectedObjects:     src.DetectedObjects,
		HasPeople:           src.HasPeople,
		IsScreenshot:        src.IsScreenshot,
		IsDocument:          src.IsDocument,
		AnalysisVersion:     CurrentAnalysisVersion,
		AnalyzedChecksum:    checksum,
		ID:                  targetPhotoID,
		OwnerID:             ownerID,
	}); err != nil {
		return err
	}

	if tags, err := s.queries.ListPhotoTags(ctx, src.ID); err == nil {
		for _, t := range tags {
			_ = s.queries.AttachPhotoTag(ctx, db.AttachPhotoTagParams{
				PhotoID:    targetPhotoID,
				TagID:      t.ID,
				Source:     t.Source,
				Confidence: t.Confidence,
			})
		}
	}

	if s.mongo != nil {
		var srcDoc PhotoAIAnalysisDoc
		if err := s.mongo.DB.Collection(database.CollectionPhotoAIAnalysis).
			FindOne(ctx, bson.M{"photo_id": src.ID.String(), "owner_id": ownerID.String()}).
			Decode(&srcDoc); err == nil {
			now := time.Now().UTC()
			srcDoc.PhotoID = targetPhotoID.String()
			srcDoc.CreatedAt = now
			srcDoc.UpdatedAt = now
			_, _ = s.mongo.DB.Collection(database.CollectionPhotoAIAnalysis).ReplaceOne(
				ctx,
				bson.M{"photo_id": targetPhotoID.String()},
				srcDoc,
				options.Replace().SetUpsert(true),
			)
		}
	}
	return nil
}

// Chat executes a conversational assistant turn with tool calls strictly isolated to ownerID.
func (s *Service) Chat(ctx context.Context, ownerID uuid.UUID, req ChatRequest) (map[string]any, error) {
	if !s.cfg.Features.AIAssistantEnabled {
		return nil, middleware.NewAPIError(http.StatusForbidden, "ASSISTANT_DISABLED", "AI assistant is disabled on this server.")
	}
	if !s.gemini.IsConfigured() {
		return nil, middleware.NewAPIError(http.StatusServiceUnavailable, "GEMINI_NOT_CONFIGURED", "Gemini API key is not configured on the backend.")
	}

	convID := strings.TrimSpace(req.ConversationID)
	now := time.Now().UTC()
	if convID == "" {
		convID = uuid.NewString()
		if s.mongo != nil {
			title := strings.TrimSpace(req.Message)
			if len(title) > 60 {
				title = title[:60] + "..."
			}
			_, _ = s.mongo.DB.Collection(database.CollectionAIConversations).InsertOne(ctx, AIConversationDoc{
				ID:        convID,
				OwnerID:   ownerID.String(),
				Title:     title,
				CreatedAt: now,
				UpdatedAt: now,
			})
		}
	} else if s.mongo != nil {
		_, _ = s.mongo.DB.Collection(database.CollectionAIConversations).UpdateOne(
			ctx,
			bson.M{"_id": convID, "owner_id": ownerID.String()},
			bson.M{"$set": bson.M{"updated_at": now}},
		)
	}

	// Load prior conversation history from MongoDB.
	history := make([]gemini.AssistantMessage, 0)
	if s.mongo != nil {
		cur, err := s.mongo.DB.Collection(database.CollectionAIMessages).Find(
			ctx,
			bson.M{"conversation_id": convID, "owner_id": ownerID.String()},
			options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(16),
		)
		if err == nil {
			var docs []AIMessageDoc
			if err := cur.All(ctx, &docs); err == nil {
				for _, d := range docs {
					role := "user"
					if d.Role == "assistant" {
						role = "model"
					}
					history = append(history, gemini.AssistantMessage{Role: role, Content: d.Content})
				}
			}
		}
	}

	var referencedPhotos []map[string]any
	var referencedAlbums []map[string]any
	var pendingConfirm map[string]any

	executor := func(execCtx context.Context, name string, args map[string]any) (map[string]any, error) {
		return s.executeTool(execCtx, ownerID, convID, name, args, &referencedPhotos, &referencedAlbums, &pendingConfirm)
	}

	turnRes, usage, err := s.gemini.RunAssistantTurn(ctx, history, req.Message, BuildAssistantTools(), executor)
	if err != nil {
		return nil, middleware.NewAPIError(http.StatusBadGateway, "GEMINI_ERROR", "AI assistant request failed: "+err.Error())
	}

	if s.mongo != nil {
		userMsg := AIMessageDoc{
			ID:             uuid.NewString(),
			ConversationID: convID,
			OwnerID:        ownerID.String(),
			Role:           "user",
			Content:        req.Message,
			CreatedAt:      now,
		}
		assistantMsg := AIMessageDoc{
			ID:                  uuid.NewString(),
			ConversationID:      convID,
			OwnerID:             ownerID.String(),
			Role:                "assistant",
			Content:             turnRes.Reply,
			ToolTraces:          turnRes.ToolTraces,
			ReferencedPhotos:    referencedPhotos,
			ReferencedAlbums:    referencedAlbums,
			PendingConfirmation: pendingConfirm,
			CreatedAt:           time.Now().UTC(),
		}
		_, _ = s.mongo.DB.Collection(database.CollectionAIMessages).InsertMany(ctx, []any{userMsg, assistantMsg})
		s.recordUsageLog(ctx, ownerID, "assistant_chat", usage)
	}

	return map[string]any{
		"conversation_id":      convID,
		"reply":                turnRes.Reply,
		"tool_traces":          turnRes.ToolTraces,
		"referenced_photos":    referencedPhotos,
		"referenced_albums":    referencedAlbums,
		"pending_confirmation": pendingConfirm,
		"usage":                usage,
	}, nil
}

func (s *Service) executeTool(
	ctx context.Context,
	ownerID uuid.UUID,
	convID string,
	name string,
	args map[string]any,
	refPhotos *[]map[string]any,
	refAlbums *[]map[string]any,
	pendingConfirm *map[string]any,
) (map[string]any, error) {
	switch name {
	case "search_photos":
		query, _ := args["query"].(string)
		cat, _ := args["category"].(string)
		limit := intArg(args, "limit", 12, 30)
		resp, err := s.searchSvc.Search(ctx, ownerID, search.SearchRequest{
			Query:    query,
			Category: cat,
			Limit:    limit,
		})
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(resp.Results))
		for _, r := range resp.Results {
			item := compactPhotoRef(r.Photo)
			items = append(items, item)
			*refPhotos = append(*refPhotos, item)
		}
		return map[string]any{"count": len(items), "photos": items}, nil

	case "get_photo_details":
		idStr, _ := args["photo_id"].(string)
		pid, err := uuid.Parse(idStr)
		if err != nil {
			return nil, errors.New("invalid photo_id")
		}
		detail, err := s.photosSvc.GetPhotoDetail(ctx, ownerID, pid)
		if err != nil {
			return nil, err
		}
		*refPhotos = append(*refPhotos, compactPhotoRef(detail.Photo))
		return map[string]any{
			"id":                   detail.Photo.ID.String(),
			"title":                detail.Photo.Title,
			"short_caption":        detail.Photo.ShortCaption,
			"detailed_description": detail.Photo.DetailedDescription,
			"primary_category":     detail.Photo.PrimaryCategory,
			"extracted_text":       detail.Photo.ExtractedText,
			"file_size_bytes":      detail.Photo.FileSizeBytes,
			"tags":                 detail.Tags,
		}, nil

	case "list_albums":
		list, err := s.albumsSvc.ListAlbums(ctx, ownerID, "", nil)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(list))
		for _, a := range list {
			item := map[string]any{
				"id":          a.ID.String(),
				"title":       a.Title,
				"photo_count": a.PhotoCount,
				"cover_url":   a.CoverURL,
			}
			out = append(out, item)
			*refAlbums = append(*refAlbums, item)
		}
		return map[string]any{"albums": out}, nil

	case "get_album_details":
		idStr, _ := args["album_id"].(string)
		aid, err := uuid.Parse(idStr)
		if err != nil {
			return nil, errors.New("invalid album_id")
		}
		album, err := s.albumsSvc.GetAlbum(ctx, ownerID, aid)
		if err != nil {
			return nil, err
		}
		items, _, _, err := s.albumsSvc.ListAlbumPhotos(ctx, ownerID, aid, "", 20)
		if err != nil {
			return nil, err
		}
		pRefs := make([]map[string]any, 0, len(items))
		for _, p := range items {
			pRefs = append(pRefs, map[string]any{
				"id":             p.ID.String(),
				"title":          p.Title,
				"short_caption":  p.ShortCaption,
				"extracted_text": p.ExtractedText,
			})
		}
		*refAlbums = append(*refAlbums, map[string]any{
			"id":          album.ID.String(),
			"title":       album.Title,
			"photo_count": album.PhotoCount,
			"cover_url":   album.CoverURL,
		})
		return map[string]any{"album": album, "photos": pRefs}, nil

	case "create_album":
		title, _ := args["title"].(string)
		desc, _ := args["description"].(string)
		photoIDs := uuidSliceArg(args, "photo_ids")
		created, err := s.albumsSvc.CreateAlbum(ctx, ownerID, albums.CreateAlbumRequest{
			Title:       title,
			Description: desc,
			PhotoIDs:    photoIDs,
		})
		if err != nil {
			return nil, err
		}
		*refAlbums = append(*refAlbums, map[string]any{
			"id":          created.ID.String(),
			"title":       created.Title,
			"photo_count": created.PhotoCount,
			"cover_url":   created.CoverURL,
		})
		return map[string]any{"created_album": created}, nil

	case "add_photos_to_album":
		aid, err := uuid.Parse(stringArg(args, "album_id"))
		if err != nil {
			return nil, errors.New("invalid album_id")
		}
		pids := uuidSliceArg(args, "photo_ids")
		if err := s.albumsSvc.AddPhotos(ctx, ownerID, aid, pids); err != nil {
			return nil, err
		}
		return map[string]any{"added_count": len(pids)}, nil

	case "remove_photos_from_album":
		aid, err := uuid.Parse(stringArg(args, "album_id"))
		if err != nil {
			return nil, errors.New("invalid album_id")
		}
		pids := uuidSliceArg(args, "photo_ids")
		if err := s.albumsSvc.RemovePhotos(ctx, ownerID, aid, pids); err != nil {
			return nil, err
		}
		return map[string]any{"removed_count": len(pids)}, nil

	case "find_duplicates":
		groups, savings, err := s.photosSvc.FindDuplicates(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"group_count":             len(groups),
			"estimated_savings_bytes": savings,
			"groups":                  groups,
		}, nil

	case "get_storage_usage":
		report, err := s.storageSvc.GetUsageReport(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"used_bytes":              report.Usage.UsedBytes,
			"quota_bytes":             report.Usage.QuotaBytes,
			"trashed_bytes":           report.Usage.TrashedBytes,
			"photo_count":             report.Usage.PhotoCount,
			"used_percent":            report.UsedPercent,
			"estimated_savings_bytes": report.EstimatedSavingsBytes,
			"largest_photos":          report.LargestPhotos,
		}, nil

	case "suggest_albums":
		suggestions, err := s.albumsSvc.SuggestSmartAlbums(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"suggestions": suggestions}, nil

	case "generate_photo_description":
		pid, err := uuid.Parse(stringArg(args, "photo_id"))
		if err != nil {
			return nil, errors.New("invalid photo_id")
		}
		detail, err := s.photosSvc.GetPhotoDetail(ctx, ownerID, pid)
		if err != nil {
			return nil, err
		}
		if detail.Photo.DetailedDescription == "" && s.gemini.IsConfigured() {
			if err := s.ProcessPhotoAnalysis(ctx, ownerID, pid, uuid.New(), true); err == nil {
				if refreshed, rErr := s.photosSvc.GetPhotoDetail(ctx, ownerID, pid); rErr == nil {
					detail = refreshed
				}
			}
		}
		return map[string]any{
			"photo_id":             pid.String(),
			"title":                detail.Photo.Title,
			"short_caption":        detail.Photo.ShortCaption,
			"detailed_description": detail.Photo.DetailedDescription,
		}, nil

	case "get_recent_uploads":
		limit := intArg(args, "limit", 10, 30)
		items, _, _, err := s.photosSvc.ListPhotos(ctx, ownerID, photos.ListPhotosFilter{Limit: limit})
		if err != nil {
			return nil, err
		}
		refs := make([]map[string]any, 0, len(items))
		for _, p := range items {
			ref := compactPhotoRef(p)
			refs = append(refs, ref)
			*refPhotos = append(*refPhotos, ref)
		}
		return map[string]any{"photos": refs}, nil

	case "get_favorite_photos":
		limit := intArg(args, "limit", 10, 30)
		fav := true
		items, _, _, err := s.photosSvc.ListPhotos(ctx, ownerID, photos.ListPhotosFilter{FavoritesOnly: &fav, Limit: limit})
		if err != nil {
			return nil, err
		}
		refs := make([]map[string]any, 0, len(items))
		for _, p := range items {
			ref := compactPhotoRef(p)
			refs = append(refs, ref)
			*refPhotos = append(*refPhotos, ref)
		}
		return map[string]any{"photos": refs}, nil

	case "request_delete_photos":
		pids := uuidSliceArg(args, "photo_ids")
		if len(pids) == 0 {
			return nil, errors.New("no valid photo_ids supplied")
		}
		payload, _ := json.Marshal(map[string]any{"photo_ids": pids})
		summary := fmt.Sprintf("Move %d photo(s) to Trash", len(pids))
		conf, err := s.queries.CreateAIConfirmation(ctx, db.CreateAIConfirmationParams{
			OwnerID:        ownerID,
			ConversationID: convID,
			ActionType:     "trash_photos",
			Summary:        summary,
			Payload:        payload,
			ExpiresAt:      pgtype.Timestamptz{Time: time.Now().UTC().Add(15 * time.Minute), Valid: true},
		})
		if err != nil {
			return nil, err
		}
		*pendingConfirm = map[string]any{
			"confirmation_id": conf.ID.String(),
			"action_type":     conf.ActionType,
			"summary":         conf.Summary,
		}
		return map[string]any{
			"confirmation_required": true,
			"confirmation_id":       conf.ID.String(),
			"summary":               summary,
		}, nil

	case "request_create_public_share":
		title := stringArg(args, "title")
		albumID := stringArg(args, "album_id")
		pids := uuidSliceArg(args, "photo_ids")
		payload, _ := json.Marshal(map[string]any{
			"title":     title,
			"album_id":  albumID,
			"photo_ids": pids,
		})
		summary := fmt.Sprintf("Create public sharing link %q", title)
		conf, err := s.queries.CreateAIConfirmation(ctx, db.CreateAIConfirmationParams{
			OwnerID:        ownerID,
			ConversationID: convID,
			ActionType:     "create_public_share",
			Summary:        summary,
			Payload:        payload,
			ExpiresAt:      pgtype.Timestamptz{Time: time.Now().UTC().Add(15 * time.Minute), Valid: true},
		})
		if err != nil {
			return nil, err
		}
		*pendingConfirm = map[string]any{
			"confirmation_id": conf.ID.String(),
			"action_type":     conf.ActionType,
			"summary":         conf.Summary,
		}
		return map[string]any{
			"confirmation_required": true,
			"confirmation_id":       conf.ID.String(),
			"summary":               summary,
		}, nil

	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

// ConfirmAction executes or cancels a previously requested destructive or privacy-sensitive assistant action.
func (s *Service) ConfirmAction(ctx context.Context, ownerID uuid.UUID, req ConfirmActionRequest) (map[string]any, error) {
	conf, err := s.queries.GetAIConfirmation(ctx, db.GetAIConfirmationParams{
		ID:      req.ConfirmationID,
		OwnerID: ownerID,
	})
	if err != nil {
		return nil, err
	}
	if conf.Status != "pending" {
		return nil, middleware.BadRequest("Confirmation has already been processed.")
	}
	if time.Now().UTC().After(conf.ExpiresAt.Time) {
		_, _ = s.queries.MarkAIConfirmationStatus(ctx, db.MarkAIConfirmationStatusParams{
			ID:      conf.ID,
			OwnerID: ownerID,
			Status:  "expired",
		})
		return nil, middleware.BadRequest("Confirmation request expired.")
	}

	if !req.Approve {
		_, _ = s.queries.MarkAIConfirmationStatus(ctx, db.MarkAIConfirmationStatusParams{
			ID:      conf.ID,
			OwnerID: ownerID,
			Status:  "cancelled",
		})
		return map[string]any{"status": "cancelled"}, nil
	}

	if _, err := s.queries.MarkAIConfirmationStatus(ctx, db.MarkAIConfirmationStatusParams{
		ID:      conf.ID,
		OwnerID: ownerID,
		Status:  "confirmed",
	}); err != nil {
		return nil, err
	}

	switch conf.ActionType {
	case "trash_photos":
		var payload struct {
			PhotoIDs []uuid.UUID `json:"photo_ids"`
		}
		if err := json.Unmarshal(conf.Payload, &payload); err != nil {
			return nil, err
		}
		affected, err := s.photosSvc.BulkAction(ctx, ownerID, photos.BulkPhotoRequest{
			Action:   "trash",
			PhotoIDs: payload.PhotoIDs,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": "confirmed", "trashed_count": affected}, nil

	case "create_public_share":
		var payload struct {
			Title    string      `json:"title"`
			AlbumID  string      `json:"album_id"`
			PhotoIDs []uuid.UUID `json:"photo_ids"`
		}
		if err := json.Unmarshal(conf.Payload, &payload); err != nil {
			return nil, err
		}
		shareReq := sharing.CreateShareRequest{
			Title:         payload.Title,
			ShareType:     "public",
			PhotoIDs:      payload.PhotoIDs,
			AllowDownload: true,
		}
		if payload.AlbumID != "" {
			if aid, err := uuid.Parse(payload.AlbumID); err == nil {
				shareReq.AlbumID = &aid
			}
		}
		created, err := s.sharingSvc.CreateShare(ctx, ownerID, shareReq)
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": "confirmed", "share": created}, nil

	default:
		return nil, middleware.BadRequest("Unsupported confirmation action type.")
	}
}

// ListConversations returns assistant conversation threads for the user.
func (s *Service) ListConversations(ctx context.Context, ownerID uuid.UUID) ([]AIConversationDoc, error) {
	if s.mongo == nil {
		return []AIConversationDoc{}, nil
	}
	cur, err := s.mongo.DB.Collection(database.CollectionAIConversations).Find(
		ctx,
		bson.M{"owner_id": ownerID.String()},
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}}).SetLimit(50),
	)
	if err != nil {
		return nil, err
	}
	var out []AIConversationDoc
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []AIConversationDoc{}
	}
	return out, nil
}

// GetConversationMessages loads messages in a user-owned conversation.
func (s *Service) GetConversationMessages(ctx context.Context, ownerID uuid.UUID, conversationID string) ([]AIMessageDoc, error) {
	if s.mongo == nil {
		return []AIMessageDoc{}, nil
	}
	cur, err := s.mongo.DB.Collection(database.CollectionAIMessages).Find(
		ctx,
		bson.M{"conversation_id": conversationID, "owner_id": ownerID.String()},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	var out []AIMessageDoc
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []AIMessageDoc{}
	}
	return out, nil
}

// DeleteConversation deletes a conversation and its messages for the user.
func (s *Service) DeleteConversation(ctx context.Context, ownerID uuid.UUID, conversationID string) error {
	if s.mongo == nil {
		return nil
	}
	_, err := s.mongo.DB.Collection(database.CollectionAIConversations).DeleteOne(ctx, bson.M{"_id": conversationID, "owner_id": ownerID.String()})
	if err != nil {
		return err
	}
	_, _ = s.mongo.DB.Collection(database.CollectionAIMessages).DeleteMany(ctx, bson.M{"conversation_id": conversationID, "owner_id": ownerID.String()})
	return nil
}

func (s *Service) recordProcessingLog(ctx context.Context, photoID, ownerID, jobID uuid.UUID, jobType, status, model string, start time.Time, err error) {
	if s.mongo == nil {
		return
	}
	var errMsg string
	if err != nil {
		errMsg = err.Error()
	}
	_, _ = s.mongo.DB.Collection(database.CollectionAIProcessingLogs).InsertOne(ctx, AIProcessingLogDoc{
		PhotoID:   photoID.String(),
		OwnerID:   ownerID.String(),
		JobID:     jobID.String(),
		JobType:   jobType,
		Status:    status,
		Model:     model,
		LatencyMs: time.Since(start).Milliseconds(),
		Error:     errMsg,
		CreatedAt: time.Now().UTC(),
	})
}

func (s *Service) recordUsageLog(ctx context.Context, ownerID uuid.UUID, op string, u *gemini.UsageMetrics) {
	if s.mongo == nil || u == nil {
		return
	}
	_, _ = s.mongo.DB.Collection(database.CollectionAIUsageLogs).InsertOne(ctx, AIUsageLogDoc{
		OwnerID:         ownerID.String(),
		Operation:       op,
		Model:           u.Model,
		PromptTokens:    u.PromptTokens,
		CandidateTokens: u.CandidateTokens,
		TotalTokens:     u.TotalTokens,
		LatencyMs:       u.LatencyMs,
		CreatedAt:       time.Now().UTC(),
	})
}

func buildEmbeddingSourceText(filename string, res *gemini.PhotoAnalysisResult) string {
	var b strings.Builder
	if res.Title != "" {
		b.WriteString("Title: ")
		b.WriteString(res.Title)
		b.WriteString("\n")
	}
	if res.ShortCaption != "" {
		b.WriteString("Caption: ")
		b.WriteString(res.ShortCaption)
		b.WriteString("\n")
	}
	if res.DetailedDescription != "" {
		b.WriteString("Description: ")
		b.WriteString(res.DetailedDescription)
		b.WriteString("\n")
	}
	if res.PrimaryCategory != "" {
		b.WriteString("Category: ")
		b.WriteString(res.PrimaryCategory)
		b.WriteString("\n")
	}
	if len(res.Tags) > 0 {
		b.WriteString("Tags: ")
		b.WriteString(strings.Join(res.Tags, ", "))
		b.WriteString("\n")
	}
	if len(res.DetectedObjects) > 0 {
		b.WriteString("Objects: ")
		b.WriteString(strings.Join(res.DetectedObjects, ", "))
		b.WriteString("\n")
	}
	if res.SceneDescription != "" {
		b.WriteString("Scene: ")
		b.WriteString(res.SceneDescription)
		b.WriteString("\n")
	}
	if len(res.DominantColors) > 0 {
		b.WriteString("Colors: ")
		b.WriteString(strings.Join(res.DominantColors, ", "))
		b.WriteString("\n")
	}
	if res.ExtractedText != "" {
		text := res.ExtractedText
		if len(text) > 1200 {
			text = text[:1200]
		}
		b.WriteString("Extracted text: ")
		b.WriteString(text)
		b.WriteString("\n")
	}
	if filename != "" {
		b.WriteString("Filename: ")
		b.WriteString(filename)
	}
	return b.String()
}

func compactPhotoRef(p photos.PhotoDTO) map[string]any {
	return map[string]any{
		"id":               p.ID.String(),
		"title":            p.Title,
		"short_caption":    p.ShortCaption,
		"primary_category": p.PrimaryCategory,
		"thumbnail_url":    p.URLs.Thumbnail,
		"file_size_bytes":  p.FileSizeBytes,
	}
}

func intArg(args map[string]any, key string, fallback, maxVal int) int {
	raw, ok := args[key]
	if !ok {
		return fallback
	}
	switch v := raw.(type) {
	case float64:
		n := int(v)
		if n > 0 && n <= maxVal {
			return n
		}
	case int:
		if v > 0 && v <= maxVal {
			return v
		}
	}
	return fallback
}

func stringArg(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func uuidSliceArg(args map[string]any, key string) []uuid.UUID {
	raw, ok := args[key].([]any)
	if !ok {
		return nil
	}
	out := make([]uuid.UUID, 0, len(raw))
	for _, item := range raw {
		if str, ok := item.(string); ok {
			if id, err := uuid.Parse(strings.TrimSpace(str)); err == nil {
				out = append(out, id)
			}
		}
	}
	return out
}

// Handler exposes AI status, conversational assistant, and action confirmation endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates an ai Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Status(c *gin.Context) {
	middleware.RespondSuccess(c, http.StatusOK, h.service.Status(), nil)
}

func (h *Handler) Chat(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Message is required."))
		return
	}
	res, err := h.service.Chat(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, res, nil)
}

func (h *Handler) ConfirmAction(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req ConfirmActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid confirmation payload."))
		return
	}
	res, err := h.service.ConfirmAction(c.Request.Context(), user.ID, req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Confirmation request not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, res, nil)
}

func (h *Handler) ListConversations(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.ListConversations(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) GetConversation(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.GetConversationMessages(c.Request.Context(), user.ID, c.Param("id"))
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) DeleteConversation(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	if err := h.service.DeleteConversation(c.Request.Context(), user.ID, c.Param("id")); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"deleted": true}, nil)
}
