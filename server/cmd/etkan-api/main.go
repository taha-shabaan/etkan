package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	"github.com/etkan/server/internal/infrastructure/meeting/googlemeet"
	meetingnoop "github.com/etkan/server/internal/infrastructure/meeting/noop"
	"github.com/etkan/server/internal/infrastructure/meeting/zoom"
	storagefactory "github.com/etkan/server/internal/infrastructure/storage"
	"github.com/etkan/server/internal/platform/app/config"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/shared/contracts/meeting"
	"github.com/etkan/server/migrations"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	runCtx, stopRun := context.WithCancel(context.Background())
	defer stopRun()

	logger := initLogger(cfg.App.LogLevel)

	var dbPool *database.Pool
	if strings.TrimSpace(cfg.Database.URL) != "" {
		if cfg.App.AutoMigrate {
			if err := runEmbeddedMigrations(runCtx, cfg.Database.URL, logger); err != nil {
				return fmt.Errorf("auto-migrate: %w", err)
			}
		}
		pool, err := database.NewPool(runCtx, &cfg.Database, false)
		if err != nil {
			return fmt.Errorf("connect database: %w", err)
		}
		defer pool.Close()
		dbPool = pool
	}

	storageClient, err := storagefactory.NewClient(&cfg.Storage, logger)
	if err != nil {
		return fmt.Errorf("init object storage: %w", err)
	}

	var redisClient *redis.Client
	if strings.TrimSpace(cfg.Redis.URL) != "" {
		if opts, err := redis.ParseURL(cfg.Redis.URL); err == nil {
			opts.PoolSize = cfg.Redis.PoolSize
			rc := redis.NewClient(opts)
			pingCtx, cancel := context.WithTimeout(runCtx, 2*time.Second)
			if err := rc.Ping(pingCtx).Err(); err == nil {
				redisClient = rc
				defer func() { _ = redisClient.Close() }()
			} else {
				_ = rc.Close()
				logger.Warn("redis unreachable at startup; continuing without redis", "url", cfg.Redis.URL, "error", err)
			}
			cancel()
		}
	}

	meetingProviders := map[meeting.Provider]meeting.MeetingProvider{
		meeting.ProviderZoom:       meetingnoop.New(meeting.ProviderZoom),
		meeting.ProviderGoogleMeet: meetingnoop.New(meeting.ProviderGoogleMeet),
	}
	if strings.TrimSpace(cfg.Meeting.ZoomClientID) != "" && strings.TrimSpace(cfg.Meeting.ZoomClientSecret) != "" {
		meetingProviders[meeting.ProviderZoom] = zoom.New(cfg.Meeting.ZoomClientID, cfg.Meeting.ZoomClientSecret)
	}
	if strings.TrimSpace(cfg.Meeting.GoogleClientID) != "" && strings.TrimSpace(cfg.Meeting.GoogleClientSecret) != "" {
		meetingProviders[meeting.ProviderGoogleMeet] = googlemeet.New(cfg.Meeting.GoogleClientID, cfg.Meeting.GoogleClientSecret)
	}

	callbackBase := strings.TrimSpace(cfg.Meeting.OAuthCallbackBaseURL)
	if callbackBase == "" {
		callbackBase = cfg.PublicOrigin()
	}

	application, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:           cfg.App.BaseDomain,
			CookieDomain:         cfg.Auth.CookieDomain,
			TrustedProxySecret:   cfg.Server.TrustedProxySecret,
			CORSOrigins:          cfg.Server.CORSOrigins,
			JWTSecret:            cfg.JWT.Secret,
			OAuthCallbackBaseURL: callbackBase,
			OAuthStateSecret:     cfg.Meeting.OAuthStateSecret,
			OAuthTokenEncryptKey: cfg.Meeting.TokenEncryptionKey,
			OAuthFrontendScheme:  cfg.Meeting.FrontendRedirectScheme,
		},
		etkanapp.ExternalPorts{
			Logger:           logger,
			DB:               dbPool,
			Redis:            redisClient,
			Storage:          storageClient,
			MeetingProviders: meetingProviders,
		},
	)
	if err != nil {
		return err
	}
	defer application.Close()

	// Run in-process Transactional Outbox dispatcher loop until shutdown.
	go application.Dispatcher.Run(runCtx, 500*time.Millisecond, 50)

	server := &http.Server{
		Addr:         cfg.Addr(),
		Handler:      application.Router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "addr", server.Addr, "base_domain", cfg.App.BaseDomain)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	return waitForShutdown(logger, server, serverErr, stopRun)
}

func waitForShutdown(
	logger *slog.Logger,
	server *http.Server,
	serverErr <-chan error,
	stopWorkers context.CancelFunc,
) error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-serverErr:
		stopWorkers()
		return err
	}

	stopWorkers()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}

func initLogger(levelStr string) *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(strings.TrimSpace(levelStr)) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

func runEmbeddedMigrations(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	migCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(migCtx); err != nil {
		return err
	}
	goose.SetBaseFS(migrations.FS)
	defer goose.SetBaseFS(nil)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	logger.Info("running embedded database migrations")
	return goose.UpContext(migCtx, db, ".")
}
