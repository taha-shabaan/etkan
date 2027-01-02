package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UseCases interface {
	ScheduleSession(ctx context.Context, academyID uuid.UUID, caller app.CallerScope, input app.ScheduleSessionInput) (app.SessionDetailView, error)
	ListSessions(ctx context.Context, academyID uuid.UUID, caller app.CallerScope) ([]app.SessionView, error)
	GetSession(ctx context.Context, academyID, sessionID uuid.UUID, caller app.CallerScope) (app.SessionDetailView, error)
	MarkStudentAttendance(ctx context.Context, academyID, sessionID, studentID uuid.UUID, status domain.AttendanceStatus, notes string, caller app.CallerScope) (app.SessionDetailView, error)
	StartSession(ctx context.Context, academyID, sessionID uuid.UUID, caller app.CallerScope) (app.SessionView, error)
	CompleteSession(ctx context.Context, academyID, sessionID uuid.UUID, caller app.CallerScope) (app.SessionView, error)
	CancelSession(ctx context.Context, academyID, sessionID uuid.UUID, caller app.CallerScope) (app.SessionView, error)
	UpdateTimezone(ctx context.Context, academyID, userID uuid.UUID, rawTZ string) (string, error)
	ListMeetingConnections(ctx context.Context, academyID uuid.UUID, caller app.CallerScope) ([]app.MeetingConnectionView, error)
	StartMeetingOAuth(ctx context.Context, academyID uuid.UUID, caller app.CallerScope, rawProvider string) (app.MeetingConnectView, error)
	HandleMeetingCallback(ctx context.Context, rawProvider, code, rawState, providerErr string) (app.MeetingCallbackResult, error)
	DisconnectMeetingProvider(ctx context.Context, academyID uuid.UUID, caller app.CallerScope, rawProvider string) error
}

type Handler struct {
	svc                 UseCases
	subdomainMW         gin.HandlerFunc
	requireAuthMW       gin.HandlerFunc
	centralCallbackHost string
}

func NewHandler(svc UseCases, subdomainMW, requireAuthMW gin.HandlerFunc, callbackBaseURL string) *Handler {
	cbHost := ""
	if parsed, err := url.Parse(strings.TrimSpace(callbackBaseURL)); err == nil && parsed.Host != "" {
		cbHost = strings.ToLower(parsed.Hostname())
	}
	return &Handler{
		svc:                 svc,
		subdomainMW:         subdomainMW,
		requireAuthMW:       requireAuthMW,
		centralCallbackHost: cbHost,
	}
}

func (h *Handler) Mount(v1 *gin.RouterGroup) {
	teaching := v1.Group("/academy/teaching")
	if h.subdomainMW != nil {
		teaching.Use(h.subdomainMW)
	}
	if h.requireAuthMW != nil {
		teaching.Use(h.requireAuthMW)
	} else {
		teaching.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "teaching auth not configured"})
		})
	}

	teaching.POST("/sessions", h.scheduleSession)
	teaching.GET("/sessions", h.listSessions)
	teaching.GET("/sessions/:sessionId", h.getSession)
	teaching.PUT("/sessions/:sessionId/attendance/:studentId", h.markAttendance)
	teaching.POST("/sessions/:sessionId/start", h.startSession)
	teaching.POST("/sessions/:sessionId/complete", h.completeSession)
	teaching.POST("/sessions/:sessionId/cancel", h.cancelSession)
	teaching.PATCH("/timezone", h.updateTimezone)

	teaching.GET("/integrations/meetings", h.listMeetingConnections)
	teaching.POST("/integrations/meetings/:provider/connect", h.connectMeetingProvider)
	teaching.DELETE("/integrations/meetings/:provider", h.disconnectMeetingProvider)

	// Central OAuth callback host (ADR-0003): no subdomain or auth cookie required;
	// bound by HMAC-signed state + single-use DB nonce.
	v1.GET("/oauth/meetings/:provider/callback", h.handleMeetingCallback)
}

func requireTeachingContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
	val, exists := c.Get("academy")
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return uuid.Nil, app.CallerScope{}, false
	}
	view, ok := val.(academycontracts.AcademyView)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return uuid.Nil, app.CallerScope{}, false
	}
	academyID, err := uuid.Parse(view.ID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return uuid.Nil, app.CallerScope{}, false
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return uuid.Nil, app.CallerScope{}, false
	}
	return academyID, app.CallerScope{
		UserID:      ac.GetUserID(),
		Roles:       ac.GetRoles(),
		Permissions: ac.GetPermissions(),
	}, true
}

type scheduleSessionRequest struct {
	ClassGroupID    string `json:"class_group_id" binding:"required"`
	StartsAt        string `json:"starts_at" binding:"required"`
	EndsAt          string `json:"ends_at" binding:"required"`
	MeetingURL      string `json:"meeting_url"`
	MeetingProvider string `json:"meeting_provider"`
	IdempotencyKey  string `json:"idempotency_key"`
}

