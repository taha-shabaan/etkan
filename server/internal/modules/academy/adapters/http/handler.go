// Package http provides the Gin HTTP adapter owned by the Academy Bounded Context.
package http

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/etkan/server/internal/modules/academy/app"
	"github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/etkan/server/internal/shared/kernel/locale"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	HeaderAcademySlug = "X-Academy-Slug"
	ContextAcademyKey = "academy"
)

// UseCases defines the Academy application commands & queries invoked by this HTTP adapter.
type UseCases interface {
	RegisterAcademy(ctx context.Context, input app.RegisterAcademyInput) (contracts.AcademyView, error)
	ResolveSlug(ctx context.Context, slug string) (contracts.AcademyView, error)
	UpdateSelfRegistration(ctx context.Context, academyID uuid.UUID, allowed bool) (contracts.AcademyView, error)
	PermissionCatalog() []domain.PermissionDef
	ListRoles(ctx context.Context, academyID uuid.UUID) ([]app.RoleView, error)
	CreateCustomRole(ctx context.Context, academyID uuid.UUID, input app.CreateRoleInput) (app.RoleView, error)
	UpdateRole(ctx context.Context, academyID, roleID uuid.UUID, input app.UpdateRoleInput) (app.RoleView, error)
	DeleteCustomRole(ctx context.Context, academyID, roleID uuid.UUID) error
	SetMemberRoles(ctx context.Context, academyID, userID uuid.UUID, roleIDs []uuid.UUID, callerIsOwner bool) error
	ListMembersWithRoles(ctx context.Context, academyID uuid.UUID) ([]app.MemberRoleView, error)
	CreateClassGroup(ctx context.Context, academyID uuid.UUID, caller app.CallerScope, input app.CreateClassGroupInput) (app.ClassGroupView, error)
	ListClassGroups(ctx context.Context, academyID uuid.UUID, caller app.CallerScope, filterTeacherID *uuid.UUID) ([]app.ClassGroupView, error)
	GetClassGroup(ctx context.Context, academyID, groupID uuid.UUID, caller app.CallerScope) (app.ClassGroupView, error)
	EnrollStudentInClassGroup(ctx context.Context, academyID, groupID, studentID uuid.UUID, caller app.CallerScope) error
	ListClassGroupStudentIDs(ctx context.Context, academyID, groupID uuid.UUID, caller app.CallerScope) ([]string, error)
	ReassignClassGroup(ctx context.Context, academyID, groupID, newTeacherID uuid.UUID, reason string, caller app.CallerScope) (app.ReassignClassGroupResult, error)
	ListClassGroupReassignments(ctx context.Context, academyID, groupID uuid.UUID, caller app.CallerScope) ([]app.ClassGroupReassignmentView, error)
	ListTeachers(ctx context.Context, academyID uuid.UUID, caller app.CallerScope) ([]app.TeacherView, error)
	DeactivateTeacher(ctx context.Context, academyID, teacherID uuid.UUID, caller app.CallerScope) (app.DeactivateTeacherResult, error)
	ListStudents(ctx context.Context, academyID uuid.UUID, caller app.CallerScope) ([]app.StudentView, error)
	GetStudent(ctx context.Context, academyID, studentID uuid.UUID, caller app.CallerScope) (app.StudentView, error)
}

// Handler exposes Academy registration, subdomain resolution, RBAC, and roster isolation endpoints.
type Handler struct {
	svc                UseCases
	baseDomain         string
	trustedProxySecret string
	authMiddleware     []gin.HandlerFunc
	requireAuthMW      gin.HandlerFunc
}

func NewHandler(svc UseCases, baseDomain string, authMiddleware ...gin.HandlerFunc) *Handler {
	return &Handler{
		svc:            svc,
		baseDomain:     baseDomain,
		authMiddleware: authMiddleware,
	}
}

// SetTrustedProxySecret allows a verified same-origin BFF proxy (e.g. Next.js on Vercel)
// to forward the resolved tenant via X-Academy-Slug when PaaS edge routing restricts Host overrides.
func (h *Handler) SetTrustedProxySecret(secret string) {
	h.trustedProxySecret = strings.TrimSpace(secret)
}

// SetRequireAuth configures the authentication middleware used by fine-grained roster routes.
func (h *Handler) SetRequireAuth(mw gin.HandlerFunc) {
	h.requireAuthMW = mw
}

