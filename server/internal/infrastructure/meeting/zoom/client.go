package zoom

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/etkan/server/internal/shared/contracts/meeting"
)

const (
	defaultAuthURL = "https://zoom.us/oauth/authorize"
	defaultBaseURL = "https://api.zoom.us/v2"
	defaultTokURL  = "https://zoom.us/oauth/token"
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
	return meeting.ProviderZoom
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
	return c.postToken(ctx, form)
}

func (c *Client) postToken(ctx context.Context, form url.Values) (meeting.TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, defaultTokURL, strings.NewReader(form.Encode()))
	if err != nil {
		return meeting.TokenSet{}, err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(c.clientID + ":" + c.clientSecret))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return meeting.TokenSet{}, fmt.Errorf("%w: %v", meeting.ErrProviderUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return meeting.TokenSet{}, fmt.Errorf("%w: zoom token status %d", meeting.ErrProviderUnavailable, resp.StatusCode)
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
	durMin := int(input.EndsAt.Sub(input.StartsAt).Minutes())
	if durMin <= 0 {
		durMin = 60
	}
	body, err := json.Marshal(map[string]any{
		"topic":      input.Topic,
		"type":       2,
		"start_time": input.StartsAt.UTC().Format(time.RFC3339),
		"duration":   durMin,
		"timezone":   input.Timezone,
	})
	if err != nil {
		return meeting.MeetingResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, defaultBaseURL+"/users/me/meetings", bytes.NewReader(body))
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
		return meeting.MeetingResult{}, fmt.Errorf("%w: zoom meeting status %d", meeting.ErrProviderUnavailable, resp.StatusCode)
	}
	var res struct {
		ID      int64  `json:"id"`
		JoinURL string `json:"join_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return meeting.MeetingResult{}, err
	}
	if res.JoinURL == "" {
		return meeting.MeetingResult{}, meeting.ErrProviderUnavailable
	}
	return meeting.MeetingResult{
		MeetingURL: res.JoinURL,
		ExternalID: fmt.Sprintf("%d", res.ID),
	}, nil
}
