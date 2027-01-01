package http

import (
	"errors"
	"net/http"
	"slices"

	"github.com/etkan/server/internal/modules/academy/app"
	"github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) mountRBAC(scoped *gin.RouterGroup) {
	rbac := scoped.Group("/rbac")
	if len(h.authMiddleware) > 0 {
		rbac.Use(h.authMiddleware...)
	}

	rbac.GET("/roles", h.listRoles)
	rbac.POST("/roles", h.createRole)
	rbac.PATCH("/roles/:roleId", h.updateRole)
	rbac.DELETE("/roles/:roleId", h.deleteRole)
	rbac.GET("/members", h.listMembers)
	rbac.PUT("/members/:userId/roles", h.setMemberRoles)
}

func academyIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	val, exists := c.Get(ContextAcademyKey)
	if !exists {
		return uuid.Nil, false
	}
	view, ok := val.(contracts.AcademyView)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(view.ID)
	return id, err == nil
}

func (h *Handler) listRoles(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	roles, err := h.svc.ListRoles(c.Request.Context(), academyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list roles"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"roles":   roles,
		"catalog": h.svc.PermissionCatalog(),
	})
}

type rolePayload struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func (h *Handler) createRole(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	var req rolePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role payload"})
		return
	}

	role, err := h.svc.CreateCustomRole(c.Request.Context(), academyID, app.CreateRoleInput{
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
	})
	if err != nil {
		handleRBACError(c, err)
		return
	}
	c.JSON(http.StatusCreated, role)
}

func (h *Handler) updateRole(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	roleID, err := uuid.Parse(c.Param("roleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role id"})
		return
	}
	var req rolePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role payload"})
		return
	}

	role, err := h.svc.UpdateRole(c.Request.Context(), academyID, roleID, app.UpdateRoleInput{
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
	})
	if err != nil {
		handleRBACError(c, err)
		return
	}
	c.JSON(http.StatusOK, role)
}

func (h *Handler) deleteRole(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	roleID, err := uuid.Parse(c.Param("roleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role id"})
		return
	}
	if err := h.svc.DeleteCustomRole(c.Request.Context(), academyID, roleID); err != nil {
		handleRBACError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listMembers(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	members, err := h.svc.ListMembersWithRoles(c.Request.Context(), academyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list members"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"members": members})
}

type setMemberRolesRequest struct {
	RoleIDs []string `json:"role_ids" binding:"required"`
}

func (h *Handler) setMemberRoles(c *gin.Context) {
	academyID, ok := academyIDFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	userID, err := uuid.Parse(c.Param("userId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	var req setMemberRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role_ids payload"})
		return
	}
	roleIDs := make([]uuid.UUID, 0, len(req.RoleIDs))
	for _, raw := range req.RoleIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role id in role_ids"})
			return
		}
		roleIDs = append(roleIDs, id)
	}

	callerIsOwner := false
	if ac, ok := auth.Get(c.Request.Context()); ok {
		callerIsOwner = slices.Contains(ac.GetRoles(), domain.RoleCodeOwner)
	}

	if err := h.svc.SetMemberRoles(c.Request.Context(), academyID, userID, roleIDs, callerIsOwner); err != nil {
		handleRBACError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "updated"})
}

func handleRBACError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidRoleName),
		errors.Is(err, domain.ErrInvalidPermission),
		errors.Is(err, domain.ErrEmptyMemberRoles):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrBuiltInRoleProtected),
		errors.Is(err, domain.ErrOwnerRoleLocked),
		errors.Is(err, domain.ErrOwnerGrantForbidden),
		errors.Is(err, domain.ErrLastOwnerProtected):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrRoleNotFound),
		errors.Is(err, domain.ErrMemberNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrRoleCodeTaken):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "rbac operation failed"})
	}
}
