// Package http provides the Gin HTTP adapter owned by the Identity Bounded Context.
package http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/identity/app"
	"github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/modules/identity/domain"
	"github.com/etkan/server/internal/platform/http/cookies"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const refreshCookiePath = "/api/v1/academy/identity/auth"

// UseCases defines Identity commands & queries invoked by this HTTP adapter.
type UseCases interface {
	SignupAcademyOwner(ctx context.Context, input app.SignupAcademyOwnerInput) (app.AcademySignupResult, error)
	SelfRegister(ctx context.Context, input app.SelfRegisterInput) (app.AuthResult, error)
	CreateInvitation(ctx context.Context, input app.CreateInvitationInput) (app.InvitationResult, error)
	ListInvitations(ctx context.Context, academyID uuid.UUID) ([]app.InvitationView, error)
	RevokeInvitation(ctx context.Context, academyID, invitationID uuid.UUID) error
	JoinByInvitation(ctx context.Context, input app.JoinByInvitationInput) (app.AuthResult, error)
	LoginAdult(ctx context.Context, academyID uuid.UUID, rawEmail, rawPassword string) (app.AuthResult, error)
	RefreshSession(ctx context.Context, academyID uuid.UUID, rawRefreshToken string) (app.AuthResult, error)
	LogoutSession(ctx context.Context, academyID uuid.UUID, rawRefreshToken string) error
	GetUserByID(ctx context.Context, userID uuid.UUID) (contracts.UserView, error)
	CreateChildProfile(ctx context.Context, input app.CreateChildProfileInput) (contracts.UserView, error)
	SignInChildWithPIN(ctx context.Context, academyID uuid.UUID, rawUsername, rawPIN string) (app.AuthResult, error)
	ListGuardianChildren(ctx context.Context, academyID, guardianID uuid.UUID) ([]contracts.UserView, error)
	SwitchToChildProfile(ctx context.Context, academyID, guardianID, childID uuid.UUID) (app.AuthResult, error)
	UpdateAccountSettings(ctx context.Context, userID uuid.UUID, userType, firstName, lastName string) error
}

// Handler exposes Academy-scoped invitations, multi-Academy join, Guardians, and Child Profiles endpoints.
type Handler struct {
	svc           UseCases
	subdomainMW   gin.HandlerFunc
	requireAuthMW gin.HandlerFunc
	cookieDomain  string
}

func NewHandler(svc UseCases, subdomainMW, requireAuthMW gin.HandlerFunc) *Handler {
	return &Handler{
		svc:           svc,
		subdomainMW:   subdomainMW,
		requireAuthMW: requireAuthMW,
	}
}

// SetCookieDomain sets an optional parent cookie domain (e.g. ".etkan.com") for cross-subdomain auth.
func (h *Handler) SetCookieDomain(domain string) {
	h.cookieDomain = strings.TrimSpace(domain)
}

// Mount attaches Identity routes under /api/v1/academy/identity and root signup under /api/v1/academies/signup.
func (h *Handler) Mount(v1 *gin.RouterGroup) {
	v1.POST("/academies/signup", h.signupAcademyOwner)

	scoped := v1.Group("/academy/identity")
	if h.subdomainMW != nil {
		scoped.Use(h.subdomainMW)
	}

	// Public Academy-scoped onboarding, self-registration, adult login, refresh/logout & Child PIN sign-in
	scoped.POST("/register", h.selfRegister)
	scoped.POST("/join/:code", h.joinByInvitation)
	scoped.POST("/auth/login", h.loginAdult)
	scoped.POST("/auth/refresh", h.refreshSession)
	scoped.POST("/auth/logout", h.logoutSession)
	scoped.POST("/auth/child-pin", h.signInChildPIN)

	// Authenticated routes
	authed := scoped.Group("")
	if h.requireAuthMW != nil {
		authed.Use(h.requireAuthMW)
	}

	authed.GET("/me", h.me)
	authed.GET("/invitations", h.listInvitations)
	authed.POST("/invitations", h.createInvitation)
	authed.POST("/invitations/:invitationId/revoke", h.revokeInvitation)
	authed.POST("/children", h.createChildProfile)
	authed.GET("/guardian/children", h.listGuardianChildren)
	authed.POST("/guardian/switch-child/:childId", h.switchToChild)
	authed.PATCH("/account/settings", h.updateAccountSettings)
}

func isSecureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func (h *Handler) writeSessionCookies(c *gin.Context, res app.AuthResult) {
	secure := isSecureRequest(c)
	cookies.SetRefreshToken(c.Writer, res.AccessToken, cookies.RefreshCookieConfig{
		Name:     middleware.AccessTokenCookieName,
		MaxAge:   app.AccessTokenTTL,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Domain:   h.cookieDomain,
		Path:     "/",
	})
	if res.RefreshToken != "" {
		cookies.SetRefreshToken(c.Writer, res.RefreshToken, cookies.RefreshCookieConfig{
			Name:     middleware.RefreshTokenCookieName,
			MaxAge:   app.RefreshTokenTTL,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
			Domain:   h.cookieDomain,
			Path:     refreshCookiePath,
		})
	}
}

func (h *Handler) clearSessionCookies(c *gin.Context) {
	secure := isSecureRequest(c)
	cookies.ClearRefreshToken(c.Writer, cookies.RefreshCookieConfig{
		Name:     middleware.AccessTokenCookieName,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Domain:   h.cookieDomain,
		Path:     "/",
	})
	cookies.ClearRefreshToken(c.Writer, cookies.RefreshCookieConfig{
		Name:     middleware.RefreshTokenCookieName,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Domain:   h.cookieDomain,
		Path:     refreshCookiePath,
	})
}

type signupAcademyOwnerRequest struct {
	AcademyName   string `json:"academy_name" binding:"required"`
	AcademySlug   string `json:"academy_slug" binding:"required"`
	DefaultLocale string `json:"default_locale"`
	FirstName     string `json:"first_name" binding:"required"`
	LastName      string `json:"last_name" binding:"required"`
	Email         string `json:"email" binding:"required"`
	Password      string `json:"password" binding:"required"`
}

func (h *Handler) signupAcademyOwner(c *gin.Context) {
	var req signupAcademyOwnerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academy signup payload"})
		return
	}
	res, err := h.svc.SignupAcademyOwner(c.Request.Context(), app.SignupAcademyOwnerInput{
		AcademyName:   req.AcademyName,
		AcademySlug:   req.AcademySlug,
		DefaultLocale: req.DefaultLocale,
		FirstName:     req.FirstName,
		LastName:      req.LastName,
		Email:         req.Email,
		Password:      req.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, academycontracts.ErrAcademySlugTaken):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, academycontracts.ErrInvalidAcademy):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			handleIdentityError(c, err)
		}
		return
	}
	h.writeSessionCookies(c, res.Auth)
	c.JSON(http.StatusCreated, res)
}

type selfRegisterRequest struct {
	RoleCode  string `json:"role_code" binding:"required"`
	Email     string `json:"email" binding:"required"`
	Password  string `json:"password" binding:"required"`
	FirstName string `json:"first_name" binding:"required"`
	LastName  string `json:"last_name" binding:"required"`
}

func (h *Handler) selfRegister(c *gin.Context) {
	academyView, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	var req selfRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid registration payload"})
		return
	}
	res, err := h.svc.SelfRegister(c.Request.Context(), app.SelfRegisterInput{
		AcademyID:             academyID,
		AllowSelfRegistration: academyView.AllowSelfRegistration,
		RoleCode:              req.RoleCode,
		Email:                 req.Email,
		Password:              req.Password,
		FirstName:             req.FirstName,
		LastName:              req.LastName,
	})
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) listInvitations(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !slices.Contains(ac.GetRoles(), "owner") && !ac.HasPermission("students.invite") && !ac.HasPermission("teachers.manage") && !ac.HasPermission("roles.manage") {
		c.JSON(http.StatusForbidden, gin.H{"error": "permission denied"})
		return
	}
	items, err := h.svc.ListInvitations(c.Request.Context(), academyID)
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"invitations": items})
}

func (h *Handler) revokeInvitation(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if !slices.Contains(ac.GetRoles(), "owner") && !ac.HasPermission("students.invite") && !ac.HasPermission("teachers.manage") && !ac.HasPermission("roles.manage") {
		c.JSON(http.StatusForbidden, gin.H{"error": "permission denied"})
		return
	}
	invID, err := uuid.Parse(c.Param("invitationId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invitation id"})
		return
	}
	if err := h.svc.RevokeInvitation(c.Request.Context(), academyID, invID); err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "revoked"})
}

