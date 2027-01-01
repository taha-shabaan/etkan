package http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/etkan/server/internal/modules/academy/app"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) mountRoster(scoped *gin.RouterGroup) {
	roster := scoped.Group("")
	if h.requireAuthMW != nil {
		roster.Use(h.requireAuthMW)
	} else {
		roster.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "roster authentication is not configured"})
		})
	}

	roster.POST("/class-groups", h.createClassGroup)
	roster.GET("/class-groups", h.listClassGroups)
	roster.GET("/class-groups/:groupId", h.getClassGroup)
	roster.POST("/class-groups/:groupId/students", h.enrollStudent)
	roster.GET("/class-groups/:groupId/students", h.listClassGroupStudents)
	roster.POST("/class-groups/:groupId/reassign", h.reassignClassGroup)
	roster.GET("/class-groups/:groupId/reassignments", h.listClassGroupReassignments)

	roster.GET("/teachers", h.listTeachers)
	roster.POST("/teachers/:teacherId/deactivate", h.deactivateTeacher)

	roster.GET("/students", h.listStudents)
	roster.GET("/students/:studentId", h.getStudent)
}

func requireRosterContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return uuid.Nil, app.CallerScope{}, false
	}
	caller, ok := callerFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return uuid.Nil, app.CallerScope{}, false
	}
	return academyID, caller, true
}

func parseUUIDParam(c *gin.Context, name, errMsg string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": errMsg})
		return uuid.Nil, false
	}
	return id, true
}

func callerFromContext(c *gin.Context) (app.CallerScope, bool) {
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		return app.CallerScope{}, false
	}
	return app.CallerScope{
		UserID:      ac.GetUserID(),
		Roles:       ac.GetRoles(),
		Permissions: ac.GetPermissions(),
	}, true
}

type createClassGroupRequest struct {
	Name        string `json:"name" binding:"required"`
	SubjectCode string `json:"subject_code"`
	TeacherID   string `json:"teacher_id" binding:"required"`
	MaxStudents int    `json:"max_students" binding:"required"`
}

func (h *Handler) createClassGroup(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	var req createClassGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class group payload"})
		return
	}
	teacherID, err := uuid.Parse(strings.TrimSpace(req.TeacherID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher_id"})
		return
	}

	view, err := h.svc.CreateClassGroup(c.Request.Context(), academyID, caller, app.CreateClassGroupInput{
		Name:        req.Name,
		SubjectCode: req.SubjectCode,
		TeacherID:   teacherID,
		MaxStudents: req.MaxStudents,
	})
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) listClassGroups(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	var filterTeacherID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("teacher_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher_id filter"})
			return
		}
		filterTeacherID = &parsed
	}

	groups, err := h.svc.ListClassGroups(c.Request.Context(), academyID, caller, filterTeacherID)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"class_groups": groups})
}

func (h *Handler) getClassGroup(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "invalid group id")
	if !ok {
		return
	}

	view, err := h.svc.GetClassGroup(c.Request.Context(), academyID, groupID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type enrollStudentRequest struct {
	StudentID string `json:"student_id" binding:"required"`
}

func (h *Handler) enrollStudent(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "invalid group id")
	if !ok {
		return
	}
	var req enrollStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid enrollment payload"})
		return
	}
	studentID, err := uuid.Parse(strings.TrimSpace(req.StudentID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}

	if err := h.svc.EnrollStudentInClassGroup(c.Request.Context(), academyID, groupID, studentID, caller); err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "enrolled"})
}

func (h *Handler) listClassGroupStudents(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "invalid group id")
	if !ok {
		return
	}

	ids, err := h.svc.ListClassGroupStudentIDs(c.Request.Context(), academyID, groupID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"student_ids": ids})
}

type reassignClassGroupRequest struct {
	NewTeacherID string `json:"new_teacher_id" binding:"required"`
	Reason       string `json:"reason"`
}

func (h *Handler) reassignClassGroup(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "invalid group id")
	if !ok {
		return
	}
	var req reassignClassGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid reassignment payload"})
		return
	}
	newTeacherID, err := uuid.Parse(strings.TrimSpace(req.NewTeacherID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid new_teacher_id"})
		return
	}

	res, err := h.svc.ReassignClassGroup(c.Request.Context(), academyID, groupID, newTeacherID, req.Reason, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) listClassGroupReassignments(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "invalid group id")
	if !ok {
		return
	}

	records, err := h.svc.ListClassGroupReassignments(c.Request.Context(), academyID, groupID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reassignments": records})
}

func (h *Handler) listTeachers(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}

	teachers, err := h.svc.ListTeachers(c.Request.Context(), academyID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"teachers": teachers})
}

func (h *Handler) deactivateTeacher(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	teacherID, ok := parseUUIDParam(c, "teacherId", "invalid teacher id")
	if !ok {
		return
	}

	res, err := h.svc.DeactivateTeacher(c.Request.Context(), academyID, teacherID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) listStudents(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}

	students, err := h.svc.ListStudents(c.Request.Context(), academyID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"students": students})
}

func (h *Handler) getStudent(c *gin.Context) {
	academyID, caller, ok := requireRosterContext(c)
	if !ok {
		return
	}
	studentID, ok := parseUUIDParam(c, "studentId", "invalid student id")
	if !ok {
		return
	}

	view, err := h.svc.GetStudent(c.Request.Context(), academyID, studentID, caller)
	if err != nil {
		handleRosterError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func handleRosterError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidClassGroupName),
		errors.Is(err, domain.ErrInvalidTeacherID),
		errors.Is(err, domain.ErrInvalidStudentID),
		errors.Is(err, domain.ErrInvalidMaxStudents),
		errors.Is(err, domain.ErrTargetTeacherInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrForbiddenScope),
		errors.Is(err, domain.ErrOwnerGrantForbidden),
		errors.Is(err, domain.ErrLastOwnerProtected):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrClassGroupNotFound),
		errors.Is(err, domain.ErrTeacherNotFound),
		errors.Is(err, domain.ErrStudentNotFound),
		errors.Is(err, domain.ErrMemberNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrClassGroupArchived),
		errors.Is(err, domain.ErrClassGroupFull),
		errors.Is(err, domain.ErrSameTeacher):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "roster operation failed"})
	}
}
