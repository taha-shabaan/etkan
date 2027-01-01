package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/curriculum/app"
	"github.com/etkan/server/internal/modules/curriculum/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UseCases interface {
	ListSubjects(ctx context.Context) ([]domain.Subject, error)
	CreateTrack(ctx context.Context, academyID uuid.UUID, in app.CreateTrackInput, caller app.CallerScope) (domain.Track, error)
	ListTracks(ctx context.Context, academyID uuid.UUID, subjectCode string) ([]domain.Track, error)
	CreateAssignment(ctx context.Context, academyID uuid.UUID, in app.CreateAssignmentInput, caller app.CallerScope) (domain.Assignment, error)
	ListAssignments(ctx context.Context, academyID uuid.UUID, q app.ListQueryInput, caller app.CallerScope) ([]domain.Assignment, error)
	LogProgress(ctx context.Context, academyID uuid.UUID, in app.LogProgressInput, caller app.CallerScope) (domain.ProgressLog, error)
	ListProgressLogs(ctx context.Context, academyID uuid.UUID, q app.ListQueryInput, caller app.CallerScope) ([]domain.ProgressLog, error)
}

type Handler struct {
	svc           UseCases
	subdomainMW   gin.HandlerFunc
	requireAuthMW gin.HandlerFunc
}

func NewHandler(svc UseCases, subdomainMW, requireAuthMW gin.HandlerFunc) *Handler {
	return &Handler{
		svc:           svc,
		subdomainMW:   subdomainMW,
		requireAuthMW: requireAuthMW,
	}
}

func (h *Handler) Mount(v1 *gin.RouterGroup) {
	curr := v1.Group("/academy/curriculum")
	if h.subdomainMW != nil {
		curr.Use(h.subdomainMW)
	}
	if h.requireAuthMW != nil {
		curr.Use(h.requireAuthMW)
	} else {
		curr.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "curriculum auth not configured"})
		})
	}

	curr.GET("/subjects", h.listSubjects)
	curr.POST("/tracks", h.createTrack)
	curr.GET("/tracks", h.listTracks)
	curr.POST("/assignments", h.createAssignment)
	curr.GET("/assignments", h.listAssignments)
	curr.POST("/progress-logs", h.logProgress)
	curr.GET("/progress-logs", h.listProgressLogs)
}

func requireCurrContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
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

func parseOptionalUUID(raw string) (*uuid.UUID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func parseListQuery(c *gin.Context) (app.ListQueryInput, bool) {
	studentID, err := parseOptionalUUID(c.Query("student_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return app.ListQueryInput{}, false
	}
	limit := int32(50)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, convErr := strconv.Atoi(raw); convErr == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	return app.ListQueryInput{
		StudentID:   studentID,
		SubjectCode: c.Query("subject_code"),
		Limit:       limit,
	}, true
}

func (h *Handler) listSubjects(c *gin.Context) {
	if _, _, ok := requireCurrContext(c); !ok {
		return
	}
	subjects, err := h.svc.ListSubjects(c.Request.Context())
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"subjects": subjects})
}

type createTrackReq struct {
	SubjectCode string `json:"subject_code" binding:"required"`
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	TrackKind   string `json:"track_kind"`
}

func (h *Handler) createTrack(c *gin.Context) {
	academyID, caller, ok := requireCurrContext(c)
	if !ok {
		return
	}
	var req createTrackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid track payload"})
		return
	}
	track, err := h.svc.CreateTrack(c.Request.Context(), academyID, app.CreateTrackInput{
		SubjectCode: req.SubjectCode,
		Title:       req.Title,
		Description: req.Description,
		TrackKind:   req.TrackKind,
	}, caller)
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusCreated, track)
}

func (h *Handler) listTracks(c *gin.Context) {
	academyID, _, ok := requireCurrContext(c)
	if !ok {
		return
	}
	tracks, err := h.svc.ListTracks(c.Request.Context(), academyID, c.Query("subject_code"))
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tracks": tracks})
}

type createAssignmentReq struct {
	SubjectCode  string `json:"subject_code" binding:"required"`
	TrackID      string `json:"track_id"`
	ClassGroupID string `json:"class_group_id"`
	StudentID    string `json:"student_id" binding:"required"`
	Title        string `json:"title" binding:"required"`
	Instructions string `json:"instructions"`
	DueAt        string `json:"due_at"`
}

