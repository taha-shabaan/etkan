package app_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	teachingapp "github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/meeting"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestMeetingProvidersOAuthAutoLinkAndFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	clk := testkit.NewFakeClock(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC))

	zoomFake := testkit.NewFakeMeetingProvider(meeting.ProviderZoom)
	meetFake := testkit.NewFakeMeetingProvider(meeting.ProviderGoogleMeet)

	application, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:           "etkan.com",
			CORSOrigins:          []string{"*"},
			OAuthCallbackBaseURL: "https://api.etkan.com",
			OAuthStateSecret:     "test-state-secret",
			OAuthTokenEncryptKey: "test-token-encryption-key",
			OAuthFrontendScheme:  "https",
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
			MeetingProviders: map[meeting.Provider]meeting.MeetingProvider{
				meeting.ProviderZoom:       zoomFake,
				meeting.ProviderGoogleMeet: meetFake,
			},
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	srv := httptest.NewServer(application.Router)
	t.Cleanup(srv.Close)

	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	doReq := func(host, method, path, token, body string) *http.Response {
		t.Helper()
		req, reqErr := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if reqErr != nil {
			t.Fatalf("new request: %v", reqErr)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			t.Fatalf("%s %s: %v", method, path, doErr)
		}
		return resp
	}

	reg := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Noor Academy","slug":"noor-mtg"}`)
	if reg.StatusCode != http.StatusCreated {
		t.Fatalf("register academy: got %d", reg.StatusCode)
	}
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(reg.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "noor-mtg.etkan.com"

	seed := func(orgID uuid.UUID, email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerTok := seed(acID, "owner@noor-mtg.etkan.com", "owner")
	teacherA, teacherATok := seed(acID, "ta@noor-mtg.etkan.com", "teacher")
	teacherB, teacherBTok := seed(acID, "tb@noor-mtg.etkan.com", "teacher")
	_, studentTok := seed(acID, "s@noor-mtg.etkan.com", "student")

	createGroup := func(name string, teacher uuid.UUID) academyapp.ClassGroupView {
		r := doReq(host, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"`+name+`","subject_code":"quran","teacher_id":"`+teacher.String()+`","max_students":3}`)
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create group %s: got %d", name, r.StatusCode)
		}
		var cg academyapp.ClassGroupView
		if err := json.NewDecoder(r.Body).Decode(&cg); err != nil {
			t.Fatalf("decode group: %v", err)
		}
		return cg
	}
	cgA := createGroup("Halaqah A", teacherA)
	cgB := createGroup("Halaqah B", teacherB)

	extractState := func(authURL string) string {
		t.Helper()
		parsed, err := url.Parse(authURL)
		if err != nil {
			t.Fatalf("parse auth_url: %v", err)
		}
		st := parsed.Query().Get("state")
		if st == "" {
			t.Fatalf("missing state in auth_url %q", authURL)
		}
		return st
	}

	// 1. Students are forbidden from managing meeting OAuth connections.
	studConn := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", studentTok, "")
	studConn.Body.Close()
	if studConn.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student connect -> 403, got %d", studConn.StatusCode)
	}

	// 2. Teacher A initiates Zoom OAuth -> gets central callback URI & signed state.
	startA := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", teacherATok, "")
	var connA teachingapp.MeetingConnectView
	if err := json.NewDecoder(startA.Body).Decode(&connA); err != nil {
		t.Fatalf("decode connect A: %v", err)
	}
	startA.Body.Close()
	if startA.StatusCode != http.StatusOK || connA.RedirectURI != "https://api.etkan.com/api/v1/oauth/meetings/zoom/callback" {
		t.Fatalf("unexpected connect response: status=%d %+v", startA.StatusCode, connA)
	}
	stateA := extractState(connA.AuthURL)

	// Tampered state & wrong provider are rejected (400) before redirecting.
	tampered := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=c1&state="+url.QueryEscape(stateA+"tamper"), "", "")
	tampered.Body.Close()
	if tampered.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected tampered state -> 400, got %d", tampered.StatusCode)
	}
	wrongProv := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/google_meet/callback?code=c1&state="+url.QueryEscape(stateA), "", "")
	wrongProv.Body.Close()
	if wrongProv.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected mismatched provider callback -> 400, got %d", wrongProv.StatusCode)
	}

	// Valid central OAuth callback (no subdomain, no auth cookie) stores encrypted token & redirects to tenant subdomain.
	cbA := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=zcode1&state="+url.QueryEscape(stateA), "", "")
	cbA.Body.Close()
	if cbA.StatusCode != http.StatusFound || cbA.Header.Get("Location") != "https://noor-mtg.etkan.com/teachers?meeting_connected=zoom" {
		t.Fatalf("unexpected callback redirect: status=%d loc=%q", cbA.StatusCode, cbA.Header.Get("Location"))
	}

	// Replaying the same state fails (400) because the nonce is single-use.
	replayA := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=zcode1&state="+url.QueryEscape(stateA), "", "")
	replayA.Body.Close()
	if replayA.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected replayed state -> 400, got %d", replayA.StatusCode)
	}

	// Verify token at rest is encrypted (never contains plaintext token).
	var accessEnc string
	if err := pool.QueryRow(t.Context(), `SELECT access_token_enc FROM teaching_meeting_connections WHERE org_id = $1 AND teacher_id = $2 AND provider = 'zoom'`, acID, teacherA).Scan(&accessEnc); err != nil {
		t.Fatalf("query stored connection: %v", err)
	}
	if strings.Contains(accessEnc, "access-zoom-zcode1") || accessEnc == "" {
		t.Fatalf("expected encrypted token at rest, got %q", accessEnc)
	}

	// 3. Teacher A sees Zoom connected; Teacher B sees neither connected (per-teacher isolation).
	listConnections := func(tok string) []teachingapp.MeetingConnectionView {
		r := doReq(host, http.MethodGet, "/api/v1/academy/teaching/integrations/meetings", tok, "")
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("list connections: got %d", r.StatusCode)
		}
		var out struct {
			Connections []teachingapp.MeetingConnectionView `json:"connections"`
		}
		if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
			t.Fatalf("decode connections: %v", err)
		}
		return out.Connections
	}
	connsA := listConnections(teacherATok)
	connsB := listConnections(teacherBTok)
	if !connsA[0].Connected || connsA[0].Provider != "zoom" || connsA[1].Connected {
		t.Fatalf("unexpected Teacher A connections: %+v", connsA)
	}
	if connsB[0].Connected || connsB[1].Connected {
		t.Fatalf("Teacher B must not inherit Teacher A's connection: %+v", connsB)
	}

	// 4. Expired OAuth state rejected (FakeClock +11m), provider error & exchange failure redirect cleanly.
	startExp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", teacherBTok, "")
	var connExp teachingapp.MeetingConnectView
	if err := json.NewDecoder(startExp.Body).Decode(&connExp); err != nil {
		t.Fatalf("decode connExp: %v", err)
	}
	startExp.Body.Close()
	stateExp := extractState(connExp.AuthURL)
	clk.Advance(11 * time.Minute)
	expiredCB := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=c&state="+url.QueryEscape(stateExp), "", "")
	expiredCB.Body.Close()
	if expiredCB.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected expired state -> 400, got %d", expiredCB.StatusCode)
	}

	startErr := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", teacherBTok, "")
	var connErr teachingapp.MeetingConnectView
	if err := json.NewDecoder(startErr.Body).Decode(&connErr); err != nil {
		t.Fatalf("decode connErr: %v", err)
	}
	startErr.Body.Close()
	deniedCB := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?error=access_denied&state="+url.QueryEscape(extractState(connErr.AuthURL)), "", "")
	deniedCB.Body.Close()
	if deniedCB.StatusCode != http.StatusFound || !strings.Contains(deniedCB.Header.Get("Location"), "meeting_error=access_denied") {
		t.Fatalf("expected denied redirect, got %d %q", deniedCB.StatusCode, deniedCB.Header.Get("Location"))
	}

	zoomFake.FailNextExchange(errors.New("bad code"))
	startExFail := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", teacherBTok, "")
	var connExFail teachingapp.MeetingConnectView
	if err := json.NewDecoder(startExFail.Body).Decode(&connExFail); err != nil {
		t.Fatalf("decode connExFail: %v", err)
	}
	startExFail.Body.Close()
	exFailCB := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=bad&state="+url.QueryEscape(extractState(connExFail.AuthURL)), "", "")
	exFailCB.Body.Close()
	if exFailCB.StatusCode != http.StatusFound || !strings.Contains(exFailCB.Header.Get("Location"), "meeting_error=exchange_failed") {
		t.Fatalf("expected exchange_failed redirect, got %d %q", exFailCB.StatusCode, exFailCB.Header.Get("Location"))
	}

	// 5. Auto-generate Zoom URL on Session creation + idempotency avoids duplicate CreateMeeting calls.
	sessPayload := `{"class_group_id":"` + cgA.ID + `","starts_at":"2027-01-20T15:00:00Z","ends_at":"2027-01-20T16:00:00Z","idempotency_key":"auto-zoom-1"}`
	s1 := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, sessPayload)
	var sess1 teachingapp.SessionDetailView
	if err := json.NewDecoder(s1.Body).Decode(&sess1); err != nil {
		t.Fatalf("decode sess1: %v", err)
	}
	s1.Body.Close()
	if s1.StatusCode != http.StatusCreated || sess1.MeetingURL != "https://zoom.us/j/99001" || sess1.MeetingProvider != "zoom" {
		t.Fatalf("expected auto Zoom meeting, got status=%d url=%q prov=%q", s1.StatusCode, sess1.MeetingURL, sess1.MeetingProvider)
	}
	s1Retry := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, sessPayload)
	s1Retry.Body.Close()
	if s1Retry.StatusCode != http.StatusCreated || len(zoomFake.Calls()) != 1 {
		t.Fatalf("expected idempotent retry to avoid duplicate Zoom meeting creation, calls=%d", len(zoomFake.Calls()))
	}

	// 6. Teacher B connects Google Meet with an already-expired access token -> Session creation triggers refresh!
	meetFake.SetTokenFunc(func(code string) meeting.TokenSet {
		return meeting.TokenSet{
			AccessToken:  "expired-access",
			RefreshToken: "refresh-meet-" + code,
			ExpiresAt:    clk.Now().UTC().Add(-5 * time.Minute),
			AccountEmail: "tb@gmail.example",
		}
	})
	startB := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/google_meet/connect", teacherBTok, "")
	var connB teachingapp.MeetingConnectView
	if err := json.NewDecoder(startB.Body).Decode(&connB); err != nil {
		t.Fatalf("decode connB: %v", err)
	}
	startB.Body.Close()
	cbB := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/google_meet/callback?code=mcode1&state="+url.QueryEscape(extractState(connB.AuthURL)), "", "")
	cbB.Body.Close()
	if cbB.StatusCode != http.StatusFound || cbB.Header.Get("Location") != "https://noor-mtg.etkan.com/teachers?meeting_connected=google_meet" {
		t.Fatalf("unexpected meet callback redirect: %d %q", cbB.StatusCode, cbB.Header.Get("Location"))
	}

	sB := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherBTok, `{"class_group_id":"`+cgB.ID+`","starts_at":"2027-01-20T15:00:00Z","ends_at":"2027-01-20T16:00:00Z"}`)
	var sessB teachingapp.SessionDetailView
	if err := json.NewDecoder(sB.Body).Decode(&sessB); err != nil {
		t.Fatalf("decode sessB: %v", err)
	}
	sB.Body.Close()
	if sB.StatusCode != http.StatusCreated || sessB.MeetingURL != "https://meet.google.com/etk-1" || sessB.MeetingProvider != "google_meet" {
		t.Fatalf("expected auto Meet link after token refresh, got status=%d url=%q prov=%q", sB.StatusCode, sessB.MeetingURL, sessB.MeetingProvider)
	}
	if len(meetFake.Refreshes()) != 1 {
		t.Fatalf("expected 1 refresh call, got %d", len(meetFake.Refreshes()))
	}

	// 7. Provider failure returns 502; manual fallback URL succeeds with meeting_provider=manual; unsafe URL returns 400.
	zoomFake.FailNextCreate(errors.New("zoom api 503"))
	failResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-21T15:00:00Z","ends_at":"2027-01-21T16:00:00Z"}`)
	failResp.Body.Close()
	if failResp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected provider failure -> 502, got %d", failResp.StatusCode)
	}
	badManual := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-21T15:00:00Z","ends_at":"2027-01-21T16:00:00Z","meeting_url":"javascript:alert(1)"}`)
	badManual.Body.Close()
	if badManual.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected unsafe manual URL -> 400, got %d", badManual.StatusCode)
	}
	manualFallback := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-21T15:00:00Z","ends_at":"2027-01-21T16:00:00Z","meeting_url":"https://meet.jit.si/etkan-fallback"}`)
	var sessManual teachingapp.SessionDetailView
	if err := json.NewDecoder(manualFallback.Body).Decode(&sessManual); err != nil {
		t.Fatalf("decode sessManual: %v", err)
	}
	manualFallback.Body.Close()
	if manualFallback.StatusCode != http.StatusCreated || sessManual.MeetingProvider != "manual" || sessManual.MeetingURL != "https://meet.jit.si/etkan-fallback" {
		t.Fatalf("expected manual fallback 201, got status=%d %+v", manualFallback.StatusCode, sessManual)
	}

	// 8. Disconnect Zoom -> explicit zoom request returns 409; auto request succeeds with empty link.
	disc := doReq(host, http.MethodDelete, "/api/v1/academy/teaching/integrations/meetings/zoom", teacherATok, "")
	disc.Body.Close()
	if disc.StatusCode != http.StatusNoContent {
		t.Fatalf("expected disconnect -> 204, got %d", disc.StatusCode)
	}
	explicitMissing := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-22T15:00:00Z","ends_at":"2027-01-22T16:00:00Z","meeting_provider":"zoom"}`)
	explicitMissing.Body.Close()
	if explicitMissing.StatusCode != http.StatusConflict {
		t.Fatalf("expected explicit disconnected provider -> 409, got %d", explicitMissing.StatusCode)
	}
	afterDiscAuto := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-22T15:00:00Z","ends_at":"2027-01-22T16:00:00Z"}`)
	var sessNoLink teachingapp.SessionDetailView
	if err := json.NewDecoder(afterDiscAuto.Body).Decode(&sessNoLink); err != nil {
		t.Fatalf("decode sessNoLink: %v", err)
	}
	afterDiscAuto.Body.Close()
	if afterDiscAuto.StatusCode != http.StatusCreated || sessNoLink.MeetingURL != "" || sessNoLink.MeetingProvider != "manual" {
		t.Fatalf("expected disconnected teacher session without link, got status=%d %+v", afterDiscAuto.StatusCode, sessNoLink)
	}

	// 9. Cross-Academy RLS isolation under SET LOCAL ROLE etkan_app for meeting connections & oauth nonces.
	regOther := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Other Mtg Academy","slug":"other-mtg"}`)
	if regOther.StatusCode != http.StatusCreated {
		t.Fatalf("register other academy: got %d", regOther.StatusCode)
	}
	var acOther academycontracts.AcademyView
	if err := json.NewDecoder(regOther.Body).Decode(&acOther); err != nil {
		t.Fatalf("decode other academy: %v", err)
	}
	regOther.Body.Close()
	otherAcID := uuid.MustParse(acOther.ID)

	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin rls tx: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `SET LOCAL ROLE etkan_app`); err != nil {
		t.Fatalf("set role etkan_app: %v", err)
	}
	if _, err := tx.Exec(t.Context(), `SELECT set_config('app.current_org_id', $1, true)`, otherAcID.String()); err != nil {
		t.Fatalf("set current_org_id: %v", err)
	}
	var foreignConns, foreignNonces int
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM teaching_meeting_connections`).Scan(&foreignConns); err != nil {
		t.Fatalf("count connections under RLS: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM teaching_oauth_nonces`).Scan(&foreignNonces); err != nil {
		t.Fatalf("count nonces under RLS: %v", err)
	}
	if foreignConns != 0 || foreignNonces != 0 {
		t.Fatalf("RLS leak across Academies: connections=%d nonces=%d", foreignConns, foreignNonces)
	}

	// 10. Tenant-subdomain request to central OAuth callback is rejected (400) per ADR-0003.
	subCB := doReq(host, http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=c&state=x", "", "")
	subCB.Body.Close()
	if subCB.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected central callback on tenant subdomain -> 400, got %d", subCB.StatusCode)
	}
}

