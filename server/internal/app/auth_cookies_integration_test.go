package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/security/password"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/google/uuid"
)

func TestIdentityHttpOnlyCookiesLoginRefreshLogoutAndMe(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, _ := newTestApp(t, pool)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	client := &http.Client{Jar: jar}

	doReq := func(c *http.Client, host, method, path, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	reg := doReq(srv.Client(), "etkan.com", http.MethodPost, "/api/v1/academies", `{"name":"Auth Academy","slug":"auth-ac"}`)
	var ac academycontracts.AcademyView
	_ = json.NewDecoder(reg.Body).Decode(&ac)
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "auth-ac.etkan.com"

	regB := doReq(srv.Client(), "etkan.com", http.MethodPost, "/api/v1/academies", `{"name":"Other Academy","slug":"other-ac"}`)
	var acB academycontracts.AcademyView
	_ = json.NewDecoder(regB.Body).Decode(&acB)
	regB.Body.Close()
	acBID := uuid.MustParse(acB.ID)

	pwHash, err := password.NewHasher().Hash("StrongPass123!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	seedAdult := func(orgID uuid.UUID, email, status, role string) uuid.UUID {
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,$3,'Amina','Youssef',$4)`, uid, email, pwHash, status); err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,$3)`, orgID, uid, status); err != nil {
			t.Fatalf("insert membership %s: %v", email, err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role: %v", err)
		}
		return uid
	}

	ownerID := seedAdult(acID, "amina@auth-ac.etkan.com", "active", "owner")
	seedAdult(acID, "disabled@auth-ac.etkan.com", "disabled", "teacher")
	seedAdult(acBID, "foreign@other-ac.etkan.com", "active", "owner")

	// 1. Disabled user rejected with 403 (even with wrong password — no password oracle).
	disResp := doReq(srv.Client(), host, http.MethodPost, "/api/v1/academy/identity/auth/login", `{"email":"disabled@auth-ac.etkan.com","password":"wrong"}`)
	disResp.Body.Close()
	if disResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected disabled login -> 403, got %d", disResp.StatusCode)
	}

	// 2. Foreign Academy member rejected with 401.
	forResp := doReq(srv.Client(), host, http.MethodPost, "/api/v1/academy/identity/auth/login", `{"email":"foreign@other-ac.etkan.com","password":"StrongPass123!"}`)
	forResp.Body.Close()
	if forResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected foreign Academy login -> 401, got %d", forResp.StatusCode)
	}

	// 3. Valid login sets HttpOnly access & refresh cookies and NEVER exposes refresh_token in JSON.
	loginResp := doReq(client, host, http.MethodPost, "/api/v1/academy/identity/auth/login", `{"email":"amina@auth-ac.etkan.com","password":"StrongPass123!"}`)
	var rawLogin map[string]any
	_ = json.NewDecoder(loginResp.Body).Decode(&rawLogin)
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected login -> 200, got %d", loginResp.StatusCode)
	}
	if _, leaked := rawLogin["refresh_token"]; leaked {
		t.Fatalf("refresh_token must NOT be exposed in JSON body")
	}
	var oldRefreshCookie *http.Cookie
	var sawAccessHttpOnly bool
	for _, ck := range loginResp.Cookies() {
		if ck.Name == "etkan_access_token" && ck.HttpOnly {
			sawAccessHttpOnly = true
		}
		if ck.Name == "etkan_refresh_token" && ck.HttpOnly {
			copyCk := *ck
			oldRefreshCookie = &copyCk
		}
	}
	if !sawAccessHttpOnly || oldRefreshCookie == nil {
		t.Fatalf("expected HttpOnly access & refresh cookies, got %+v", loginResp.Cookies())
	}

	// 4. GET /me authenticates using HttpOnly cookie (no Authorization header!).
	meResp := doReq(client, host, http.MethodGet, "/api/v1/academy/identity/me", "")
	var mePayload struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	}
	_ = json.NewDecoder(meResp.Body).Decode(&mePayload)
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK || mePayload.User.ID != ownerID.String() || len(mePayload.Permissions) != 19 {
		t.Fatalf("expected /me via HttpOnly cookie -> 200 with owner & 19 perms, got status=%d payload=%+v", meResp.StatusCode, mePayload)
	}

	// 5. Refresh rotates refresh cookie and invalidates the previous refresh token.
	refreshResp := doReq(client, host, http.MethodPost, "/api/v1/academy/identity/auth/refresh", "")
	refreshResp.Body.Close()
	if refreshResp.StatusCode != http.StatusOK {
		t.Fatalf("expected refresh -> 200, got %d", refreshResp.StatusCode)
	}
	replayReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/identity/auth/refresh", nil)
	replayReq.Host = host
	replayReq.AddCookie(oldRefreshCookie)
	replayResp, err := srv.Client().Do(replayReq)
	if err != nil {
		t.Fatalf("replay refresh: %v", err)
	}
	replayResp.Body.Close()
	if replayResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected replayed old refresh token -> 401, got %d", replayResp.StatusCode)
	}

	// 6. Logout revokes session and clears cookies; subsequent /me returns 401.
	logoutResp := doReq(client, host, http.MethodPost, "/api/v1/academy/identity/auth/logout", "")
	logoutResp.Body.Close()
	if logoutResp.StatusCode != http.StatusOK {
		t.Fatalf("expected logout -> 200, got %d", logoutResp.StatusCode)
	}
	// Repeat idempotent logout without cookie still returns 200.
	logoutAgain := doReq(srv.Client(), host, http.MethodPost, "/api/v1/academy/identity/auth/logout", "")
	logoutAgain.Body.Close()
	if logoutAgain.StatusCode != http.StatusOK {
		t.Fatalf("expected idempotent logout -> 200, got %d", logoutAgain.StatusCode)
	}
	meAfterLogout := doReq(client, host, http.MethodGet, "/api/v1/academy/identity/me", "")
	meAfterLogout.Body.Close()
	if meAfterLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected /me after logout -> 401, got %d", meAfterLogout.StatusCode)
	}
}

