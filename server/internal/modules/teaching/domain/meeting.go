package domain

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MeetingProviderManual     = "manual"
	MeetingProviderZoom       = "zoom"
	MeetingProviderGoogleMeet = "google_meet"
	MaxMeetingURLLength       = 2048
)

var (
	ErrInvalidMeetingURL       = errors.New("meeting URL must be an http or https URL with a valid host")
	ErrInvalidMeetingProvider  = errors.New("meeting provider must be zoom or google_meet")
	ErrMeetingProviderDisabled = errors.New("meeting provider is not configured")
	ErrProviderNotConnected    = errors.New("meeting provider is not connected for this teacher")
	ErrMeetingProviderFailed   = errors.New("failed to communicate with meeting provider")
	ErrInvalidOAuthState       = errors.New("invalid or expired oauth state")
)

// ValidateMeetingURL permits an empty string (for auto-generation or no link)
// or a trimmed http/https URL with a non-empty host under MaxMeetingURLLength.
func ValidateMeetingURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > MaxMeetingURLLength {
		return "", ErrInvalidMeetingURL
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", ErrInvalidMeetingURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "https" && scheme != "http") || parsed.Host == "" {
		return "", ErrInvalidMeetingURL
	}
	return trimmed, nil
}

// MeetingConnection stores one teacher's encrypted OAuth credentials for a video provider.
type MeetingConnection struct {
	AcademyID       uuid.UUID
	TeacherID       uuid.UUID
	Provider        string
	AccountEmail    string
	AccessTokenEnc  string
	RefreshTokenEnc string
	ExpiresAt       *time.Time
	ConnectedAt     time.Time
	UpdatedAt       time.Time
}

// OAuthNonce binds a signed OAuth state token to a single server-issued one-time use row.
type OAuthNonce struct {
	Nonce     string
	AcademyID uuid.UUID
	TeacherID uuid.UUID
	Provider  string
	ExpiresAt time.Time
}

// MeetingRepository persists per-teacher OAuth connections and one-time state nonces.
type MeetingRepository interface {
	UpsertMeetingConnection(ctx context.Context, conn MeetingConnection) error
	GetMeetingConnection(ctx context.Context, academyID, teacherID uuid.UUID, provider string) (*MeetingConnection, error)
	ListMeetingConnectionsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]MeetingConnection, error)
	DeleteMeetingConnection(ctx context.Context, academyID, teacherID uuid.UUID, provider string) error
	CreateOAuthNonce(ctx context.Context, nonce OAuthNonce) error
	ConsumeOAuthNonce(ctx context.Context, nonce string, academyID, teacherID uuid.UUID, provider string, now time.Time) (bool, error)
}
