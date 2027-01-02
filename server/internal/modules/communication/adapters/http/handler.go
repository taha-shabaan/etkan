package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/communication/adapters/ws"
	"github.com/etkan/server/internal/modules/communication/app"
	"github.com/etkan/server/internal/modules/communication/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/security"
	kTenant "github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type UseCases interface {
	CreateDirectConversation(ctx context.Context, academyID, recipientID uuid.UUID, caller app.CallerScope) (app.ConversationView, error)
	EnsureClassGroupConversation(ctx context.Context, academyID, classGroupID uuid.UUID, caller app.CallerScope) (app.ConversationView, error)
	CreateAnnouncementConversation(ctx context.Context, academyID uuid.UUID, title string, caller app.CallerScope) (app.ConversationView, error)
	ListConversations(ctx context.Context, academyID uuid.UUID, scope string, caller app.CallerScope) ([]app.ConversationView, error)
	ListMessages(ctx context.Context, academyID, conversationID uuid.UUID, limit int32, caller app.CallerScope) ([]app.MessageView, error)
	SendTextMessage(ctx context.Context, academyID, conversationID uuid.UUID, rawBody string, caller app.CallerScope) (app.MessageView, error)
	UploadAttachmentMessage(ctx context.Context, academyID, conversationID uuid.UUID, input app.AttachmentUploadInput, caller app.CallerScope) (app.MessageView, error)
}

type Handler struct {
	svc           UseCases
	hub           *ws.Hub
	academyFacade academycontracts.Facade
	iamReader     iamreader.Reader
	tokenMgr      security.TokenManager
	baseDomain    string
	subdomainMW   gin.HandlerFunc
	requireAuthMW gin.HandlerFunc
	upgrader      websocket.Upgrader
}

func NewHandler(
	svc UseCases,
	hub *ws.Hub,
	academyFacade academycontracts.Facade,
	iamReader iamreader.Reader,
	tokenMgr security.TokenManager,
	baseDomain string,
	allowedOrigins []string,
	subdomainMW, requireAuthMW gin.HandlerFunc,
) *Handler {
	allowAll := slices.Contains(allowedOrigins, "*")
	return &Handler{
		svc:           svc,
		hub:           hub,
		academyFacade: academyFacade,
		iamReader:     iamReader,
		tokenMgr:      tokenMgr,
		baseDomain:    strings.ToLower(strings.TrimSuffix(strings.TrimSpace(baseDomain), ".")),
		subdomainMW:   subdomainMW,
		requireAuthMW: requireAuthMW,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := strings.TrimSpace(r.Header.Get("Origin"))
				if origin == "" {
					return true
				}
				parsed, err := url.Parse(origin)
				if err != nil || parsed.Host == "" {
					return false
				}
				if strings.EqualFold(parsed.Host, r.Host) {
					return true
				}
				if allowAll {
					return true
				}
				clean := strings.TrimSuffix(origin, "/")
				return slices.Contains(allowedOrigins, clean)
			},
		},
	}
}

func (h *Handler) Mount(v1 *gin.RouterGroup) {
	comm := v1.Group("/academy/communication")
	if h.subdomainMW != nil {
		comm.Use(h.subdomainMW)
	}
	if h.requireAuthMW != nil {
		comm.Use(h.requireAuthMW)
	} else {
		comm.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "communication auth not configured"})
		})
	}

	comm.POST("/conversations/direct", h.createDirect)
	comm.POST("/conversations/class-group/:groupId", h.ensureClassGroup)
	comm.POST("/conversations/announcements", h.createAnnouncement)
	comm.GET("/conversations", h.listConversations)
	comm.GET("/conversations/:conversationId/messages", h.listMessages)
	comm.POST("/conversations/:conversationId/messages", h.sendText)
	comm.POST("/conversations/:conversationId/attachments", h.uploadAttachment)
	comm.GET("/ws-ticket", h.issueWSTicket)

	// WebSocket upgrade supports both same-origin cookie/Bearer (subdomainMW + requireAuthMW)
	// and direct cross-origin wss:// upgrades authenticated via short-lived WS ticket.
	v1.GET(
		"/academy/communication/ws",
		h.wsResolveTenantOrTicket(),
		h.wsRequireAuth(),
		h.connectWS,
	)
}

