package users

import (
	"net/http"
	"strconv"

	"github.com/gallerygo/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler exposes REST endpoints for session bootstrap, user profile, settings, notifications, and account lifecycle.
type Handler struct {
	service *Service
}

// NewHandler creates a users Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Session(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	profile, err := h.service.GetSessionProfile(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, profile, nil)
}

func (h *Handler) GetMe(c *gin.Context) {
	h.Session(c)
}

func (h *Handler) UpdateMe(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid profile payload."))
		return
	}
	updated, err := h.service.UpdateProfile(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) CompleteOnboarding(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req OnboardingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid onboarding payload."))
		return
	}
	profile, err := h.service.CompleteOnboarding(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, profile, nil)
}

func (h *Handler) GetSettings(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	settings, err := h.service.GetSettings(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, settings, nil)
}

func (h *Handler) UpdateSettings(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	var req UpdateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid settings payload."))
		return
	}
	updated, err := h.service.UpdateSettings(c.Request.Context(), user.ID, req)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, updated, nil)
}

func (h *Handler) ListNotifications(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	items, err := h.service.ListNotifications(c.Request.Context(), user.ID, int32(limit))
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, items, nil)
}

func (h *Handler) MarkNotificationRead(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	notifID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.RespondError(c, middleware.BadRequest("Invalid notification ID."))
		return
	}
	if err := h.service.MarkNotificationRead(c.Request.Context(), user.ID, notifID); err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"read": true}, nil)
}

func (h *Handler) MarkAllNotificationsRead(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	if err := h.service.MarkAllNotificationsRead(c.Request.Context(), user.ID); err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"read_all": true}, nil)
}

func (h *Handler) ExportData(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	exported, err := h.service.ExportData(c.Request.Context(), user.ID)
	if err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, exported, nil)
}

func (h *Handler) DeleteAccount(c *gin.Context) {
	user := middleware.MustAuthUser(c)
	if user == nil {
		return
	}
	if err := h.service.DeleteAccount(c.Request.Context(), user.ID); err != nil {
		middleware.RespondError(c, mapServiceErr(err))
		return
	}
	middleware.RespondSuccess(c, http.StatusOK, gin.H{"deleted": true}, nil)
}
