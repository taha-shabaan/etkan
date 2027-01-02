// Package cloudflare is a blueprint for Cloudflare R2 object storage.
//
// R2 exposes an S3-compatible API; a future implementation can reuse the s3 adapter
// with an R2 endpoint and account-scoped credentials, or call Workers-specific APIs
// for auth and egress rules. This package is intentionally minimal until that work lands.
package cloudflare

import (
	"context"
	"errors"

	"github.com/etkan/server/internal/shared/contracts/storage"
)

// Client is not implemented yet; use provider "s3" (R2-compatible endpoint) or "noop".
type Client struct{}

// New returns the Cloudflare R2 blueprint client.
func New() *Client {
	return &Client{}
}

var _ storage.Client = (*Client)(nil)

// Upload implements storage.Client.
func (*Client) Upload(_ context.Context, _ storage.UploadInput) (storage.UploadResult, error) {
	return storage.UploadResult{}, errors.New("cloudflare R2 storage: not implemented")
}

// PresignUpload implements storage.Client.
func (*Client) PresignUpload(_ context.Context, _ storage.PresignUploadInput) (storage.PresignUploadResult, error) {
	return storage.PresignUploadResult{}, errors.New("cloudflare R2 storage: not implemented")
}

// PresignDownload implements storage.Client.
func (*Client) PresignDownload(_ context.Context, _ storage.PresignDownloadInput) (string, error) {
	return "", errors.New("cloudflare R2 storage: not implemented")
}

// PublicURL implements storage.Client.
func (*Client) PublicURL(_ storage.Purpose, _ string) string {
	return ""
}

// Delete implements storage.Client.
func (*Client) Delete(_ context.Context, _ storage.Purpose, _ string) error {
	return errors.New("cloudflare R2 storage: not implemented")
}

// DeleteByPrefix implements storage.Client.
func (*Client) DeleteByPrefix(_ context.Context, _ storage.Purpose, _ string) error {
	return errors.New("cloudflare R2 storage: not implemented")
}