type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) loginAdult(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid login payload"})
		return
	}
	res, err := h.svc.LoginAdult(c.Request.Context(), academyID, req.Email, req.Password)
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusOK, res)
}

func (h *Handler) refreshSession(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	rawRefresh, err := cookies.ReadRefreshToken(c.Request, middleware.RefreshTokenCookieName)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": domain.ErrInvalidCredentials.Error()})
		return
	}
	res, err := h.svc.RefreshSession(c.Request.Context(), academyID, rawRefresh)
	if err != nil {
		h.clearSessionCookies(c)
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusOK, res)
}

func (h *Handler) logoutSession(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if ok {
		if rawRefresh, err := cookies.ReadRefreshToken(c.Request, middleware.RefreshTokenCookieName); err == nil {
			_ = h.svc.LogoutSession(c.Request.Context(), academyID, rawRefresh)
		}
	}
	h.clearSessionCookies(c)
	c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
}

func (h *Handler) me(c *gin.Context) {
	acView, _, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	user, err := h.svc.GetUserByID(c.Request.Context(), ac.GetUserID())
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user":        user,
		"user_type":   ac.GetUserType(),
		"roles":       ac.GetRoles(),
		"permissions": ac.GetPermissions(),
		"academy":     acView,
	})
}

func academyFromContext(c *gin.Context) (academycontracts.AcademyView, uuid.UUID, bool) {
	val, exists := c.Get("academy")
	if !exists {
		return academycontracts.AcademyView{}, uuid.Nil, false
	}
	view, ok := val.(academycontracts.AcademyView)
	if !ok {
		return academycontracts.AcademyView{}, uuid.Nil, false
	}
	id, err := uuid.Parse(view.ID)
	return view, id, err == nil
}

type createInvitationRequest struct {
	RoleCode       string `json:"role_code" binding:"required"`
	InvitedEmail   string `json:"invited_email"`
	MaxUses        int    `json:"max_uses"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

func (h *Handler) createInvitation(c *gin.Context) {
	acView, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req createInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invitation payload"})
		return
	}

	// Prevent privilege escalation: enforce role-specific invitation permissions.
	roleCode := strings.ToLower(strings.TrimSpace(req.RoleCode))
	switch roleCode {
	case "owner":
		c.JSON(http.StatusForbidden, gin.H{"error": "cannot issue invitation for academy owner role"})
		return
	case "teacher":
		if !ac.HasPermission("teachers.manage") {
			c.JSON(http.StatusForbidden, gin.H{"error": "missing teachers.manage permission"})
			return
		}
	case "student", "guardian":
		if !ac.HasPermission("students.invite") {
			c.JSON(http.StatusForbidden, gin.H{"error": "missing students.invite permission"})
			return
		}
	default:
		if !ac.HasPermission("roles.manage") {
			c.JSON(http.StatusForbidden, gin.H{"error": "missing roles.manage permission for staff/custom role invitation"})
			return
		}
	}

	var ttl time.Duration
	if req.ExpiresInHours > 0 {
		ttl = time.Duration(req.ExpiresInHours) * time.Hour
	}

	res, err := h.svc.CreateInvitation(c.Request.Context(), app.CreateInvitationInput{
		AcademyID:    academyID,
		AcademyHost:  acView.Subdomain,
		CreatedBy:    ac.GetUserID(),
		RoleCode:     roleCode,
		InvitedEmail: req.InvitedEmail,
		MaxUses:      req.MaxUses,
		ExpiresIn:    ttl,
	})
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

type joinRequest struct {
	Email     string `json:"email" binding:"required"`
	Password  string `json:"password" binding:"required"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

func (h *Handler) joinByInvitation(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	var req joinRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid join payload"})
		return
	}
	res, err := h.svc.JoinByInvitation(c.Request.Context(), app.JoinByInvitationInput{
		AcademyID: academyID,
		Code:      c.Param("code"),
		Email:     req.Email,
		Password:  req.Password,
		FirstName: req.FirstName,
		LastName:  req.LastName,
	})
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusCreated, res)
}

type childPINRequest struct {
	Username string `json:"username" binding:"required"`
	PIN      string `json:"pin" binding:"required"`
}

func (h *Handler) signInChildPIN(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	var req childPINRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid child sign-in payload"})
		return
	}
	res, err := h.svc.SignInChildWithPIN(c.Request.Context(), academyID, req.Username, req.PIN)
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusOK, res)
}

