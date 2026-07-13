// Package storage wires object storage providers (S3, noop, future Cloudflare R2).
package storage

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/etkan/server/internal/infrastructure/storage/cloudflare"
	"github.com/etkan/server/internal/infrastructure/storage/noop"
	"github.com/etkan/server/internal/infrastructure/storage/s3"
	"github.com/etkan/server/internal/platform/app/config"
	contracts "github.com/etkan/server/internal/shared/contracts/storage"
)

// NewClient builds a storage.Client from application configuration.
func NewClient(cfg *config.StorageConfig, logger *slog.Logger) (contracts.Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("storage config is nil")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", "noop":
		return noop.New(logger), nil
	case "s3":
		return s3.New(cfg, logger)
	case "cloudflare":
		return cloudflare.New(), nil
	default:
		return nil, fmt.Errorf("unknown storage provider %q", cfg.Provider)
	}
}
