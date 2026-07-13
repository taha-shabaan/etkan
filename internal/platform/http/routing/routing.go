package routing

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	"github.com/etkan/server/internal/platform/database"
	// "github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/platform/module"
	"github.com/etkan/server/internal/shared/contracts/idgen"
	"github.com/etkan/server/internal/shared/i18n"
)

// NewRouter creates the root Gin engine with global middleware.
func NewRouter(
	logger *slog.Logger,
	idGen idgen.Generator,
	corsOrigins []string,
	t i18n.Translator,
) *gin.Engine {

	r := gin.New()

	// Global middleware
	// r.Use(middleware.RequestID(idGen))
	// r.Use(middleware.Locale("en"))
	// r.Use(middleware.CORS(corsOrigins))
	// r.Use(middleware.Logging(logger))
	// r.Use(middleware.Recovery(logger, t))

	return r
}

// MountHealth registers GET /health with DB connectivity check.
func MountHealth(r *gin.Engine, pool *database.Pool) {
	r.GET("/health", func(c *gin.Context) {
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

// MountSwagger registers Swagger UI at /swagger/*
func MountSwagger(r *gin.Engine) {
	r.GET("/swagger/*any", gin.WrapH(httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	)))
}

// MountAPIv1 creates /api/v1 group and registers module routes.
func MountAPIv1(r *gin.Engine, registry *module.Registry) {
	v1 := r.Group("/api/v1")

	// for _, hm := range registry.HTTPModules() {
	// 	hm.RegisterRoutes(v1) // must accept *gin.RouterGroup
	// }

	v1.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"api":     "etkan",
			"version": "v1",
		})
	})
}

func dbStatus(healthy bool) string {
	if healthy {
		return "connected"
	}
	return "disconnected"
}
