package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/etkan/server/internal/modules/auth"
	"github.com/etkan/server/internal/modules/organization"
	orgmemory "github.com/etkan/server/internal/modules/organization/adapters/memory"
	"github.com/etkan/server/internal/modules/payment"
	"github.com/etkan/server/internal/modules/scheduling"
	schedulingcontracts "github.com/etkan/server/internal/modules/scheduling/contracts"
	"github.com/etkan/server/internal/platform/http/routing"
	"github.com/etkan/server/internal/platform/idgen"
	sharedconfig "github.com/etkan/server/internal/shared/config"
	"github.com/etkan/server/internal/shared/i18n"
	sharedmiddleware "github.com/etkan/server/internal/shared/middleware"
	"github.com/gin-gonic/gin"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()

	cfg, err := sharedconfig.Load()
	if err != nil {
		return err
	}

	logger := initLogger(cfg)
	logger.Info("starting etkan api",
		"env", cfg.App.Env,
		"addr", ":"+cfg.App.Port,
	)

	translator, err := i18n.NewEmbeddedTranslator()
	if err != nil {
		return err
	}

	authModule := auth.NewModule()
	orgModule := organization.NewModule(orgmemory.NewRepository())
	schedulingModule := scheduling.NewModule(nil)
	_ = payment.NewModule(nil)

	router := routing.NewRouter(logger, idgen.NewUUIDGenerator(logger), []string{"*"}, translator)
	routing.MountAPIv1(router, nil)
	routing.MountAcademyRoutes(router, orgModule.Facade(), "etkan.com")

	api := router.Group("/api/v1")
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	api.POST("/auth/login", func(c *gin.Context) {
		tokenPair, err := authModule.Login(c.Request.Context(), "demo@example.com", "password")
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"token": tokenPair})
	})
	api.POST("/bookings", sharedmiddleware.Auth(authModule.Facade()), func(c *gin.Context) {
		view, err := schedulingModule.Facade().CreateBooking(c.Request.Context(), schedulingcontracts.CreateBookingInput{
			OrgID:     "demo-org",
			TeacherID: "teacher-1",
			StudentID: "student-1",
			StartsAt:  time.Now().Add(30 * time.Minute),
			EndsAt:    time.Now().Add(60 * time.Minute),
			IdemKey:   "demo",
		})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, view)
	})

	server := &http.Server{
		Addr:         ":" + cfg.App.Port,
		Handler:      router,
		ReadTimeout:  cfg.App.ReadTimeout,
		WriteTimeout: cfg.App.WriteTimeout,
		IdleTimeout:  cfg.App.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	shutdownErr := waitForShutdown(logger, server, serverErr)
	if shutdownErr != nil {
		return shutdownErr
	}

	_ = ctx
	return nil
}

func waitForShutdown(logger *slog.Logger, server *http.Server, serverErr <-chan error) error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-serverErr:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}

func initLogger(cfg *sharedconfig.Config) *slog.Logger {
	level := slog.LevelInfo
	switch cfg.App.Env {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(handler)
}
