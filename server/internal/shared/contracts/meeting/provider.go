// Package meeting defines the external video meeting provider contract (Zoom, Google Meet).
package meeting

import (
	"context"
	"errors"
	"time"
)

type Provider string

const (
	ProviderZoom       Provider = "zoom"
	ProviderGoogleMeet Provider = "google_meet"
)

var (
	ErrProviderNotConfigured = errors.New("meeting provider is not configured")
	ErrProviderUnavailable   = errors.New("meeting provider request failed")
	ErrTokenExpired          = errors.New("meeting provider access token expired")
)

func ParseProvider(raw string) (Provider, bool) {
	switch Provider(raw) {
	case ProviderZoom:
		return ProviderZoom, true
	case ProviderGoogleMeet:
		return ProviderGoogleMeet, true
	default:
		return "", false
	}
}

type TokenSet struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	AccountEmail string
}

type CreateMeetingInput struct {
	Topic    string
	StartsAt time.Time
	EndsAt   time.Time
	Timezone string
	Token    TokenSet
}

type MeetingResult struct {
	MeetingURL string
	ExternalID string
}

// MeetingProvider abstracts OAuth2 authorization, token refresh, and meeting creation.
// Implementations live under internal/infrastructure/meeting/* and internal/platform/testkit/.
type MeetingProvider interface {
	Name() Provider
	Configured() bool
	AuthURL(state, redirectURI string) string
	ExchangeCode(ctx context.Context, code, redirectURI string) (TokenSet, error)
	RefreshToken(ctx context.Context, refreshToken string) (TokenSet, error)
	CreateMeeting(ctx context.Context, input CreateMeetingInput) (MeetingResult, error)
}
