package testkit

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/etkan/server/internal/shared/contracts/meeting"
)

// FakeMeetingProvider implements meeting.ProviderClient for deterministic integration tests.
type FakeMeetingProvider struct {
	mu           sync.Mutex
	provider     meeting.Provider
	unconfigured bool
	seq          int
	failExchange error
	failRefresh  error
	failCreate   error
	tokenFunc    func(code string) meeting.TokenSet
	calls        []meeting.CreateMeetingInput
	refreshes    []string
}

func NewFakeMeetingProvider(provider meeting.Provider) *FakeMeetingProvider {
	return &FakeMeetingProvider{provider: provider}
}

func (f *FakeMeetingProvider) Name() meeting.Provider {
	return f.provider
}

func (f *FakeMeetingProvider) Configured() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.unconfigured
}

func (f *FakeMeetingProvider) SetConfigured(enabled bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unconfigured = !enabled
}

func (f *FakeMeetingProvider) AuthURL(state, redirectURI string) string {
	q := url.Values{}
	q.Set("state", state)
	q.Set("redirect_uri", redirectURI)
	return fmt.Sprintf("https://fake.%s.example/oauth/authorize?%s", f.provider, q.Encode())
}

func (f *FakeMeetingProvider) ExchangeCode(_ context.Context, code, _ string) (meeting.TokenSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failExchange != nil {
		err := f.failExchange
		f.failExchange = nil
		return meeting.TokenSet{}, err
	}
	if f.tokenFunc != nil {
		return f.tokenFunc(code), nil
	}
	return meeting.TokenSet{
		AccessToken:  fmt.Sprintf("access-%s-%s", f.provider, code),
		RefreshToken: fmt.Sprintf("refresh-%s-%s", f.provider, code),
		ExpiresAt:    time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC),
		AccountEmail: fmt.Sprintf("teacher-%s@%s.example", code, f.provider),
	}, nil
}

func (f *FakeMeetingProvider) RefreshToken(_ context.Context, refreshToken string) (meeting.TokenSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshes = append(f.refreshes, refreshToken)
	if f.failRefresh != nil {
		err := f.failRefresh
		f.failRefresh = nil
		return meeting.TokenSet{}, err
	}
	return meeting.TokenSet{
		AccessToken:  "refreshed-access-" + refreshToken,
		RefreshToken: "refreshed-" + refreshToken,
		ExpiresAt:    time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC),
	}, nil
}

func (f *FakeMeetingProvider) CreateMeeting(_ context.Context, input meeting.CreateMeetingInput) (meeting.MeetingResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, input)
	if f.failCreate != nil {
		err := f.failCreate
		f.failCreate = nil
		return meeting.MeetingResult{}, err
	}
	f.seq++
	extID := fmt.Sprintf("%s-mtg-%d", f.provider, f.seq)
	var meetingURL string
	if f.provider == meeting.ProviderZoom {
		meetingURL = fmt.Sprintf("https://zoom.us/j/9900%d", f.seq)
	} else {
		meetingURL = fmt.Sprintf("https://meet.google.com/etk-%d", f.seq)
	}
	return meeting.MeetingResult{
		MeetingURL: meetingURL,
		ExternalID: extID,
	}, nil
}

func (f *FakeMeetingProvider) SetTokenFunc(fn func(code string) meeting.TokenSet) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenFunc = fn
}

func (f *FakeMeetingProvider) FailNextExchange(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failExchange = err
}

func (f *FakeMeetingProvider) FailNextRefresh(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failRefresh = err
}

func (f *FakeMeetingProvider) FailNextCreate(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failCreate = err
}

func (f *FakeMeetingProvider) Calls() []meeting.CreateMeetingInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]meeting.CreateMeetingInput, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *FakeMeetingProvider) Refreshes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.refreshes))
	copy(out, f.refreshes)
	return out
}
