package sharing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"github.com/gallerygo/backend/internal/database/db"
	"github.com/gallerygo/backend/internal/integrations/cloudinary"
	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// CreateShareRequest specifies sharing link parameters.
type CreateShareRequest struct {
	Title          string      `json:"title" binding:"max=140"`
	ShareType      string      `json:"share_type" binding:"required"` // "public" | "private"
	AlbumID        *uuid.UUID  `json:"album_id"`
	PhotoIDs       []uuid.UUID `json:"photo_ids"`
	RecipientEmail string      `json:"recipient_email"`
	Password       string      `json:"password"`
	AllowDownload  bool        `json:"allow_download"`
	ExpiresInHours *int        `json:"expires_in_hours"`
}

// CreateShareResponse returns the link metadata and raw token once upon creation.
type CreateShareResponse struct {
	Share    db.SharedLink `json:"share"`
	Token    string        `json:"token"`
	ShareURL string        `json:"share_url"`
}

// SharedPhotoDTO exposes safe, permission-checked photo fields to authorized viewers.
type SharedPhotoDTO struct {
	ID               uuid.UUID `json:"id"`
	Title            string    `json:"title"`
	ShortCaption     string    `json:"short_caption"`
	OriginalFilename string    `json:"original_filename"`
	Width            int32     `json:"width"`
	Height           int32     `json:"height"`
	Format           string    `json:"format"`
	PreviewURL       string    `json:"preview_url"`
	ThumbnailURL     string    `json:"thumbnail_url"`
	DownloadURL      string    `json:"download_url,omitempty"`
}

// PublicShareView represents the public shared gallery response.
type PublicShareView struct {
	ID               uuid.UUID        `json:"id"`
	Title            string           `json:"title"`
	ShareType        string           `json:"share_type"`
	PasswordRequired bool             `json:"password_required"`
	AllowDownload    bool             `json:"allow_download"`
	ExpiresAt        *time.Time       `json:"expires_at,omitempty"`
	Photos           []SharedPhotoDTO `json:"photos"`
}

// Service manages secure sharing links and access enforcement.
type Service struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	cloudinary *cloudinary.Client
	cfg        *config.Config
}

// NewService constructs a sharing Service.
func NewService(pool *pgxpool.Pool, cld *cloudinary.Client, cfg *config.Config) *Service {
	var q *db.Queries
	if pool != nil {
		q = db.New(pool)
	}
	return &Service{pool: pool, queries: q, cloudinary: cld, cfg: cfg}
}