func TestMeetingProvidersEdgeCases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	clk := testkit.NewFakeClock(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))

	zoomFake := testkit.NewFakeMeetingProvider(meeting.ProviderZoom)
	meetFake := testkit.NewFakeMeetingProvider(meeting.ProviderGoogleMeet)

	application, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:           "etkan.com",
			CORSOrigins:          []string{"*"},
			OAuthCallbackBaseURL: "https://api.etkan.com",
			OAuthStateSecret:     "edge-state-secret",
			OAuthTokenEncryptKey: "edge-token-key",
			OAuthFrontendScheme:  "https",
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
			MeetingProviders: map[meeting.Provider]meeting.MeetingProvider{
				meeting.ProviderZoom:       zoomFake,
				meeting.ProviderGoogleMeet: meetFake,
			},
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	srv := httptest.NewServer(application.Router)
	t.Cleanup(srv.Close)

	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	doReq := func(host, method, path, token, body string) *http.Response {
		t.Helper()
		req, reqErr := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if reqErr != nil {
			t.Fatalf("new request: %v", reqErr)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			t.Fatalf("%s %s: %v", method, path, doErr)
		}
		return resp
	}

	reg := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Edge Mtg","slug":"edge-mtg"}`)
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(reg.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "edge-mtg.etkan.com"

	seed := func(email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, acID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), acID, uid, role); err != nil {
			t.Fatalf("assign role: %v", err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: acID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerTok := seed("owner@edge-mtg.etkan.com", "owner")
	teacherID, teacherTok := seed("t@edge-mtg.etkan.com", "teacher")

	cgResp := doReq(host, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"Edge Group","subject_code":"quran","teacher_id":"`+teacherID.String()+`","max_students":3}`)
	var cg academyapp.ClassGroupView
	if err := json.NewDecoder(cgResp.Body).Decode(&cg); err != nil {
		t.Fatalf("decode group: %v", err)
	}
	cgResp.Body.Close()

	connect := func(provider, code string) {
		t.Helper()
		r := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/"+provider+"/connect", teacherTok, "")
		if r.StatusCode != http.StatusOK {
			t.Fatalf("connect %s: got %d", provider, r.StatusCode)
		}
		var cv teachingapp.MeetingConnectView
		if err := json.NewDecoder(r.Body).Decode(&cv); err != nil {
			t.Fatalf("decode connect: %v", err)
		}
		r.Body.Close()
		u, err := url.Parse(cv.AuthURL)
		if err != nil {
			t.Fatalf("parse auth_url: %v", err)
		}
		cb := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/"+provider+"/callback?code="+code+"&state="+url.QueryEscape(u.Query().Get("state")), "", "")
		cb.Body.Close()
		if cb.StatusCode != http.StatusFound {
			t.Fatalf("callback %s: got %d", provider, cb.StatusCode)
		}
	}

	// 1. Unknown provider returns 400 across connect, disconnect, callback, and schedule; unauthenticated returns 401.
	unauth := doReq(host, http.MethodGet, "/api/v1/academy/teaching/integrations/meetings", "", "")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated list -> 401, got %d", unauth.StatusCode)
	}
	for _, tc := range []struct{ m, p, b string }{
		{http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/teams/connect", ""},
		{http.MethodDelete, "/api/v1/academy/teaching/integrations/meetings/teams", ""},
		{http.MethodPost, "/api/v1/academy/teaching/sessions", `{"class_group_id":"` + cg.ID + `","starts_at":"2027-02-02T15:00:00Z","ends_at":"2027-02-02T16:00:00Z","meeting_provider":"teams"}`},
	} {
		r := doReq(host, tc.m, tc.p, teacherTok, tc.b)
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected unknown provider %s %s -> 400, got %d", tc.m, tc.p, r.StatusCode)
		}
	}

	// 2. Callback with missing code redirects to meeting_error=missing_code and consumes nonce (replay -> 400).
	mcStart := doReq(host, http.MethodPost, "/api/v1/academy/teaching/integrations/meetings/zoom/connect", teacherTok, "")
	var mcView teachingapp.MeetingConnectView
	if err := json.NewDecoder(mcStart.Body).Decode(&mcView); err != nil {
		t.Fatalf("decode mcView: %v", err)
	}
	mcStart.Body.Close()
	mcURL, _ := url.Parse(mcView.AuthURL)
	mcState := mcURL.Query().Get("state")
	mcCB := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?state="+url.QueryEscape(mcState), "", "")
	mcCB.Body.Close()
	if mcCB.StatusCode != http.StatusFound || !strings.Contains(mcCB.Header.Get("Location"), "meeting_error=missing_code") {
		t.Fatalf("expected missing_code redirect, got %d %q", mcCB.StatusCode, mcCB.Header.Get("Location"))
	}
	mcReplay := doReq("api.etkan.com", http.MethodGet, "/api/v1/oauth/meetings/zoom/callback?code=late&state="+url.QueryEscape(mcState), "", "")
	mcReplay.Body.Close()
	if mcReplay.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected replay after missing_code -> 400, got %d", mcReplay.StatusCode)
	}

	// 3. Connect BOTH Zoom (no ExpiresAt) and Google Meet.
	zoomFake.SetTokenFunc(func(code string) meeting.TokenSet {
		return meeting.TokenSet{
			AccessToken:  "zoom-no-exp-" + code,
			RefreshToken: "zoom-refresh-" + code,
			AccountEmail: "t@zoom.example",
		}
	})
	connect("zoom", "z1")
	connect("google_meet", "m1")

	// 4. Invalid session window MUST fail 400 BEFORE calling CreateMeeting (zero orphaned external meetings!).
	badWin := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherTok, `{"class_group_id":"`+cg.ID+`","starts_at":"2027-02-02T16:00:00Z","ends_at":"2027-02-02T15:00:00Z"}`)
	badWin.Body.Close()
	if badWin.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid window -> 400, got %d", badWin.StatusCode)
	}
	if len(zoomFake.Calls()) != 0 {
		t.Fatalf("expected 0 Zoom CreateMeeting calls on invalid window, got %d", len(zoomFake.Calls()))
	}

	// 5. Explicit meeting_provider=manual with empty URL skips external provider completely.
	manEmpty := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherTok, `{"class_group_id":"`+cg.ID+`","starts_at":"2027-02-02T15:00:00Z","ends_at":"2027-02-02T16:00:00Z","meeting_provider":"manual"}`)
	manEmpty.Body.Close()
	if manEmpty.StatusCode != http.StatusCreated || len(zoomFake.Calls()) != 0 {
		t.Fatalf("expected manual empty session without Zoom call, status=%d calls=%d", manEmpty.StatusCode, len(zoomFake.Calls()))
	}

	// 6. Reactive refresh on meeting.ErrTokenExpired (even when ExpiresAt is nil): refreshes once and succeeds 201!
	zoomFake.FailNextCreate(meeting.ErrTokenExpired)
	reactive := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherTok, `{"class_group_id":"`+cg.ID+`","starts_at":"2027-02-03T15:00:00Z","ends_at":"2027-02-03T16:00:00Z"}`)
	var reactiveSess teachingapp.SessionDetailView
	if err := json.NewDecoder(reactive.Body).Decode(&reactiveSess); err != nil {
		t.Fatalf("decode reactive session: %v", err)
	}
	reactive.Body.Close()
	if reactive.StatusCode != http.StatusCreated || reactiveSess.MeetingProvider != "zoom" || len(zoomFake.Refreshes()) != 1 {
		t.Fatalf("expected reactive refresh + 201 zoom, got status=%d prov=%q refreshes=%d", reactive.StatusCode, reactiveSess.MeetingProvider, len(zoomFake.Refreshes()))
	}

	// 7. Auto mode falls through to connected Google Meet when Zoom is disabled/unconfigured on the server.
	zoomFake.SetConfigured(false)
	autoFallback := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherTok, `{"class_group_id":"`+cg.ID+`","starts_at":"2027-02-04T15:00:00Z","ends_at":"2027-02-04T16:00:00Z"}`)
	var autoSess teachingapp.SessionDetailView
	if err := json.NewDecoder(autoFallback.Body).Decode(&autoSess); err != nil {
		t.Fatalf("decode auto fallback session: %v", err)
	}
	autoFallback.Body.Close()
	if autoFallback.StatusCode != http.StatusCreated || autoSess.MeetingProvider != "google_meet" {
		t.Fatalf("expected auto fallthrough to google_meet when zoom disabled, got status=%d prov=%q", autoFallback.StatusCode, autoSess.MeetingProvider)
	}

	// Explicit zoom when disabled returns 503 Service Unavailable (not 409/502).
	explicitDisabled := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherTok, `{"class_group_id":"`+cg.ID+`","starts_at":"2027-02-05T15:00:00Z","ends_at":"2027-02-05T16:00:00Z","meeting_provider":"zoom"}`)
	explicitDisabled.Body.Close()
	if explicitDisabled.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected explicit disabled zoom -> 503, got %d", explicitDisabled.StatusCode)
	}
}
