package lifecycle

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/etkan/server/internal/platform/module"
)

const drainTimeout = 15 * time.Second

// WaitForShutdown blocks until SIGINT/SIGTERM or a server error, then gracefully
// drains the HTTP server and stops modules in reverse order. The caller owns
// the database pool lifetime via defer.
func WaitForShutdown(
	logger *slog.Logger,
	server *http.Server,
	registry *module.Registry,
	serverErr <-chan error,
) error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	var shutdownErr error

	select {
	case sig := <-quit:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-serverErr:
		shutdownErr = fmt.Errorf("HTTP server error: %w", err)
		logger.Error("HTTP server failed", "error", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("HTTP server shutdown error", "error", err)
	}

	registry.StopAll(ctx)

	logger.Info("shutdown complete")
	return shutdownErr
}