const wsTicketAuthedKey = "ws_ticket_authed"

func (h *Handler) issueWSTicket(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	if h.tokenMgr == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "ws tickets not configured"})
		return
	}
	ac, _ := auth.Get(c.Request.Context())
	ticket, err := h.tokenMgr.IssueWSToken(security.AccessTokenParams{
		UserID:   caller.UserID,
		TenantID: academyID,
		UserType: string(ac.GetUserType()),
		Roles:    caller.Roles,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue ws ticket"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ticket": ticket, "expires_in": 60})
}

func (h *Handler) wsResolveTenantOrTicket() gin.HandlerFunc {
	return func(c *gin.Context) {
		ticket := strings.TrimSpace(c.Query("ticket"))
		if ticket == "" {
			if h.subdomainMW != nil {
				h.subdomainMW(c)
				return
			}
			c.Next()
			return
		}

		if h.tokenMgr == nil || h.academyFacade == nil || h.iamReader == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "ws ticket auth not configured"})
			return
		}
		claims, err := h.tokenMgr.VerifyWSToken(ticket)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired ws ticket"})
			return
		}

		slug := extractSubdomainOrQuery(c.Request.Host, h.baseDomain, c.Query("academy"))
		if slug == "" {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy slug is required"})
			return
		}
		view, err := h.academyFacade.ResolveSlug(c.Request.Context(), slug)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy not found"})
			return
		}
		if view.ID != claims.TenantID.String() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "academy tenant mismatch"})
			return
		}

		authData, err := h.iamReader.LoadUserAuth(c.Request.Context(), claims.TenantID, claims.UserID)
		if err != nil || len(authData.Roles) == 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}

		ac := auth.Context{
			UserID:        claims.UserID,
			TenantID:      claims.TenantID,
			Roles:         authData.Roles,
			Permissions:   authData.Permissions,
			UserType:      auth.UserType(claims.UserType),
			EmailVerified: claims.EmailVerified,
		}
		ctx := auth.Set(c.Request.Context(), ac)
		ctx = kTenant.WithTenantID(ctx, claims.TenantID.String())
		c.Request = c.Request.WithContext(ctx)
		c.Set("academy", view)
		c.Set(wsTicketAuthedKey, true)
		c.Next()
	}
}

func (h *Handler) wsRequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := c.Get(wsTicketAuthedKey); ok {
			c.Next()
			return
		}
		if h.requireAuthMW != nil {
			h.requireAuthMW(c)
			return
		}
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "communication auth not configured"})
	}
}

func extractSubdomainOrQuery(hostHeader, baseDomain, querySlug string) string {
	h := hostHeader
	if stripped, _, err := net.SplitHostPort(hostHeader); err == nil {
		h = stripped
	}
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	for _, suffix := range []string{"." + baseDomain, ".localhost"} {
		if suffix == "." {
			continue
		}
		if strings.HasSuffix(h, suffix) {
			sub := strings.TrimSuffix(h, suffix)
			if sub != "" && !strings.Contains(sub, ".") {
				return sub
			}
		}
	}
	return strings.ToLower(strings.TrimSpace(querySlug))
}

func requireCommContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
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

func parseUUIDParam(c *gin.Context, param, label string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(param))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + label})
		return uuid.Nil, false
	}
	return id, true
}

type createDirectRequest struct {
	RecipientUserID string `json:"recipient_user_id" binding:"required"`
}