type createChildRequest struct {
	GuardianUserID string `json:"guardian_user_id"`
	FirstName      string `json:"first_name" binding:"required"`
	LastName       string `json:"last_name" binding:"required"`
	Username       string `json:"username" binding:"required"`
	PIN            string `json:"pin" binding:"required"`
	Relationship   string `json:"relationship"`
}

func (h *Handler) createChildProfile(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if string(ac.GetUserType()) == domain.UserTypeChildProfile {
		c.JSON(http.StatusForbidden, gin.H{"error": domain.ErrChildSettingsForbidden.Error()})
		return
	}

	var req createChildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid child profile payload"})
		return
	}

	guardianID := ac.GetUserID()
	if req.GuardianUserID != "" && req.GuardianUserID != ac.GetUserID().String() {
		if !ac.HasPermission("students.invite") {
			c.JSON(http.StatusForbidden, gin.H{"error": "missing students.invite permission to create child for another guardian"})
			return
		}
		parsed, err := uuid.Parse(req.GuardianUserID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid guardian_user_id"})
			return
		}
		guardianID = parsed
	} else if !slices.Contains(ac.GetRoles(), "guardian") && !ac.HasPermission("students.invite") {
		c.JSON(http.StatusForbidden, gin.H{"error": "only guardians or authorized managers can create child profiles"})
		return
	}

	child, err := h.svc.CreateChildProfile(c.Request.Context(), app.CreateChildProfileInput{
		AcademyID:    academyID,
		GuardianID:   guardianID,
		FirstName:    req.FirstName,
		LastName:     req.LastName,
		Username:     req.Username,
		PIN:          req.PIN,
		Relationship: req.Relationship,
	})
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusCreated, child)
}

func (h *Handler) listGuardianChildren(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if string(ac.GetUserType()) == domain.UserTypeChildProfile {
		c.JSON(http.StatusForbidden, gin.H{"error": domain.ErrChildSettingsForbidden.Error()})
		return
	}

	children, err := h.svc.ListGuardianChildren(c.Request.Context(), academyID, ac.GetUserID())
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"children": children})
}

func (h *Handler) switchToChild(c *gin.Context) {
	_, academyID, ok := academyFromContext(c)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
		return
	}
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if string(ac.GetUserType()) == domain.UserTypeChildProfile {
		c.JSON(http.StatusForbidden, gin.H{"error": domain.ErrChildSettingsForbidden.Error()})
		return
	}

	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid child id"})
		return
	}
	res, err := h.svc.SwitchToChildProfile(c.Request.Context(), academyID, ac.GetUserID(), childID)
	if err != nil {
		handleIdentityError(c, err)
		return
	}
	h.writeSessionCookies(c, res)
	c.JSON(http.StatusOK, res)
}

type updateAccountRequest struct {
	FirstName string `json:"first_name" binding:"required"`
	LastName  string `json:"last_name" binding:"required"`
}

func (h *Handler) updateAccountSettings(c *gin.Context) {
	ac, ok := auth.Get(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req updateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account settings payload"})
		return
	}
	if err := h.svc.UpdateAccountSettings(c.Request.Context(), ac.GetUserID(), string(ac.GetUserType()), req.FirstName, req.LastName); err != nil {
		handleIdentityError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "updated"})
}

func handleIdentityError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidEmail),
		errors.Is(err, domain.ErrWeakPassword),
		errors.Is(err, domain.ErrInvalidName),
		errors.Is(err, domain.ErrInvalidInvitationRole),
		errors.Is(err, domain.ErrInvalidSelfRegistrationRole),
		errors.Is(err, domain.ErrInvalidChildUsername),
		errors.Is(err, domain.ErrInvalidChildPIN),
		errors.Is(err, domain.ErrInvitationExpired),
		errors.Is(err, domain.ErrInvitationRevoked),
		errors.Is(err, domain.ErrInvitationExhausted),
		errors.Is(err, domain.ErrInvitationEmailMismatch):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrChildSettingsForbidden),
		errors.Is(err, domain.ErrAccountDisabled),
		errors.Is(err, domain.ErrSelfRegistrationDisabled),
		errors.Is(err, domain.ErrGuardianNotLinked),
		errors.Is(err, domain.ErrInvitationAcademyMismatch):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrInvitationNotFound),
		errors.Is(err, domain.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrChildUsernameTaken):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "identity operation failed"})
	}
}