func (h *Handler) scheduleSession(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	var req scheduleSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session payload"})
		return
	}
	groupID, err := uuid.Parse(strings.TrimSpace(req.ClassGroupID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_group_id"})
		return
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.StartsAt))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "starts_at must be RFC3339"})
		return
	}
	endsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.EndsAt))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ends_at must be RFC3339"})
		return
	}

	view, err := h.svc.ScheduleSession(c.Request.Context(), academyID, caller, app.ScheduleSessionInput{
		ClassGroupID:    groupID,
		StartsAt:        startsAt,
		EndsAt:          endsAt,
		MeetingURL:      req.MeetingURL,
		MeetingProvider: req.MeetingProvider,
		IdempotencyKey:  req.IdempotencyKey,
	})
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) listSessions(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessions, err := h.svc.ListSessions(c.Request.Context(), academyID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

func parseSessionIDParam(c *gin.Context) (uuid.UUID, bool) {
	sessionID, err := uuid.Parse(c.Param("sessionId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return uuid.Nil, false
	}
	return sessionID, true
}

func (h *Handler) getSession(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessionID, ok := parseSessionIDParam(c)
	if !ok {
		return
	}
	view, err := h.svc.GetSession(c.Request.Context(), academyID, sessionID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type markAttendanceRequest struct {
	Status string `json:"status" binding:"required"`
	Notes  string `json:"notes"`
}

func (h *Handler) markAttendance(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessionID, ok := parseSessionIDParam(c)
	if !ok {
		return
	}
	studentID, err := uuid.Parse(c.Param("studentId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student id"})
		return
	}
	var req markAttendanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid attendance payload"})
		return
	}
	view, err := h.svc.MarkStudentAttendance(
		c.Request.Context(),
		academyID,
		sessionID,
		studentID,
		domain.AttendanceStatus(strings.ToLower(strings.TrimSpace(req.Status))),
		req.Notes,
		caller,
	)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) startSession(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessionID, ok := parseSessionIDParam(c)
	if !ok {
		return
	}
	view, err := h.svc.StartSession(c.Request.Context(), academyID, sessionID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) completeSession(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessionID, ok := parseSessionIDParam(c)
	if !ok {
		return
	}
	view, err := h.svc.CompleteSession(c.Request.Context(), academyID, sessionID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) cancelSession(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	sessionID, ok := parseSessionIDParam(c)
	if !ok {
		return
	}
	view, err := h.svc.CancelSession(c.Request.Context(), academyID, sessionID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type updateTimezoneRequest struct {
	Timezone string `json:"timezone" binding:"required"`
}

func (h *Handler) updateTimezone(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	var req updateTimezoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timezone payload"})
		return
	}
	tz, err := h.svc.UpdateTimezone(c.Request.Context(), academyID, caller.UserID, req.Timezone)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timezone": tz})
}

func (h *Handler) listMeetingConnections(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	conns, err := h.svc.ListMeetingConnections(c.Request.Context(), academyID, caller)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"connections": conns})
}

func (h *Handler) connectMeetingProvider(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	view, err := h.svc.StartMeetingOAuth(c.Request.Context(), academyID, caller, c.Param("provider"))
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) disconnectMeetingProvider(c *gin.Context) {
	academyID, caller, ok := requireTeachingContext(c)
	if !ok {
		return
	}
	if err := h.svc.DisconnectMeetingProvider(c.Request.Context(), academyID, caller, c.Param("provider")); err != nil {
		handleTeachingError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) handleMeetingCallback(c *gin.Context) {
	if h.centralCallbackHost != "" {
		reqHost := strings.ToLower(c.Request.Host)
		if hostOnly, _, err := net.SplitHostPort(reqHost); err == nil {
			reqHost = hostOnly
		}
		if reqHost != h.centralCallbackHost {
			c.JSON(http.StatusBadRequest, gin.H{"error": domain.ErrInvalidOAuthState.Error()})
			return
		}
	}
	res, err := h.svc.HandleMeetingCallback(
		c.Request.Context(),
		c.Param("provider"),
		c.Query("code"),
		c.Query("state"),
		c.Query("error"),
	)
	if err != nil {
		handleTeachingError(c, err)
		return
	}
	c.Redirect(http.StatusFound, res.RedirectURL)
}

func handleTeachingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidSessionWindow),
		errors.Is(err, domain.ErrInvalidTimezone),
		errors.Is(err, domain.ErrInvalidAttendanceStatus),
		errors.Is(err, domain.ErrInvalidMeetingURL),
		errors.Is(err, domain.ErrInvalidMeetingProvider),
		errors.Is(err, domain.ErrInvalidOAuthState):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrForbiddenScope):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrSessionNotFound),
		errors.Is(err, domain.ErrAttendanceNotFound),
		errors.Is(err, domain.ErrClassGroupNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrTeacherOverlap),
		errors.Is(err, domain.ErrStudentOverlap),
		errors.Is(err, domain.ErrSessionCancelled),
		errors.Is(err, domain.ErrSessionAlreadyClosed),
		errors.Is(err, domain.ErrInvalidSessionTransition),
		errors.Is(err, domain.ErrDuplicateIdempotency),
		errors.Is(err, domain.ErrIdempotencyConflict),
		errors.Is(err, domain.ErrClassGroupInactive),
		errors.Is(err, domain.ErrProviderNotConnected):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrMeetingProviderDisabled):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrMeetingProviderFailed):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "teaching operation failed"})
	}
}