func (h *Handler) createDirect(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	var req createDirectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid direct conversation payload"})
		return
	}
	recipientID, err := uuid.Parse(strings.TrimSpace(req.RecipientUserID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recipient_user_id"})
		return
	}
	view, err := h.svc.CreateDirectConversation(c.Request.Context(), academyID, recipientID, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) ensureClassGroup(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	groupID, ok := parseUUIDParam(c, "groupId", "class group id")
	if !ok {
		return
	}
	view, err := h.svc.EnsureClassGroupConversation(c.Request.Context(), academyID, groupID, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type createAnnouncementRequest struct {
	Title string `json:"title" binding:"required"`
}

func (h *Handler) createAnnouncement(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	var req createAnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid announcement payload"})
		return
	}
	view, err := h.svc.CreateAnnouncementConversation(c.Request.Context(), academyID, req.Title, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) listConversations(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	convs, err := h.svc.ListConversations(c.Request.Context(), academyID, c.Query("scope"), caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"conversations": convs})
}

func (h *Handler) listMessages(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	convID, ok := parseUUIDParam(c, "conversationId", "conversation id")
	if !ok {
		return
	}
	limit := int32(100)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	msgs, err := h.svc.ListMessages(c.Request.Context(), academyID, convID, limit, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": msgs})
}

type sendTextRequest struct {
	Body string `json:"body" binding:"required"`
}

func (h *Handler) sendText(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	convID, ok := parseUUIDParam(c, "conversationId", "conversation id")
	if !ok {
		return
	}
	var req sendTextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid message payload"})
		return
	}
	view, err := h.svc.SendTextMessage(c.Request.Context(), academyID, convID, req.Body, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) uploadAttachment(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	convID, ok := parseUUIDParam(c, "conversationId", "conversation id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, domain.MaxAttachmentBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required"})
		return
	}
	if fileHeader.Size > domain.MaxAttachmentBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": domain.ErrAttachmentTooLarge.Error()})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unable to read uploaded file"})
		return
	}
	defer func() { _ = file.Close() }()

	kind := domain.MessageType(strings.ToLower(strings.TrimSpace(c.PostForm("message_type"))))
	if kind == "" {
		kind = domain.MessageTypeFile
	}
	contentType := strings.TrimSpace(fileHeader.Header.Get("Content-Type"))
	if ctOverride := strings.TrimSpace(c.PostForm("content_type")); ctOverride != "" {
		contentType = ctOverride
	}
	durationSec := 0
	if rawDur := strings.TrimSpace(c.PostForm("duration_seconds")); rawDur != "" {
		if n, parseErr := strconv.Atoi(rawDur); parseErr == nil {
			durationSec = n
		}
	}

	view, err := h.svc.UploadAttachmentMessage(c.Request.Context(), academyID, convID, app.AttachmentUploadInput{
		MessageType:     kind,
		Filename:        fileHeader.Filename,
		ContentType:     contentType,
		SizeBytes:       fileHeader.Size,
		DurationSeconds: durationSec,
		Body:            c.PostForm("body"),
		Reader:          file,
	}, caller)
	if err != nil {
		handleCommError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handler) connectWS(c *gin.Context) {
	academyID, caller, ok := requireCommContext(c)
	if !ok {
		return
	}
	if h.hub == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "realtime hub not configured"})
		return
	}
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	h.hub.Register(academyID, caller.UserID, conn)
}

func handleCommError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrSelfDirectMessage),
		errors.Is(err, domain.ErrEmptyMessage),
		errors.Is(err, domain.ErrMessageTooLong),
		errors.Is(err, domain.ErrUnsupportedAttachmentType),
		errors.Is(err, domain.ErrAttachmentTooLarge),
		errors.Is(err, domain.ErrInvalidConversationKind),
		errors.Is(err, domain.ErrInvalidTitle):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrStudentToStudentDMForbidden),
		errors.Is(err, domain.ErrForbiddenConversation),
		errors.Is(err, domain.ErrObserverReadOnly),
		errors.Is(err, domain.ErrAnnouncementReadOnly):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrConversationNotFound),
		errors.Is(err, domain.ErrRecipientNotInAcademy):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "communication operation failed"})
	}
}
