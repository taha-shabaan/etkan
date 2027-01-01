package googlemeet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/etkan/server/internal/shared/contracts/meeting"
	"github.com/google/uuid"
)

const (
	defaultAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultTokenURL = "https://oauth2.googleapis.com/token"
	defaultEventURL = "https://www.googleapis.com/calendar/v3/calendars/primary/events?conferenceDataVersion=1"
	calendarScope   = "https://www.googleapis.com/auth/calendar.events https://www.googleapis.com/auth/userinfo.email"
)

type Client struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

func New(clientID, clientSecret string) *Client {
	return &Client{
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		httpClient:   &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) Name() meeting.Provider {
	return meeting.ProviderGoogleMeet
}

func (c *Client) Configured() bool {
	return c.clientID != "" && c.clientSecret != ""
}

func (c *Client) AuthURL(state, redirectURI string) string {
	if c.clientID == "" || c.clientSecret == "" {
		return ""
	}
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", c.clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", calendarScope)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("state", state)
	return defaultAuthURL + "?" + q.Encode()
}

func (c *Client) ExchangeCode(ctx context.Context, code, redirectURI string) (meeting.TokenSet, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return meeting.TokenSet{}, meeting.ErrProviderNotConfigured
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("redirect_uri", redirectURI)
	return c.postToken(ctx, form)
}

func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (meeting.TokenSet, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return meeting.TokenSet{}, meeting.ErrProviderNotConfigured
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	return c.postToken(ctx, form)
}

func (c *Client) postToken(ctx context.Context, form url.Values) (meeting.TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, defaultTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return meeting.TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return meeting.TokenSet{}, fmt.Errorf("%w: %v", meeting.ErrProviderUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return meeting.TokenSet{}, fmt.Errorf("%w: google token status %d", meeting.ErrProviderUnavailable, resp.StatusCode)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return meeting.TokenSet{}, err
	}
	if payload.AccessToken == "" {
		return meeting.TokenSet{}, meeting.ErrProviderUnavailable
	}
	var expiresAt time.Time
	if payload.ExpiresIn > 0 {
		expiresAt = time.Now().UTC().Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	return meeting.TokenSet{
		AccessToken:  payload.AccessToken,
		RefreshToken: payload.RefreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func (c *Client) CreateMeeting(ctx context.Context, input meeting.CreateMeetingInput) (meeting.MeetingResult, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return meeting.MeetingResult{}, meeting.ErrProviderNotConfigured
	}
	body, err := json.Marshal(map[string]any{
		"summary": input.Topic,
		"start": map[string]string{
			"dateTime": input.StartsAt.UTC().Format(time.RFC3339),
			"timeZone": input.Timezone,
		},
		"end": map[string]string{
			"dateTime": input.EndsAt.UTC().Format(time.RFC3339),
			"timeZone": input.Timezone,
		},
		"conferenceData": map[string]any{
			"createRequest": map[string]any{
				"requestId":             uuid.NewString(),
				"conferenceSolutionKey": map[string]string{"type": "hangoutsMeet"},
			},
		},
	})
	if err != nil {
		return meeting.MeetingResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, defaultEventURL, bytes.NewReader(body))
	if err != nil {
		return meeting.MeetingResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+input.Token.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return meeting.MeetingResult{}, fmt.Errorf("%w: %v", meeting.ErrProviderUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		return meeting.MeetingResult{}, meeting.ErrTokenExpired
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return meeting.MeetingResult{}, fmt.Errorf("%w: google event status %d", meeting.ErrProviderUnavailable, resp.StatusCode)
	}
	var res struct {
		ID          string `json:"id"`
		HangoutLink string `json:"hangoutLink"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return meeting.MeetingResult{}, err
	}
	if res.HangoutLink == "" {
		return meeting.MeetingResult{}, meeting.ErrProviderUnavailable
	}
	return meeting.MeetingResult{
		MeetingURL: res.HangoutLink,
		ExternalID: res.ID,
	}, nil
}
