package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	ScopePlatform = "platform"
	ScopeAcademy  = "academy"

	ContentBookPDF = "book_pdf"
	ContentArticle = "article"

	AudienceAllMembers   = "all_members"
	AudienceTeachersOnly = "teachers_only"

	MaxPDFSizeBytes int64 = 25 * 1024 * 1024 // 25 MiB

	DefaultFreeQuotaBytes    int64 = 50 * 1024 * 1024
	DefaultStarterQuotaBytes int64 = 100 * 1024 * 1024
	DefaultGrowthQuotaBytes  int64 = 1024 * 1024 * 1024
)

var (
	ErrForbiddenLibrary     = errors.New("forbidden: you do not have permission for this library action")
	ErrItemNotFound         = errors.New("library item not found")
	ErrInvalidScope         = errors.New("invalid library scope")
	ErrInvalidContentType   = errors.New("invalid library content type (expected book_pdf or article)")
	ErrInvalidAudience      = errors.New("invalid target audience (expected all_members or teachers_only)")
	ErrInvalidTitle         = errors.New("library item title is required")
	ErrInvalidSubject       = errors.New("subject_code is required")
	ErrEmptyArticleBody     = errors.New("article_body is required for articles")
	ErrInvalidPDFFile       = errors.New("book_pdf requires a non-empty application/pdf file up to 25 MiB")
	ErrStorageQuotaExceeded = errors.New("academy storage quota exceeded")
)

type Item struct {
	ID              uuid.UUID  `json:"id"`
	AcademyID       *uuid.UUID `json:"academy_id,omitempty"`
	Scope           string     `json:"scope"`
	SubjectCode     string     `json:"subject_code"`
	ContentType     string     `json:"content_type"`
	Audience        string     `json:"audience"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	ArticleBody     string     `json:"article_body,omitempty"`
	FileKey         string     `json:"-"`
	FileURL         string     `json:"file_url,omitempty"`
	FileContentType string     `json:"file_content_type,omitempty"`
	FileSizeBytes   int64      `json:"file_size_bytes,omitempty"`
	CreatedBy       *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type StorageUsage struct {
	UsedBytes  int64 `json:"used_bytes"`
	QuotaBytes int64 `json:"quota_bytes"`
}

func NormalizeAudience(raw string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(raw))
	if a == "" {
		return AudienceAllMembers, nil
	}
	if a != AudienceAllMembers && a != AudienceTeachersOnly {
		return "", ErrInvalidAudience
	}
	return a, nil
}

func ValidatePDFUpload(contentType string, sizeBytes int64) error {
	if sizeBytes <= 0 || sizeBytes > MaxPDFSizeBytes {
		return ErrInvalidPDFFile
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if ct != "application/pdf" {
		return ErrInvalidPDFFile
	}
	return nil
}

func CanViewTeachersOnly(roles, permissions []string) bool {
	if slices.Contains(permissions, "library.publish") ||
		slices.Contains(permissions, "sessions.conduct") ||
		slices.Contains(permissions, "groups.manage") ||
		slices.Contains(permissions, "groups.view_all") {
		return true
	}
	for _, r := range roles {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm == "owner" || norm == "manager" || norm == "teacher" {
			return true
		}
	}
	return false
}

func StorageQuotaBytesForPlan(plan string) int64 {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "free", "solo":
		return DefaultFreeQuotaBytes
	case "growth", "pro", "enterprise":
		return DefaultGrowthQuotaBytes
	default:
		return DefaultStarterQuotaBytes
	}
}

type ListFilter struct {
	AcademyID           uuid.UUID
	Scope               string // "", "platform", "academy"
	SubjectCode         string
	ContentType         string
	IncludeTeachersOnly bool
	Limit               int32
}

type UpdateItemPatch struct {
	Title       string
	Description string
	ArticleBody string
	SubjectCode string
	Audience    string
}

type Repository interface {
	CreateItem(ctx context.Context, item *Item) error
	GetItemByID(ctx context.Context, academyID, itemID uuid.UUID) (*Item, error)
	ListItems(ctx context.Context, filter ListFilter) ([]Item, error)
	UpdateAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, patch UpdateItemPatch, updatedAt time.Time) (*Item, error)
	DeleteAcademyItem(ctx context.Context, academyID, itemID uuid.UUID) (*Item, error)
	LockAcademyStorage(ctx context.Context, academyID uuid.UUID) error
	SumAcademyStorageBytes(ctx context.Context, academyID uuid.UUID) (int64, error)
}
