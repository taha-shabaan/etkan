package noop

import (
	"context"

	"github.com/etkan/server/internal/shared/contracts/meeting"
)

// Client is a safe unconfigured MeetingProvider placeholder for local dev without OAuth credentials.
type Client struct {
	provider meeting.Provider
}

func New(provider meeting.Provider) *Client {
	return &Client{provider: provider}
}

func (c *Client) Name() meeting.Provider {
	return c.provider
}

func (c *Client) Configured() bool {
	return false
}

func (c *Client) AuthURL(_, _ string) string {
	return ""
}

func (c *Client) ExchangeCode(_ context.Context, _, _ string) (meeting.TokenSet, error) {
	return meeting.TokenSet{}, meeting.ErrProviderNotConfigured
}

func (c *Client) RefreshToken(_ context.Context, _ string) (meeting.TokenSet, error) {
	return meeting.TokenSet{}, meeting.ErrProviderNotConfigured
}

func (c *Client) CreateMeeting(_ context.Context, _ meeting.CreateMeetingInput) (meeting.MeetingResult, error) {
	return meeting.MeetingResult{}, meeting.ErrProviderNotConfigured
}
