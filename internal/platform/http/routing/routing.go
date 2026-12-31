// Package routing provides the domain-agnostic Gin engine and global HTTP middleware.
package routing

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/shared/contracts/idgen"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/etkan/server/internal/shared/kernel/locale"
)

// adaptHTTP adapts a standard func(http.Handler) http.Handler middleware for Gin.
func adaptHTTP(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		var calledNext bool
		next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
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
// Routing stays 100% domain-agnostic; Bounded Contexts mount their own HTTP adapters.
func NewRouter(
	logger *slog.Logger,
	idGen idgen.Generator,
	corsOrigins []string,
	t i18n.Translator,
) *gin.Engine {
	r := gin.New()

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

// MountHealth registers GET /health with optional DB connectivity check.
func MountHealth(r *gin.Engine, pool *database.Pool) {
	r.GET("/health", func(c *gin.Context) {
		if pool == nil {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "memory"})
			return
		}
		healthy := pool.IsHealthy(c.Request.Context())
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

// MountSwagger registers Swagger UI at /swagger/*.
func MountSwagger(r *gin.Engine) {
	r.GET("/swagger/*any", gin.WrapH(httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	)))
}

// APIv1 creates and returns the /api/v1 group with a root metadata endpoint.
func APIv1(r *gin.Engine) *gin.RouterGroup {
	v1 := r.Group("/api/v1")
	v1.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"api":     "etkan",
			"version": "v1",
			"locale":  locale.GetLocale(c.Request.Context()),
		})
	})
	return v1
}

func dbStatus(healthy bool) string {
	if healthy {
		return "connected"
	}
	return "disconnected"
}