// CreateShare generates a cryptographically random token, hashes it with HMAC, and persists the share link.
func (s *Service) CreateShare(ctx context.Context, ownerID uuid.UUID, req CreateShareRequest) (*CreateShareResponse, error) {
	if req.ShareType != "public" && req.ShareType != "private" {
		return nil, middleware.BadRequest("share_type must be 'public' or 'private'")
	}
	if req.AlbumID == nil && len(req.PhotoIDs) == 0 {
		return nil, middleware.BadRequest("Provide either album_id or at least one photo_id to share.")
	}
	if req.ShareType == "private" && strings.TrimSpace(req.RecipientEmail) == "" && req.Password == "" {
		return nil, middleware.BadRequest("Private shares require a recipient_email or password.")
	}

	rawToken, err := generateToken(32)
	if err != nil {
		return nil, err
	}
	tokenHash := s.hashToken(rawToken)

	var pwdHash string
	if strings.TrimSpace(req.Password) != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		pwdHash = string(hashed)
	}

	var expires pgtype.Timestamptz
	expHours := s.cfg.Sharing.DefaultExpiryHours
	if req.ExpiresInHours != nil {
		expHours = *req.ExpiresInHours
	}
	if expHours > 0 {
		expires = pgtype.Timestamptz{Time: time.Now().UTC().Add(time.Duration(expHours) * time.Hour), Valid: true}
	}

	var albumPG pgtype.UUID
	if req.AlbumID != nil {
		if _, err := s.queries.GetAlbumByID(ctx, db.GetAlbumByIDParams{ID: *req.AlbumID, OwnerID: ownerID}); err != nil {
			return nil, middleware.NotFound("Album not found.")
		}
		albumPG = pgtype.UUID{Bytes: *req.AlbumID, Valid: true}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	created, err := qtx.CreateSharedLink(ctx, db.CreateSharedLinkParams{
		OwnerID:        ownerID,
		AlbumID:        albumPG,
		TokenHash:      tokenHash,
		ShareType:      req.ShareType,
		Title:          strings.TrimSpace(req.Title),
		RecipientEmail: strings.TrimSpace(strings.ToLower(req.RecipientEmail)),
		PasswordHash:   pwdHash,
		AllowDownload:  req.AllowDownload,
		ExpiresAt:      expires,
	})
	if err != nil {
		return nil, err
	}

	for _, pid := range req.PhotoIDs {
		if err := qtx.AttachSharedLinkPhoto(ctx, db.AttachSharedLinkPhotoParams{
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

	created.PasswordHash = ""
	shareURL := strings.TrimRight(s.cfg.App.FrontendURL, "/") + "/s/" + rawToken
	return &CreateShareResponse{
		Share:    created,
		Token:    rawToken,
		ShareURL: shareURL,
	}, nil
}

// ListShares returns all share links created by the owner (never exposing password hashes).
func (s *Service) ListShares(ctx context.Context, ownerID uuid.UUID) ([]db.ListSharedLinksByOwnerRow, error) {
	rows, err := s.queries.ListSharedLinksByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].PasswordHash = ""
	}
	return rows, nil
}

// RevokeShare revokes an existing link immediately.
func (s *Service) RevokeShare(ctx context.Context, ownerID, shareID uuid.UUID) (db.SharedLink, error) {
	link, err := s.queries.RevokeSharedLink(ctx, db.RevokeSharedLinkParams{ID: shareID, OwnerID: ownerID})
	link.PasswordHash = ""
	return link, err
}

// AccessShare validates token, expiration, revocation, optional password, and returns signed view URLs.
func (s *Service) AccessShare(ctx context.Context, rawToken, password string) (*PublicShareView, error) {
	link, err := s.queries.GetSharedLinkByTokenHash(ctx, s.hashToken(rawToken))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, middleware.NotFound("Shared link not found.")
		}
		return nil, err
	}
	if link.RevokedAt.Valid {
		return nil, middleware.NewAPIError(http.StatusGone, "SHARE_REVOKED", "This shared link has been revoked by its owner.")
	}
	if link.ExpiresAt.Valid && time.Now().UTC().After(link.ExpiresAt.Time) {
		return nil, middleware.NewAPIError(http.StatusGone, "SHARE_EXPIRED", "This shared link has expired.")
	}

	var expiresAt *time.Time
	if link.ExpiresAt.Valid {
		t := link.ExpiresAt.Time
		expiresAt = &t
	}

	// If password protected and password not yet provided or incorrect:
	if link.PasswordHash != "" {
		if password == "" {
			return &PublicShareView{
				ID:               link.ID,
				Title:            link.Title,
				ShareType:        link.ShareType,
				PasswordRequired: true,
				AllowDownload:    link.AllowDownload,
				ExpiresAt:        expiresAt,
				Photos:           []SharedPhotoDTO{},
			}, nil
		}
		if err := bcrypt.CompareHashAndPassword([]byte(link.PasswordHash), []byte(password)); err != nil {
			return nil, middleware.Unauthorized("Incorrect share link password.")
		}
	}

	photos, err := s.queries.ListSharedLinkPhotos(ctx, link.ID)
	if err != nil {
		return nil, err
	}
	_ = s.queries.IncrementSharedLinkAccess(ctx, link.ID)

	items := make([]SharedPhotoDTO, 0, len(photos))
	for _, p := range photos {
		urls := s.cloudinary.BuildDeliveryURLs(p.CloudinaryPublicID, p.CloudinaryDeliveryType, p.CloudinaryVersion, p.EditedTransformation)
		dto := SharedPhotoDTO{
			ID:               p.ID,
			Title:            p.Title,
			ShortCaption:     p.ShortCaption,
			OriginalFilename: p.OriginalFilename,
			Width:            p.Width,
			Height:           p.Height,
			Format:           p.Format,
			PreviewURL:       urls.Preview,
			ThumbnailURL:     urls.Thumbnail,
		}
		if link.AllowDownload {
			dto.DownloadURL = urls.Download
		}
		items = append(items, dto)
	}

	return &PublicShareView{
		ID:               link.ID,
		Title:            link.Title,
		ShareType:        link.ShareType,
		PasswordRequired: false,
		AllowDownload:    link.AllowDownload,
		ExpiresAt:        expiresAt,
		Photos:           items,
	}, nil
}

func (s *Service) hashToken(raw string) string {
	secret := s.cfg.Sharing.TokenSecret
	if secret == "" {
		secret = s.cfg.Cloudinary.APISecret + ":" + s.cfg.Firebase.ProjectID
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

func generateToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Handler exposes authenticated share management and public share viewer endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a sharing Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	items, err := h.service.ListShares(c.Request.Context(), user.ID)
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
	var req CreateShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid share creation payload."))
		return
	}
	resp, err := h.service.CreateShare(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusCreated, resp, nil)
}

func (h *Handler) Revoke(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid share link ID."))
		return
	}
	link, err := h.service.RevokeShare(c.Request.Context(), user.ID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			middleware.RespondError(c, middleware.NotFound("Share link not found."))
			return
		}
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, link, nil)
}

func (h *Handler) PublicGet(c *gin.Context) {
	token := c.Param("token")
	view, err := h.service.AccessShare(c.Request.Context(), token, "")
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, view, nil)
}

func (h *Handler) PublicUnlock(c *gin.Context) {
	token := c.Param("token")
	var body struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Password is required."))
		return
	}
	view, err := h.service.AccessShare(c.Request.Context(), token, body.Password)
	if err != nil {
		middleware.RespondError(c, err)
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, view, nil)
}
