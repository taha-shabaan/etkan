package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/etkan/server/internal/platform/security/oauthstate"
	"github.com/etkan/server/internal/shared/contracts/meeting"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/google/uuid"
)

const oauthStateTTL = 10 * time.Minute

type MeetingDeps struct {
	Repo            domain.MeetingRepository
	Providers       map[meeting.Provider]meeting.MeetingProvider
	StateCodec      *oauthstate.StateCodec
	Cipher          *oauthstate.Cipher
	CallbackBaseURL string
	BaseDomain      string
	FrontendScheme  string
}

type MeetingConnectionView struct {
	Provider     string     `json:"provider"`
	Configured   bool       `json:"configured"`
	Connected    bool       `json:"connected"`
	AccountEmail string     `json:"account_email,omitempty"`
	ConnectedAt  *time.Time `json:"connected_at,omitempty"`
}

type MeetingConnectView struct {
	Provider    string `json:"provider"`
	AuthURL     string `json:"auth_url"`
	RedirectURI string `json:"redirect_uri"`
}

type MeetingCallbackResult struct {
	RedirectURL string
}

func (s *Service) centralCallbackURI(provider meeting.Provider) string {
	base := strings.TrimSuffix(strings.TrimSpace(s.meetings.CallbackBaseURL), "/")
	if base == "" {
		base = "https://api." + s.frontendBaseDomain()
	}
	return fmt.Sprintf("%s/api/v1/oauth/meetings/%s/callback", base, provider)
}

func (s *Service) frontendBaseDomain() string {
	d := strings.TrimSpace(s.meetings.BaseDomain)
	if d == "" {
		return "etkan.com"
	}
	return d
}

func (s *Service) frontendRedirectURL(slug string, query url.Values) string {
	scheme := strings.TrimSpace(s.meetings.FrontendScheme)
	if scheme == "" {
		scheme = "https"
	}
	u := fmt.Sprintf("%s://%s.%s/teachers", scheme, strings.ToLower(slug), s.frontendBaseDomain())
	if encoded := query.Encode(); encoded != "" {
		return u + "?" + encoded
	}
	return u
}

func canManageOwnMeetings(caller CallerScope) bool {
	return caller.Has(permSessionsConduct) || caller.Has(permGroupsManage)
}

func parseMeetingProvider(raw string) (meeting.Provider, bool) {
	return meeting.ParseProvider(strings.ToLower(strings.TrimSpace(raw)))
}

func sanitizeOAuthError(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "access_denied":
		return "access_denied"
	case "invalid_scope":
		return "invalid_scope"
	case "temporarily_unavailable":
		return "temporarily_unavailable"
	default:
		return "oauth_error"
	}
}

