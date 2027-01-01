package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/library/app"
	"github.com/etkan/server/internal/modules/library/domain"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UseCases interface {
	ListItems(ctx context.Context, academyID uuid.UUID, q app.ListQueryInput, caller app.CallerScope) ([]domain.Item, error)
	GetItem(ctx context.Context, academyID, itemID uuid.UUID, caller app.CallerScope) (domain.Item, error)
	PublishArticle(ctx context.Context, academyID uuid.UUID, in app.PublishArticleInput, caller app.CallerScope) (domain.Item, error)
	UploadBookPDF(ctx context.Context, academyID uuid.UUID, in app.UploadBookPDFInput, caller app.CallerScope) (domain.Item, error)
	UpdateAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, in app.UpdateItemInput, caller app.CallerScope) (domain.Item, error)
	DeleteAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, caller app.CallerScope) error
	GetStorageUsage(ctx context.Context, academyID uuid.UUID, caller app.CallerScope) (domain.StorageUsage, error)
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
	lib := v1.Group("/academy/library")
	if h.subdomainMW != nil {
		lib.Use(h.subdomainMW)
	}
	if h.requireAuthMW != nil {
		lib.Use(h.requireAuthMW)
	} else {
		lib.Use(func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "library auth not configured"})
		})
	}

	lib.GET("/items", h.listItems)
	lib.GET("/items/:itemId", h.getItem)
	lib.POST("/articles", h.publishArticle)
	lib.POST("/books", h.uploadBookPDF)
	lib.PATCH("/items/:itemId", h.updateItem)
	lib.DELETE("/items/:itemId", h.deleteItem)
	lib.GET("/storage-usage", h.storageUsage)
}

func requireLibraryContext(c *gin.Context) (uuid.UUID, app.CallerScope, bool) {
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
		AcademyPlan: view.Plan,
	}, true
}

func (h *Handler) listItems(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	limit := int32(50)
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	items, err := h.svc.ListItems(c.Request.Context(), academyID, app.ListQueryInput{
		Scope:       c.Query("scope"),
		SubjectCode: c.Query("subject_code"),
		ContentType: c.Query("content_type"),
		Limit:       limit,
	}, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *Handler) getItem(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}
	item, err := h.svc.GetItem(c.Request.Context(), academyID, itemID, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

type publishArticleReq struct {
	SubjectCode string `json:"subject_code" binding:"required"`
	Audience    string `json:"audience"`
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	ArticleBody string `json:"article_body" binding:"required"`
}

func (h *Handler) publishArticle(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	if !caller.CanPublish() {
		handleError(c, domain.ErrForbiddenLibrary)
		return
	}
	var req publishArticleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid article payload"})
		return
	}
	item, err := h.svc.PublishArticle(c.Request.Context(), academyID, app.PublishArticleInput{
		SubjectCode: req.SubjectCode,
		Audience:    req.Audience,
		Title:       req.Title,
		Description: req.Description,
		ArticleBody: req.ArticleBody,
	}, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *Handler) uploadBookPDF(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	if !caller.CanPublish() {
		handleError(c, domain.ErrForbiddenLibrary)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, domain.MaxPDFSizeBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required"})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unable to read uploaded file"})
		return
	}
	defer func() { _ = file.Close() }()

	var magic [5]byte
	n, readErr := io.ReadFull(file, magic[:])
	if readErr != nil || n < 5 || !bytes.Equal(magic[:], []byte("%PDF-")) {
		handleError(c, domain.ErrInvalidPDFFile)
		return
	}
	ct := strings.TrimSpace(fileHeader.Header.Get("Content-Type"))
	item, err := h.svc.UploadBookPDF(c.Request.Context(), academyID, app.UploadBookPDFInput{
		SubjectCode: c.PostForm("subject_code"),
		Audience:    c.PostForm("audience"),
		Title:       c.PostForm("title"),
		Description: c.PostForm("description"),
		Filename:    fileHeader.Filename,
		ContentType: ct,
		SizeBytes:   fileHeader.Size,
		Reader:      io.MultiReader(bytes.NewReader(magic[:n]), file),
	}, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

type updateItemReq struct {
	SubjectCode string `json:"subject_code" binding:"required"`
	Audience    string `json:"audience"`
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	ArticleBody string `json:"article_body"`
}

func (h *Handler) updateItem(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	if !caller.CanPublish() {
		handleError(c, domain.ErrForbiddenLibrary)
		return
	}
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}
	var req updateItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid update payload"})
		return
	}
	item, err := h.svc.UpdateAcademyItem(c.Request.Context(), academyID, itemID, app.UpdateItemInput{
		SubjectCode: req.SubjectCode,
		Audience:    req.Audience,
		Title:       req.Title,
		Description: req.Description,
		ArticleBody: req.ArticleBody,
	}, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *Handler) deleteItem(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}
	if err := h.svc.DeleteAcademyItem(c.Request.Context(), academyID, itemID, caller); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) storageUsage(c *gin.Context) {
	academyID, caller, ok := requireLibraryContext(c)
	if !ok {
		return
	}
	usage, err := h.svc.GetStorageUsage(c.Request.Context(), academyID, caller)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, usage)
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidScope),
		errors.Is(err, domain.ErrInvalidContentType),
		errors.Is(err, domain.ErrInvalidAudience),
		errors.Is(err, domain.ErrInvalidTitle),
		errors.Is(err, domain.ErrInvalidSubject),
		errors.Is(err, domain.ErrEmptyArticleBody),
		errors.Is(err, domain.ErrInvalidPDFFile):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrStorageQuotaExceeded):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrForbiddenLibrary):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrItemNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "library operation failed"})
	}
}
