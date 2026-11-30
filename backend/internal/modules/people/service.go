package people

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/integrations/face"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PersonDTO includes face count and cover thumbnail URL.
type PersonDTO struct {
	db.ListPeopleByOwnerRow
	CoverURL string `json:"cover_url,omitempty"`
}

// Service manages optional, consent-gated facial clusters and biometric erasure.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	cloudinary *cloudinary.Client
	provider   face.Provider
}

// NewService constructs a people Service.
func NewService(pool *pgxpool.Pool, cld *cloudinary.Client, provider face.Provider) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{
		pool:       pool,
		queries:    q,
		cloudinary: cld,
		provider:   provider,
	}
}

// Status reports biometric consent and dedicated face-provider availability.
func (s *Service) Status(ctx context.Context, ownerID uuid.UUID) (map[string]any, error) {
	settings, err := s.queries.EnsureUserSettings(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	configured := s.provider != nil && s.provider.IsConfigured()
	providerName := "unconfigured"
	if s.provider != nil {
		providerName = s.provider.Name()
	}
	return map[string]any{
		"provider_configured":   configured,
		"provider_name":         providerName,
		"face_grouping_consent": settings.FaceGroupingConsent,
		"ready":                 configured && settings.FaceGroupingConsent,
	}, nil
}

// List returns named/unnamed face groups for the user.
func (s *Service) List(ctx context.Context, ownerID uuid.UUID) ([]PersonDTO, error) {
	rows, err := s.queries.ListPeopleByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]PersonDTO, 0, len(rows))
	for _, r := range rows {
		var coverURL string
		if r.CoverPhotoID.Valid {
			pid := uuid.UUID(r.CoverPhotoID.Bytes)
			if p, err := s.queries.GetPhotoByID(ctx, db.GetPhotoByIDParams{ID: pid, OwnerID: ownerID}); err == nil {
				coverURL = s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation).Thumbnail
			}
		}
		out = append(out, PersonDTO{
			ListPeopleByOwnerRow: r,
			CoverURL:             coverURL,
		})
	}
	return out, nil
}

// Rename updates a person's label.
func (s *Service) Rename(ctx context.Context, ownerID, personID uuid.UUID, name string) (db.Person, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return db.Person{}, middleware.BadRequest("Person name cannot be empty.")
	}
	return s.queries.RenamePerson(ctx, db.RenamePersonParams{
		ID:      personID,
		OwnerID: ownerID,
		Name:    trimmed,
	})
}

// Merge merges sourcePersonID into targetPersonID inside a transaction.
func (s *Service) Merge(ctx context.Context, ownerID, sourceID, targetID uuid.UUID) error {
	if sourceID == targetID {
		return middleware.BadRequest("Cannot merge a person into themselves.")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	if err := qtx.ReassignPersonFaces(ctx, db.ReassignPersonFacesParams{
		OwnerID:    ownerID,
		PersonID:   toPGUUID(sourceID),
		PersonID_2: toPGUUID(targetID),
	}); err != nil {
		return err
	}
	if err := qtx.DeletePerson(ctx, db.DeletePersonParams{ID: sourceID, OwnerID: ownerID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DetachFace removes an incorrect face assignment from a person group.
func (s *Service) DetachFace(ctx context.Context, ownerID, faceID uuid.UUID) error {
	return s.queries.DetachFaceFromPerson(ctx, db.DetachFaceFromPersonParams{ID: faceID, OwnerID: ownerID})
}

// DeleteAllBiometrics revokes face grouping consent and deletes all face embeddings and person groups.
func (s *Service) DeleteAllBiometrics(ctx context.Context, ownerID uuid.UUID) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	if err := qtx.DeleteAllBiometricsByOwner(ctx, ownerID); err != nil {
		return err
	}
	if err := qtx.DeleteAllPeopleByOwner(ctx, ownerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func toPGUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

// Handler exposes people/face REST endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a people Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Status(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	status, err := h.service.Status(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, status, nil)
}

func (h *Handler) List(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.List(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) Rename(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	personID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid person ID."))
		return
	}
	var body struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Name is required."))
		return
	}
	updated, err := h.service.Rename(c.Request.Context(), user.ID, personID, body.Name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Person not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) Merge(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var body struct {
		SourcePersonID uuid.UUID `json:"source_person_id" binding:"required"`
		TargetPersonID uuid.UUID `json:"target_person_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid merge payload."))
		return
	}
	if err := h.service.Merge(c.Request.Context(), user.ID, body.SourcePersonID, body.TargetPersonID); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"merged": true}, nil)
}

func (h *Handler) DetachFace(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	faceID, err := uuid.Parse(c.Param("faceId"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid face ID."))
		return
	}
	if err := h.service.DetachFace(c.Request.Context(), user.ID, faceID); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"detached": true}, nil)
}

func (h *Handler) DeleteBiometrics(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	if err := h.service.DeleteAllBiometrics(c.Request.Context(), user.ID); err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"biometrics_deleted": true}, nil)
}