func TestIdentityRefreshConcurrencyAndEdgeCases(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, clk := newTestApp(t, pool)

	doReq := func(c *http.Client, host, method, path, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	reg := doReq(srv.Client(), "etkan.com", http.MethodPost, "/api/v1/academies", `{"name":"Refresh Edge","slug":"ref-edge"}`)
	var ac academycontracts.AcademyView
	_ = json.NewDecoder(reg.Body).Decode(&ac)
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "ref-edge.etkan.com"

	pwHash, _ := password.NewHasher().Hash("StrongPass123!")
	uid := uuid.New()
	_, _ = pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,'u@ref-edge.etkan.com',$2,'U','Edge','active')`, uid, pwHash)
	_, _ = pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, acID, uid)
	_ = application.Academy.AssignRoleByCode(t.Context(), acID, uid, "teacher")

	loginResp := doReq(srv.Client(), host, http.MethodPost, "/api/v1/academy/identity/auth/login", `{"email":"u@ref-edge.etkan.com","password":"StrongPass123!"}`)
	var refreshCookie *http.Cookie
	for _, ck := range loginResp.Cookies() {
		if ck.Name == "etkan_refresh_token" {
			c := *ck
			refreshCookie = &c
		}
	}
	loginResp.Body.Close()
	if refreshCookie == nil {
		t.Fatalf("expected refresh cookie on login")
	}

	// 1. Concurrent refresh with the SAME cookie: strictly 1 succeeds (200) and 3 fail (401).
	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		statusCodes []int
	)
	gate := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/identity/auth/refresh", nil)
			req.Host = host
			req.AddCookie(refreshCookie)
			resp, err := srv.Client().Do(req)
			if err != nil {
				mu.Lock()
				statusCodes = append(statusCodes, 0)
				mu.Unlock()
				return
			}
			resp.Body.Close()
			mu.Lock()
			statusCodes = append(statusCodes, resp.StatusCode)
			mu.Unlock()
		}()
	}
	close(gate)
	wg.Wait()

	okCount, unauthCount := 0, 0
	for _, code := range statusCodes {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized:
			unauthCount++
		}
	}
	if okCount != 1 || unauthCount != 3 {
		t.Fatalf("expected strictly 1x 200 and 3x 401 on concurrent refresh, got %v", statusCodes)
	}

	// 2. Expired refresh token rejected with 401 after 7 days + 1 second.
	login2 := doReq(srv.Client(), host, http.MethodPost, "/api/v1/academy/identity/auth/login", `{"email":"u@ref-edge.etkan.com","password":"StrongPass123!"}`)
	var refreshCookie2 *http.Cookie
	for _, ck := range login2.Cookies() {
		if ck.Name == "etkan_refresh_token" {
			c := *ck
			refreshCookie2 = &c
		}
	}
	login2.Body.Close()

	clk.Advance(7*24*time.Hour + time.Second)
	expReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/identity/auth/refresh", nil)
	expReq.Host = host
	expReq.AddCookie(refreshCookie2)
	expResp, err := srv.Client().Do(expReq)
	if err != nil {
		t.Fatalf("expired refresh: %v", err)
	}
	expResp.Body.Close()
	if expResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected expired refresh -> 401, got %d", expResp.StatusCode)
	}
}