func (s *Service) ListMeetingConnections(ctx context.Context, academyID uuid.UUID, caller CallerScope) ([]MeetingConnectionView, error) {
	if !canManageOwnMeetings(caller) {
		return nil, domain.ErrForbiddenScope
	}
	byProvider := map[string]domain.MeetingConnection{}
	if s.meetings.Repo != nil {
		if err := s.withinTx(ctx, func(txCtx context.Context) error {
			conns, err := s.meetings.Repo.ListMeetingConnectionsByTeacher(txCtx, academyID, caller.UserID)
			if err != nil {
				return err
			}
			for _, c := range conns {
				byProvider[c.Provider] = c
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}

	out := make([]MeetingConnectionView, 0, 2)
	for _, p := range []meeting.Provider{meeting.ProviderZoom, meeting.ProviderGoogleMeet} {
		view := MeetingConnectionView{
			Provider:   string(p),
			Configured: s.isProviderConfigured(p),
		}
		if c, ok := byProvider[string(p)]; ok {
			ts := c.ConnectedAt.UTC()
			view.Connected = true
			view.AccountEmail = c.AccountEmail
			view.ConnectedAt = &ts
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) isProviderConfigured(p meeting.Provider) bool {
	client, ok := s.meetings.Providers[p]
	return ok && client != nil && client.Configured()
}

func (s *Service) encryptTokenSet(tokenSet meeting.TokenSet, fallbackRefreshEnc string) (accessEnc, refreshEnc string, expiresAt *time.Time, err error) {
	accessEnc, err = s.meetings.Cipher.Encrypt(tokenSet.AccessToken)
	if err != nil {
		return "", "", nil, err
	}
	refreshEnc = fallbackRefreshEnc
	if tokenSet.RefreshToken != "" {
		refreshEnc, err = s.meetings.Cipher.Encrypt(tokenSet.RefreshToken)
		if err != nil {
			return "", "", nil, err
		}
	}
	if !tokenSet.ExpiresAt.IsZero() {
		exp := tokenSet.ExpiresAt.UTC()
		expiresAt = &exp
	}
	return accessEnc, refreshEnc, expiresAt, nil
}

func (s *Service) StartMeetingOAuth(ctx context.Context, academyID uuid.UUID, caller CallerScope, rawProvider string) (MeetingConnectView, error) {
	if !canManageOwnMeetings(caller) {
		return MeetingConnectView{}, domain.ErrForbiddenScope
	}
	provider, ok := parseMeetingProvider(rawProvider)
	if !ok {
		return MeetingConnectView{}, domain.ErrInvalidMeetingProvider
	}
	client, ok := s.meetings.Providers[provider]
	if !ok || client == nil || s.meetings.Repo == nil || s.meetings.StateCodec == nil {
		return MeetingConnectView{}, domain.ErrMeetingProviderDisabled
	}

	redirectURI := s.centralCallbackURI(provider)
	if !client.Configured() {
		return MeetingConnectView{}, domain.ErrMeetingProviderDisabled
	}

	academy, err := s.academyFacade.GetByID(ctx, academyID.String())
	if err != nil {
		return MeetingConnectView{}, err
	}

	nonceBytes := make([]byte, 24)
	if _, err := rand.Read(nonceBytes); err != nil {
		return MeetingConnectView{}, err
	}
	nonce := base64.RawURLEncoding.EncodeToString(nonceBytes)
	expiresAt := s.clock.Now().UTC().Add(oauthStateTTL)

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.meetings.Repo.CreateOAuthNonce(txCtx, domain.OAuthNonce{
			Nonce:     nonce,
			AcademyID: academyID,
			TeacherID: caller.UserID,
			Provider:  string(provider),
			ExpiresAt: expiresAt,
		})
	}); err != nil {
		return MeetingConnectView{}, err
	}

	signedState, err := s.meetings.StateCodec.Sign(oauthstate.Payload{
		Nonce:       nonce,
		AcademyID:   academyID,
		AcademySlug: strings.ToLower(academy.Slug),
		TeacherID:   caller.UserID,
		Provider:    string(provider),
		ExpiresAt:   expiresAt.Unix(),
	})
	if err != nil {
		return MeetingConnectView{}, err
	}

	return MeetingConnectView{
		Provider:    string(provider),
		AuthURL:     client.AuthURL(signedState, redirectURI),
		RedirectURI: redirectURI,
	}, nil
}

func (s *Service) HandleMeetingCallback(ctx context.Context, rawProvider, code, rawState, providerErr string) (MeetingCallbackResult, error) {
	provider, ok := parseMeetingProvider(rawProvider)
	if !ok {
		return MeetingCallbackResult{}, domain.ErrInvalidMeetingProvider
	}
	if s.meetings.Repo == nil || s.meetings.StateCodec == nil || s.meetings.Cipher == nil {
		return MeetingCallbackResult{}, domain.ErrMeetingProviderDisabled
	}
	client, ok := s.meetings.Providers[provider]
	if !ok || client == nil {
		return MeetingCallbackResult{}, domain.ErrMeetingProviderDisabled
	}

	now := s.clock.Now().UTC()
	payload, err := s.meetings.StateCodec.Verify(rawState, now)
	if err != nil || payload.Provider != string(provider) {
		return MeetingCallbackResult{}, domain.ErrInvalidOAuthState
	}

	academy, err := s.academyFacade.GetByID(ctx, payload.AcademyID.String())
	if err != nil || !strings.EqualFold(academy.Slug, payload.AcademySlug) {
		return MeetingCallbackResult{}, domain.ErrInvalidOAuthState
	}

	scopedCtx := tenant.WithTenantID(ctx, payload.AcademyID.String())
	consumed := false
	if err := s.withinTx(scopedCtx, func(txCtx context.Context) error {
		var consumeErr error
		consumed, consumeErr = s.meetings.Repo.ConsumeOAuthNonce(
			txCtx,
			payload.Nonce,
			payload.AcademyID,
			payload.TeacherID,
			string(provider),
			now,
		)
		return consumeErr
	}); err != nil {
		return MeetingCallbackResult{}, err
	}
	if !consumed {
		return MeetingCallbackResult{}, domain.ErrInvalidOAuthState
	}

	if strings.TrimSpace(providerErr) != "" {
		return MeetingCallbackResult{
			RedirectURL: s.frontendRedirectURL(academy.Slug, url.Values{"meeting_error": {sanitizeOAuthError(providerErr)}, "provider": {string(provider)}}),
		}, nil
	}
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return MeetingCallbackResult{
			RedirectURL: s.frontendRedirectURL(academy.Slug, url.Values{"meeting_error": {"missing_code"}, "provider": {string(provider)}}),
		}, nil
	}

	tokenSet, err := client.ExchangeCode(ctx, cleanCode, s.centralCallbackURI(provider))
	if err != nil {
		return MeetingCallbackResult{
			RedirectURL: s.frontendRedirectURL(academy.Slug, url.Values{"meeting_error": {"exchange_failed"}, "provider": {string(provider)}}),
		}, nil
	}

	accessEnc, refreshEnc, expiresAt, err := s.encryptTokenSet(tokenSet, "")
	if err != nil {
		return MeetingCallbackResult{}, err
	}

	if err := s.withinTx(scopedCtx, func(txCtx context.Context) error {
		return s.meetings.Repo.UpsertMeetingConnection(txCtx, domain.MeetingConnection{
			AcademyID:       payload.AcademyID,
			TeacherID:       payload.TeacherID,
			Provider:        string(provider),
			AccountEmail:    strings.TrimSpace(tokenSet.AccountEmail),
			AccessTokenEnc:  accessEnc,
			RefreshTokenEnc: refreshEnc,
			ExpiresAt:       expiresAt,
			ConnectedAt:     now,
			UpdatedAt:       now,
		})
	}); err != nil {
		return MeetingCallbackResult{}, err
	}

	return MeetingCallbackResult{
		RedirectURL: s.frontendRedirectURL(academy.Slug, url.Values{"meeting_connected": {string(provider)}}),
	}, nil
}

func (s *Service) DisconnectMeetingProvider(ctx context.Context, academyID uuid.UUID, caller CallerScope, rawProvider string) error {
	if !canManageOwnMeetings(caller) {
		return domain.ErrForbiddenScope
	}
	provider, ok := parseMeetingProvider(rawProvider)
	if !ok {
		return domain.ErrInvalidMeetingProvider
	}
	if s.meetings.Repo == nil {
		return nil
	}
	return s.withinTx(ctx, func(txCtx context.Context) error {
		return s.meetings.Repo.DeleteMeetingConnection(txCtx, academyID, caller.UserID, string(provider))
	})
}

func (s *Service) resolveMeetingForSession(
	ctx context.Context,
	academyID, teacherID uuid.UUID,
	topic string,
	startsAt, endsAt time.Time,
	requestedProvider, manualURL string,
) (meetingURL, resolvedProvider, externalID string, err error) {
	cleanManual, err := domain.ValidateMeetingURL(manualURL)
	if err != nil {
		return "", "", "", err
	}
	if cleanManual != "" {
		return cleanManual, domain.MeetingProviderManual, "", nil
	}

	req := strings.ToLower(strings.TrimSpace(requestedProvider))
	if req == domain.MeetingProviderManual || s.meetings.Repo == nil || s.meetings.Cipher == nil {
		if req != "" && req != "auto" && req != domain.MeetingProviderManual {
			if _, ok := meeting.ParseProvider(req); !ok {
				return "", "", "", domain.ErrInvalidMeetingProvider
			}
			return "", "", "", domain.ErrMeetingProviderDisabled
		}
		return "", domain.MeetingProviderManual, "", nil
	}

	var target meeting.Provider
	explicit := false
	if req != "" && req != "auto" {
		p, ok := parseMeetingProvider(req)
		if !ok {
			return "", "", "", domain.ErrInvalidMeetingProvider
		}
		if !s.isProviderConfigured(p) {
			return "", "", "", domain.ErrMeetingProviderDisabled
		}
		target = p
		explicit = true
	}

	var conn *domain.MeetingConnection
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if explicit {
			var lookupErr error
			conn, lookupErr = s.meetings.Repo.GetMeetingConnection(txCtx, academyID, teacherID, string(target))
			return lookupErr
		}
		conns, listErr := s.meetings.Repo.ListMeetingConnectionsByTeacher(txCtx, academyID, teacherID)
		if listErr != nil {
			return listErr
		}
		for _, pref := range []meeting.Provider{meeting.ProviderZoom, meeting.ProviderGoogleMeet} {
			if !s.isProviderConfigured(pref) {
				continue
			}
			for i := range conns {
				if conns[i].Provider == string(pref) {
					c := conns[i]
					conn = &c
					target = pref
					return nil
				}
			}
		}
		return nil
	}); err != nil {
		if errors.Is(err, domain.ErrProviderNotConnected) && explicit {
			return "", "", "", domain.ErrProviderNotConnected
		}
		return "", "", "", err
	}

	if conn == nil {
		return "", domain.MeetingProviderManual, "", nil
	}

	client, ok := s.meetings.Providers[target]
	if !ok || client == nil || !s.isProviderConfigured(target) {
		if explicit {
			return "", "", "", domain.ErrMeetingProviderDisabled
		}
		return "", domain.MeetingProviderManual, "", nil
	}

	accessToken, err := s.meetings.Cipher.Decrypt(conn.AccessTokenEnc)
	if err != nil {
		return "", "", "", domain.ErrMeetingProviderFailed
	}
	refreshToken := ""
	if conn.RefreshTokenEnc != "" {
		refreshToken, err = s.meetings.Cipher.Decrypt(conn.RefreshTokenEnc)
		if err != nil {
			return "", "", "", domain.ErrMeetingProviderFailed
		}
	}

	now := s.clock.Now().UTC()
	doRefresh := func() error {
		if refreshToken == "" {
			return domain.ErrMeetingProviderFailed
		}
		refreshed, refErr := client.RefreshToken(ctx, refreshToken)
		if refErr != nil {
			if errors.Is(refErr, meeting.ErrProviderNotConfigured) {
				return domain.ErrMeetingProviderDisabled
			}
			return domain.ErrMeetingProviderFailed
		}
		accessToken = refreshed.AccessToken
		if refreshed.RefreshToken != "" {
			refreshToken = refreshed.RefreshToken
		}
		encA, encR, newExp, encErr := s.encryptTokenSet(refreshed, conn.RefreshTokenEnc)
		if encErr != nil {
			return encErr
		}
		updatedConn := *conn
		updatedConn.AccessTokenEnc = encA
		updatedConn.RefreshTokenEnc = encR
		updatedConn.ExpiresAt = newExp
		updatedConn.UpdatedAt = now
		return s.withinTx(ctx, func(txCtx context.Context) error {
			return s.meetings.Repo.UpsertMeetingConnection(txCtx, updatedConn)
		})
	}

	if conn.ExpiresAt != nil && !now.Before(conn.ExpiresAt.Add(-time.Minute)) && refreshToken != "" {
		if err := doRefresh(); err != nil {
			return "", "", "", err
		}
	}

	tz := domain.DefaultTimezone
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		fetched, tzErr := s.repo.GetUserTimezone(txCtx, academyID, teacherID)
		if tzErr != nil {
			return tzErr
		}
		if fetched != "" {
			tz = fetched
		}
		return nil
	}); err != nil {
		return "", "", "", err
	}

	createInput := func() meeting.CreateMeetingInput {
		return meeting.CreateMeetingInput{
			Topic:    topic,
			StartsAt: startsAt.UTC(),
			EndsAt:   endsAt.UTC(),
			Timezone: tz,
			Token: meeting.TokenSet{
				AccessToken:  accessToken,
				RefreshToken: refreshToken,
			},
		}
	}

	result, err := client.CreateMeeting(ctx, createInput())
	if errors.Is(err, meeting.ErrTokenExpired) && refreshToken != "" {
		if refErr := doRefresh(); refErr != nil {
			return "", "", "", refErr
		}
		result, err = client.CreateMeeting(ctx, createInput())
	}
	if err != nil {
		if errors.Is(err, meeting.ErrProviderNotConfigured) {
			return "", "", "", domain.ErrMeetingProviderDisabled
		}
		return "", "", "", domain.ErrMeetingProviderFailed
	}
	cleanURL, err := domain.ValidateMeetingURL(result.MeetingURL)
	if err != nil || cleanURL == "" {
		return "", "", "", domain.ErrMeetingProviderFailed
	}
	return cleanURL, string(target), result.ExternalID, nil
}
