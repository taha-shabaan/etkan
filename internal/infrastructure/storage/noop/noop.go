// Package noop implements storage.Client for tests and development (no network I/O).
package noop

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/etkan/server/internal/infrastructure/storage/keygen"
	"github.com/etkan/server/internal/shared/contracts/storage"
)

// Client logs operations and returns synthetic URLs.
type Client struct {
	logger *slog.Logger
}

// New returns a noop storage client.
func New(logger *slog.Logger) *Client {
	return &Client{logger: logger.With("component", "storage.noop")}
}

var _ storage.Client = (*Client)(nil)

func noopKey(purpose storage.Purpose, objectKey string) string {
	return fmt.Sprintf("https://noop-storage/%s/%s", strings.TrimSpace(string(purpose)), strings.TrimLeft(objectKey, "/"))
}

// Upload implements storage.Client.
func (c *Client) Upload(ctx context.Context, input storage.UploadInput) (storage.UploadResult, error) {
	if err := keygen.ValidateKeyParams(input.Key); err != nil {
		return storage.UploadResult{}, err
	}
	objectKey := keygen.ObjectKey("noop", input.Key)
	c.logger.InfoContext(ctx, "storage (noop): upload",
		"purpose", input.Purpose,
		"content_type_len", len(input.ContentType),
		"size", input.Size,
		"key_len", len(objectKey),
	)
	return storage.UploadResult{Key: objectKey, URL: noopKey(input.Purpose, objectKey)}, nil
}

// PresignUpload implements storage.Client.
func (c *Client) PresignUpload(ctx context.Context, input storage.PresignUploadInput) (storage.PresignUploadResult, error) {
	if err := keygen.ValidateKeyParams(input.Key); err != nil {
		return storage.PresignUploadResult{}, err
	}
	objectKey := keygen.ObjectKey("noop", input.Key)
	c.logger.InfoContext(ctx, "storage (noop): presign upload",
		"purpose", input.Purpose,
		"content_type_len", len(input.ContentType),
		"key_len", len(objectKey),
	)
	return storage.PresignUploadResult{
		URL:       noopKey(input.Purpose, objectKey) + "?method=PUT",
		Key:       objectKey,
		ExpiresAt: time.Now().Add(15 * time.Minute),
	}, nil
}

// PresignDownload implements storage.Client.
func (c *Client) PresignDownload(ctx context.Context, input storage.PresignDownloadInput) (string, error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return "", fmt.Errorf("storage noop: key is required")
	}
	c.logger.InfoContext(ctx, "storage (noop): presign download", "purpose", input.Purpose, "key_len", len(key))
	return noopKey(input.Purpose, key) + "?method=GET", nil
}

// PublicURL implements storage.Client.
func (c *Client) PublicURL(purpose storage.Purpose, key string) string {
	return noopKey(purpose, key)
}

// Delete implements storage.Client.
func (c *Client) Delete(ctx context.Context, purpose storage.Purpose, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("storage noop: key is required")
	}
	c.logger.InfoContext(ctx, "storage (noop): delete", "purpose", purpose, "key_len", len(key))
	return nil
}

// DeleteByPrefix implements storage.Client.
func (c *Client) DeleteByPrefix(ctx context.Context, purpose storage.Purpose, prefix string) error {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return fmt.Errorf("storage noop: prefix is required")
	}
	c.logger.InfoContext(ctx, "storage (noop): delete by prefix", "purpose", purpose, "prefix_len", len(prefix))
	return nil
}