func (h *Handler) createAssignment(c *gin.Context) {
	academyID, caller, ok := requireCurrContext(c)
	if !ok {
		return
	}
	var req createAssignmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assignment payload"})
		return
	}
	studentID, err := uuid.Parse(strings.TrimSpace(req.StudentID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	trackID, err := parseOptionalUUID(req.TrackID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid track_id"})
		return
	}
	classGroupID, err := parseOptionalUUID(req.ClassGroupID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_group_id"})
		return
	}
	var dueAt *time.Time
	if rawDue := strings.TrimSpace(req.DueAt); rawDue != "" {
		parsed, pErr := time.Parse(time.RFC3339, rawDue)
		if pErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid due_at (expected RFC3339)"})
			return
		}
		dueAt = &parsed
	}
	a, err := h.svc.CreateAssignment(c.Request.Context(), academyID, app.CreateAssignmentInput{
		SubjectCode:  req.SubjectCode,
		TrackID:      trackID,
		ClassGroupID: classGroupID,
		StudentID:    studentID,
		Title:        req.Title,
		Instructions: req.Instructions,
		DueAt:        dueAt,
	}, caller)
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusCreated, a)
}

func (h *Handler) listAssignments(c *gin.Context) {
	academyID, caller, ok := requireCurrContext(c)
	if !ok {
		return
	}
	q, ok := parseListQuery(c)
	if !ok {
		return
	}
	items, err := h.svc.ListAssignments(c.Request.Context(), academyID, q, caller)
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"assignments": items})
}

type logProgressReq struct {
	SubjectCode      string          `json:"subject_code" binding:"required"`
	TrackID          string          `json:"track_id"`
	ClassGroupID     string          `json:"class_group_id"`
	SessionID        string          `json:"session_id"`
	AssignmentID     string          `json:"assignment_id"`
	StudentID        string          `json:"student_id" binding:"required"`
	EvaluationRating *int            `json:"evaluation_rating"`
	Notes            string          `json:"notes"`
	VoiceNoteRef     string          `json:"voice_note_ref"`
	LoggedAt         string          `json:"logged_at"`
	Extension        json.RawMessage `json:"extension" binding:"required"`
}

func (h *Handler) logProgress(c *gin.Context) {
	academyID, caller, ok := requireCurrContext(c)
	if !ok {
		return
	}
	var req logProgressReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid progress log payload"})
		return
	}
	studentID, err := uuid.Parse(strings.TrimSpace(req.StudentID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	trackID, err := parseOptionalUUID(req.TrackID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid track_id"})
		return
	}
	classGroupID, err := parseOptionalUUID(req.ClassGroupID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_group_id"})
		return
	}
	sessionID, err := parseOptionalUUID(req.SessionID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session_id"})
		return
	}
	assignmentID, err := parseOptionalUUID(req.AssignmentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assignment_id"})
		return
	}
	var loggedAt *time.Time
	if raw := strings.TrimSpace(req.LoggedAt); raw != "" {
		parsed, pErr := time.Parse(time.RFC3339, raw)
		if pErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid logged_at (expected RFC3339)"})
			return
		}
		loggedAt = &parsed
	}
	entry, err := h.svc.LogProgress(c.Request.Context(), academyID, app.LogProgressInput{
		SubjectCode:      req.SubjectCode,
		TrackID:          trackID,
		ClassGroupID:     classGroupID,
		SessionID:        sessionID,
		AssignmentID:     assignmentID,
		StudentID:        studentID,
		EvaluationRating: req.EvaluationRating,
		Notes:            req.Notes,
		VoiceNoteRef:     req.VoiceNoteRef,
		LoggedAt:         loggedAt,
		Extension:        req.Extension,
	}, caller)
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusCreated, entry)
}

func (h *Handler) listProgressLogs(c *gin.Context) {
	academyID, caller, ok := requireCurrContext(c)
	if !ok {
		return
	}
	q, ok := parseListQuery(c)
	if !ok {
		return
	}
	logs, err := h.svc.ListProgressLogs(c.Request.Context(), academyID, q, caller)
	if err != nil {
		handleCurrError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"progress_logs": logs})
}

func handleCurrError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrUnknownSubject),
		errors.Is(err, domain.ErrInvalidTrackTitle),
		errors.Is(err, domain.ErrInvalidAssignment),
		errors.Is(err, domain.ErrInvalidEvaluation),
		errors.Is(err, domain.ErrInvalidVoiceNoteRef),
		errors.Is(err, domain.ErrInvalidExtensionData),
		errors.Is(err, domain.ErrInvalidQuranRange),
		errors.Is(err, domain.ErrInvalidQuranTrackMode),
		errors.Is(err, domain.ErrInvalidArabicLog),
		errors.Is(err, domain.ErrInvalidSkillScore),
		errors.Is(err, domain.ErrInvalidVocabItem):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrForbiddenCurriculum):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrStudentNotFound),
		errors.Is(err, domain.ErrTrackNotFound),
		errors.Is(err, domain.ErrAssignmentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "curriculum operation failed"})
	}
}
