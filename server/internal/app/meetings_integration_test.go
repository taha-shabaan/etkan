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
