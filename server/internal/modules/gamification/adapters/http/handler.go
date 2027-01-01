package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/gamification/app"
	"github.com/etkan/server/internal/modules/gamification/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UseCases interface {
	CreateChallenge(ctx context.Context, academyID uuid.UUID, in app.CreateChallengeInput, caller app.CallerScope) (domain.Challenge, error)
	ListChallenges(ctx context.Context, academyID uuid.UUID, subject string, limit int32, caller app.CallerScope) ([]domain.Challenge, error)
	CompleteChallenge(ctx context.Context, academyID, challengeID uuid.UUID, scorePercent int, caller app.CallerScope) (app.CompletionResult, error)
	AwardSessionAttendanceXP(ctx context.Context, academyID, sessionID, studentID uuid.UUID, caller app.CallerScope) (app.CompletionResult, error)
	GetProfile(ctx context.Context, academyID, targetStudentID uuid.UUID, caller app.CallerScope) (domain.Profile, error)
	UpdatePrivacy(ctx context.Context, academyID, targetStudentID uuid.UUID, optIn bool, displayMode, pseudonym string, caller app.CallerScope) (domain.Profile, error)
	GetLeaderboard(ctx context.Context, academyID uuid.UUID, limit int32) ([]domain.LeaderboardEntry, error)
}

type Handler struct {
	svc           UseCases
	subdomainMW   gin.HandlerFunc
	requireAuthMW gin.HandlerFunc
}

func NewHandler(svc UseCases, subdomainMW, requireAuthMW gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, subdomainMW: subdomainMW, requireAuthMW: requireAuthMW}
}

func (h *Handler) Mount(v1 *gin.RouterGroup) {
	g := v1.Group("/academy/gamification")
	if h.subdomainMW != nil {
		g.Use(h.subdomainMW)
	}
	if h.requireAuthMW != nil {
		g.Use(h.requireAuthMW)
	} else {
		g.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "gamification auth not configured"})
		})
	}

	g.POST("/challenges", h.createChallenge)
	g.GET("/challenges", h.listChallenges)
	g.POST("/challenges/:challengeId/complete", h.completeChallenge)
	g.POST("/attendance/:sessionId/award", h.awardAttendance)
	g.GET("/profile", h.getProfile)
	g.PATCH("/profile/privacy", h.updatePrivacy)
	g.GET("/leaderboard", h.getLeaderboard)
}

func requireGamificationContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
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

func parseOptUUID(raw string) (*uuid.UUID, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil, nil
	}
	id, err := uuid.Parse(t)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

type createChallengeReq struct {
	SubjectCode       string          `json:"subject_code" binding:"required"`
	Template          string          `json:"template" binding:"required"`
	Title             string          `json:"title" binding:"required"`
	ContentPayload    json.RawMessage `json:"content_payload" binding:"required"`
	XPReward          int             `json:"xp_reward"`
	IsPractice        bool            `json:"is_practice"`
	AssignedStudentID string          `json:"assigned_student_id"`
	ClassGroupID      string          `json:"class_group_id"`
}

func (h *Handler) createChallenge(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	var req createChallengeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid challenge payload"})
		return
	}
	assignedID, err := parseOptUUID(req.AssignedStudentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assigned_student_id"})
		return
	}
	groupID, err := parseOptUUID(req.ClassGroupID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_group_id"})
		return
	}
	ch, err := h.svc.CreateChallenge(c.Request.Context(), academyID, app.CreateChallengeInput{
		SubjectCode:       req.SubjectCode,
		Template:          req.Template,
		Title:             req.Title,
		ContentPayload:    req.ContentPayload,
		XPReward:          req.XPReward,
		IsPractice:        req.IsPractice,
		AssignedStudentID: assignedID,
		ClassGroupID:      groupID,
	}, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, ch)
}

func (h *Handler) listChallenges(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	limit := int32(50)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	items, err := h.svc.ListChallenges(c.Request.Context(), academyID, c.Query("subject_code"), limit, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"challenges": items})
}

type completeChallengeReq struct {
	ScorePercent int `json:"score_percent"`
}

func (h *Handler) completeChallenge(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	chID, err := uuid.Parse(c.Param("challengeId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid challenge id"})
		return
	}
	var req completeChallengeReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid completion payload"})
			return
		}
	} else {
		req.ScorePercent = 100
	}
	res, err := h.svc.CompleteChallenge(c.Request.Context(), academyID, chID, req.ScorePercent, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

type awardAttendanceReq struct {
	StudentID string `json:"student_id" binding:"required"`
}

func (h *Handler) awardAttendance(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	sessionID, err := uuid.Parse(c.Param("sessionId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}
	var req awardAttendanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid attendance award payload"})
		return
	}
	studentID, err := uuid.Parse(strings.TrimSpace(req.StudentID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	res, err := h.svc.AwardSessionAttendanceXP(c.Request.Context(), academyID, sessionID, studentID, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) getProfile(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	targetID := caller.UserID
	if raw := strings.TrimSpace(c.Query("student_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		targetID = parsed
	}
	profile, err := h.svc.GetProfile(c.Request.Context(), academyID, targetID, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

type updatePrivacyReq struct {
	StudentID        string `json:"student_id"`
	LeaderboardOptIn bool   `json:"leaderboard_opt_in"`
	DisplayMode      string `json:"display_mode" binding:"required"`
	Pseudonym        string `json:"pseudonym"`
}

func (h *Handler) updatePrivacy(c *gin.Context) {
	academyID, caller, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	var req updatePrivacyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid privacy payload"})
		return
	}
	targetID := caller.UserID
	if raw := strings.TrimSpace(req.StudentID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		targetID = parsed
	}
	profile, err := h.svc.UpdatePrivacy(c.Request.Context(), academyID, targetID, req.LeaderboardOptIn, req.DisplayMode, req.Pseudonym, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

func (h *Handler) getLeaderboard(c *gin.Context) {
	academyID, _, ok := requireGamificationContext(c)
	if !ok {
		return
	}
	limit := int32(20)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = int32(n)
		}
	}
	entries, err := h.svc.GetLeaderboard(c.Request.Context(), academyID, limit)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"leaderboard": entries})
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidTemplate),
		errors.Is(err, domain.ErrInvalidChallengeTitle),
		errors.Is(err, domain.ErrInvalidXPReward),
		errors.Is(err, domain.ErrInvalidScore),
		errors.Is(err, domain.ErrInvalidContentPayload),
		errors.Is(err, domain.ErrInvalidDisplayMode):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrForbiddenGamification):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrChallengeNotFound),
		errors.Is(err, domain.ErrInvalidReference):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gamification operation failed"})
	}
}
