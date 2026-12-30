package routing

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	orgcontracts "github.com/etkan/server/internal/modules/organization/contracts"
	orgdomain "github.com/etkan/server/internal/modules/organization/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/platform/module"
	"github.com/etkan/server/internal/shared/contracts/idgen"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/etkan/server/internal/shared/kernel/locale"
)

// adaptHTTP adapts a standard func(http.Handler) http.Handler middleware for Gin.
func adaptHTTP(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		var calledNext bool
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calledNext = true
			c.Request = r
			c.Next()
		})
		mw(next).ServeHTTP(c.Writer, c.Request)
		if !calledNext {
			c.Abort()
		}
	}
}

// NewRouter creates the root Gin engine with all global middleware wired.
func NewRouter(
	logger *slog.Logger,
	idGen idgen.Generator,
	corsOrigins []string,
	t i18n.Translator,
) *gin.Engine {
	r := gin.New()

	// Global middleware (Arabic-first default locale per Etkan spec)
	if idGen != nil {
		r.Use(adaptHTTP(middleware.RequestID(idGen)))
	}
	r.Use(adaptHTTP(middleware.Locale("ar")))
	if len(corsOrigins) > 0 {
		r.Use(adaptHTTP(middleware.CORS(corsOrigins)))
	}
	if logger != nil {
		r.Use(adaptHTTP(middleware.Logging(logger)))
	}
	if logger != nil && t != nil {
		r.Use(adaptHTTP(middleware.Recovery(logger, t)))
	} else {
		r.Use(gin.Recovery())
	}

	return r
}

// MountHealth registers GET /health with DB connectivity check.
func MountHealth(r *gin.Engine, pool *database.Pool) {
	r.GET("/health", func(c *gin.Context) {
		healthy := pool != nil && pool.IsHealthy(c.Request.Context())

		status := "ok"
		httpStatus := http.StatusOK
		if !healthy {
			status = "degraded"
			httpStatus = http.StatusServiceUnavailable
		}

		c.JSON(httpStatus, gin.H{
			"status":   status,
			"database": dbStatus(healthy),
		})
	})
}

// MountSwagger registers Swagger UI at /swagger/*
func MountSwagger(r *gin.Engine) {
	r.GET("/swagger/*any", gin.WrapH(httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	)))
}

// MountAPIv1 creates /api/v1 group and registers module routes.
func MountAPIv1(r *gin.Engine, _ *module.Registry) {
	v1 := r.Group("/api/v1")

	v1.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"api":     "etkan",
			"version": "v1",
			"locale":  locale.GetLocale(c.Request.Context()),
		})
	})
}

type registerAcademyRequest struct {
	Name          string `json:"name" binding:"required"`
	Slug          string `json:"slug" binding:"required"`
	DefaultLocale string `json:"default_locale"`
}

// MountAcademyRoutes wires Academy registration and subdomain-scoped workspace lookup.
func MountAcademyRoutes(r *gin.Engine, orgs orgcontracts.Facade, baseDomain string) {
	v1 := r.Group("/api/v1")

	v1.POST("/academies", func(c *gin.Context) {
		var req registerAcademyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academy payload"})
			return
		}

		view, err := orgs.CreateAcademy(c.Request.Context(), orgcontracts.CreateAcademyInput{
			Name:          req.Name,
			Slug:          req.Slug,
			DefaultLocale: req.DefaultLocale,
		})
		if err != nil {
			switch {
			case errors.Is(err, orgdomain.ErrInvalidName),
				errors.Is(err, orgdomain.ErrInvalidSlug),
				errors.Is(err, orgdomain.ErrReservedSlug),
				errors.Is(err, orgdomain.ErrInvalidLocale):
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			case errors.Is(err, orgdomain.ErrSlugTaken):
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			default:
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create academy"})
			}
			return
		}

		c.JSON(http.StatusCreated, view)
	})

	academy := v1.Group("/academy")
	academy.Use(middleware.ResolveAcademySubdomain(orgs, baseDomain))
	academy.GET("/current", func(c *gin.Context) {
		val, exists := c.Get(middleware.ContextAcademyKey)
		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "academy not found"})
			return
		}
		reqLocale := locale.GetLocale(c.Request.Context())
		view := val.(orgcontracts.OrgView)
		c.JSON(http.StatusOK, gin.H{
			"academy":        view,
			"request_locale": reqLocale,
			"direction":      orgdomain.DirectionForLocale(reqLocale),
		})
	})
}

func dbStatus(healthy bool) string {
	if healthy {
		return "connected"
	}
	return "disconnected"
}