// Mount attaches Academy routes directly under /api/v1.
func (h *Handler) Mount(v1 *gin.RouterGroup) {
	v1.POST("/academies", h.registerAcademy)

	scoped := v1.Group("/academy")
	scoped.Use(h.ResolveSubdomain())
	scoped.GET("/current", h.currentAcademy)

	if h.requireAuthMW != nil {
		settings := scoped.Group("/settings")
		settings.Use(h.requireAuthMW)
		settings.PATCH("/registration", h.updateRegistrationSettings)
	}

	h.mountRBAC(scoped)
	h.mountRoster(scoped)
}

type updateRegistrationSettingsRequest struct {
	AllowSelfRegistration bool `json:"allow_self_registration"`
}

func (h *Handler) updateRegistrationSettings(c *gin.Context) {
	val, exists := c.Get(ContextAcademyKey)
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	view := val.(contracts.AcademyView)
	academyID, err := uuid.Parse(view.ID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !slices.Contains(ac.GetRoles(), "owner") && !ac.HasPermission("roles.manage") && !ac.HasPermission("students.invite") {
		c.JSON(http.StatusForbidden, gin.H{"error": "permission denied"})
		return
	}
	var req updateRegistrationSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid registration settings payload"})
		return
	}
	updated, err := h.svc.UpdateSelfRegistration(c.Request.Context(), academyID, req.AllowSelfRegistration)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update registration settings"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

type registerAcademyRequest struct {
	Name          string `json:"name" binding:"required"`
	Slug          string `json:"slug" binding:"required"`
	DefaultLocale string `json:"default_locale"`
}

func (h *Handler) registerAcademy(c *gin.Context) {
	var req registerAcademyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academy payload"})
		return
	}

	view, err := h.svc.RegisterAcademy(c.Request.Context(), app.RegisterAcademyInput{
		Name:          req.Name,
		Slug:          req.Slug,
		DefaultLocale: req.DefaultLocale,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidName),
			errors.Is(err, domain.ErrInvalidSlug),
			errors.Is(err, domain.ErrReservedSlug),
			errors.Is(err, domain.ErrInvalidLocale):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrSlugTaken):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create academy"})
		}
		return
	}

	c.JSON(http.StatusCreated, view)
}

func (h *Handler) currentAcademy(c *gin.Context) {
	val, exists := c.Get(ContextAcademyKey)
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	reqLocale := locale.GetLocale(c.Request.Context())
	view := val.(contracts.AcademyView)
	c.JSON(http.StatusOK, gin.H{
		"academy":        view,
		"request_locale": reqLocale,
		"direction":      domain.DirectionForLocale(reqLocale),
	})
}

// ResolveSubdomain enforces ADR-0003 subdomain tenancy (`{slug}.etkan.com` / `{slug}.localhost`)
// and accepts X-Academy-Slug when authenticated by X-Proxy-Secret from a trusted BFF proxy.
func (h *Handler) ResolveSubdomain() gin.HandlerFunc {
	return func(c *gin.Context) {
		slug, ok := ExtractSubdomain(c.Request.Host, h.baseDomain)
		headerSlug := strings.ToLower(strings.TrimSpace(c.GetHeader(HeaderAcademySlug)))
		if !ok && h.trustedProxySecret != "" && headerSlug != "" {
			providedSecret := c.GetHeader("X-Proxy-Secret")
			if subtle.ConstantTimeCompare([]byte(providedSecret), []byte(h.trustedProxySecret)) == 1 {
				if validSlug, err := domain.NewSlug(headerSlug); err == nil {
					slug = validSlug.String()
					ok = true
				}
			}
		}
		if !ok {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy subdomain not found"})
			return
		}

		if headerSlug != "" && headerSlug != slug {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "academy tenant mismatch"})
			return
		}

		view, err := h.svc.ResolveSlug(c.Request.Context(), slug)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy not found"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve academy"})
			return
		}

		ctx := tenant.WithTenantID(c.Request.Context(), view.ID)
		if !locale.IsExplicit(ctx) && view.DefaultLocale != "" {
			ctx = locale.WithLocale(ctx, view.DefaultLocale)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Set(ContextAcademyKey, view)
		c.Next()
	}
}

// ExtractSubdomain extracts the single-label Academy slug from Host.
func ExtractSubdomain(host, baseDomain string) (string, bool) {
	h := host
	if stripped, _, err := net.SplitHostPort(host); err == nil {
		h = stripped
	}
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(baseDomain), "."))

	for _, suffix := range []string{"." + base, ".localhost"} {
		if suffix == "." {
			continue
		}
		if strings.HasSuffix(h, suffix) {
			sub := strings.TrimSuffix(h, suffix)
			if sub == "" || strings.Contains(sub, ".") {
				return "", false
			}
			return sub, true
		}
	}
	return "", false
}
