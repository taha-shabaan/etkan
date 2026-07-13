// Package storage defines the object storage contract for modules and platform.
package storage

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

// Purpose selects which logical bucket / lifecycle policy applies.
type Purpose string

const (
	// PurposeMedia is for public or CDN-served assets: product images, videos, tenant logos, avatars.
	PurposeMedia Purpose = "media"
	// PurposeDocuments is for private files accessed via presigned URLs: invoices, receipts, attachments.
	PurposeDocuments Purpose = "documents"
	// PurposeImports is for short-lived bulk uploads (CSV import jobs, staging files before processing).
	PurposeImports Purpose = "imports"
	// PurposeExports is for generated artifacts (reports, exports) with optional short retention.
	PurposeExports Purpose = "exports"
)

// KeyParams identifies where an object belongs in the tenant hierarchy.
// Implementations derive the object key from these fields.
type KeyParams struct {
	TenantID   uuid.UUID
	EntityType string
	EntityID   uuid.UUID
	Filename   string
}

// UploadInput is a server-side upload (backend streams bytes to storage).
type UploadInput struct {
	Purpose     Purpose
	Key         KeyParams
	Body        io.Reader
	ContentType string
	// Size is the exact byte length when known (>0). If 0, the implementation may omit Content-Length.
	Size int64
}

// UploadResult returns the stored object key and a URL suitable for clients (e.g. public CDN or noop URL).
type UploadResult struct {
	Key string
	URL string
}

// PresignUploadInput requests a time-limited URL for a client-side PUT upload.
type PresignUploadInput struct {
	Purpose     Purpose
	Key         KeyParams
	ContentType string
	// MaxSize is a hint for API validation before issuing the URL; adapters may not enforce it on the object store.
	MaxSize int64
}

// PresignUploadResult holds the presigned PUT URL and resolved object key.
type PresignUploadResult struct {
	URL       string
	Key       string
	ExpiresAt time.Time
}

// PresignDownloadInput requests a time-limited GET URL for a private object.
type PresignDownloadInput struct {
	Purpose Purpose
	Key     string
}

// Client is the platform storage abstraction (S3, MinIO, noop, future R2).
type Client interface {
	Upload(ctx context.Context, input UploadInput) (UploadResult, error)
	PresignUpload(ctx context.Context, input PresignUploadInput) (PresignUploadResult, error)
	PresignDownload(ctx context.Context, input PresignDownloadInput) (string, error)
	PublicURL(purpose Purpose, key string) string
	Delete(ctx context.Context, purpose Purpose, key string) error
	DeleteByPrefix(ctx context.Context, purpose Purpose, prefix string) error
}
