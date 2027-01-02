package app_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/etkan/server/internal/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/platform/testkit"
)

func TestAcademySignup_AtomicOwnerCreationAndSessionCookies(t *testing.T) {
	db := testkit.OpenTestDB(t)
	application, err := app.New(
		app.Options{
			BaseDomain:   "etkan.com",
			CookieDomain: ".etkan.com",
			JWTSecret:    "test-signup-secret-key-at-least-32-chars",
		},
		app.ExternalPorts{DB: &database.Pool{Pool: db.Pool}},
	)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	defer application.Close()

	srv := httptest.NewServer(application.Router)
	defer srv.Close()

	postSignup := func(payload map[string]any) *http.Response {
		t.Helper()
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academies/signup", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST signup: %v", err)
		}
		return resp
	}

	// 1. Weak password fails with 400 and does NOT create an orphan Academy.
	resp := postSignup(map[string]any{
		"academy_name":   "أكاديمية الفجر",
		"academy_slug":   "alfajr-signup",
		"default_locale": "ar",
		"first_name":     "أحمد",
		"last_name":      "محمود",
		"email":          "owner@alfajr.com",
		"password":       "short",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("weak password: expected 400, got %d", resp.StatusCode)
	}

	// 2. Valid atomic signup returns 201, sets HttpOnly cookies with configured domain, and grants Owner access.
	resp = postSignup(map[string]any{
		"academy_name":   "أكاديمية الفجر",
		"academy_slug":   "alfajr-signup",
		"default_locale": "ar",
		"first_name":     "أحمد",
		"last_name":      "محمود",
		"email":          "owner@alfajr.com",
		"password":       "StrongPass123!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("valid signup: expected 201, got %d", resp.StatusCode)
	}
	var signupBody struct {
		Academy struct {
			ID        string `json:"id"`
			Slug      string `json:"slug"`
			Subdomain string `json:"subdomain"`
		} `json:"academy"`
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&signupBody); err != nil {
		t.Fatalf("decode signup response: %v", err)
	}
	resp.Body.Close()

	if signupBody.Academy.Slug != "alfajr-signup" || signupBody.Academy.Subdomain != "alfajr-signup.etkan.com" {
		t.Fatalf("unexpected academy view: %+v", signupBody.Academy)
	}
	if signupBody.User.Email != "owner@alfajr.com" {
		t.Fatalf("unexpected owner user: %+v", signupBody.User)
	}

	var accessCookie, refreshCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == middleware.AccessTokenCookieName {
			accessCookie = c
		}
		if c.Name == middleware.RefreshTokenCookieName {
			refreshCookie = c
		}
	}
	if accessCookie == nil || !accessCookie.HttpOnly || accessCookie.Domain != "etkan.com" {
		t.Fatalf("expected HttpOnly access cookie on etkan.com, got %+v", accessCookie)
	}
	if refreshCookie == nil || !refreshCookie.HttpOnly {
		t.Fatalf("expected HttpOnly refresh cookie, got %+v", refreshCookie)
	}

	// Verify /me works immediately on the new Academy subdomain using the issued access cookie.
	meReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/identity/me", nil)
	meReq.Host = "alfajr-signup.etkan.com"
	meReq.AddCookie(accessCookie)
	meResp, err := http.DefaultClient.Do(meReq)
	if err != nil {
		t.Fatalf("GET /me: %v", err)
	}
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /me after signup: expected 200, got %d", meResp.StatusCode)
	}
	var meBody struct {
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(meResp.Body).Decode(&meBody); err != nil {
		t.Fatalf("decode /me: %v", err)
	}
	if !strings.Contains(strings.Join(meBody.Roles, ","), "owner") {
		t.Fatalf("expected owner role, got %v", meBody.Roles)
	}
	if !strings.Contains(strings.Join(meBody.Permissions, ","), "roles.manage") {
		t.Fatalf("expected roles.manage permission, got %v", meBody.Permissions)
	}

	// 3. Duplicate slug returns 409 Conflict.
	dupResp := postSignup(map[string]any{
		"academy_name":   "أكاديمية مكررة",
		"academy_slug":   "alfajr-signup",
		"default_locale": "ar",
		"first_name":     "سالم",
		"last_name":      "علي",
		"email":          "other@alfajr.com",
		"password":       "StrongPass123!",
	})
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate slug: expected 409, got %d", dupResp.StatusCode)
	}

	// 4. Existing email with WRONG password returns 401 and rolls back Academy creation.
	badPwResp := postSignup(map[string]any{
		"academy_name":   "أكاديمية ثانية",
		"academy_slug":   "alfajr-second",
		"default_locale": "en",
		"first_name":     "أحمد",
		"last_name":      "محمود",
		"email":          "owner@alfajr.com",
		"password":       "WrongPass123!",
	})
	badPwResp.Body.Close()
	if badPwResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("existing email wrong password: expected 401, got %d", badPwResp.StatusCode)
	}

	// 5. Same slug "alfajr-second" is still free (proving rollback!) and succeeds with correct password.
	secondResp := postSignup(map[string]any{
		"academy_name":   "أكاديمية ثانية",
		"academy_slug":   "alfajr-second",
		"default_locale": "en",
		"first_name":     "أحمد",
		"last_name":      "محمود",
		"email":          "owner@alfajr.com",
		"password":       "StrongPass123!",
	})
	secondResp.Body.Close()
	if secondResp.StatusCode != http.StatusCreated {
		t.Fatalf("multi-academy owner signup after rollback: expected 201, got %d", secondResp.StatusCode)
	}
}

func TestStudentGuardianSelfRegistrationAndInviteRevocation(t *testing.T) {
	db := testkit.OpenTestDB(t)
	application, err := app.New(
		app.Options{
			BaseDomain: "etkan.com",
			JWTSecret:  "test-self-reg-secret-key-at-least-32-chars",
		},
		app.ExternalPorts{DB: &database.Pool{Pool: db.Pool}},
	)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	defer application.Close()

	srv := httptest.NewServer(application.Router)
	defer srv.Close()

	doJSON := func(method, host, path string, body any, cookie *http.Cookie) *http.Response {
		t.Helper()
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, r)
		req.Header.Set("Content-Type", "application/json")
		if host != "" {
			req.Host = host
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	// Create Academy + Owner via atomic signup.
	signupResp := doJSON(http.MethodPost, "", "/api/v1/academies/signup", map[string]any{
		"academy_name":   "أكاديمية الهدى",
		"academy_slug":   "alhuda",
		"default_locale": "ar",
		"first_name":     "عمر",
		"last_name":      "حسن",
		"email":          "owner@alhuda.com",
		"password":       "StrongPass123!",
	}, nil)
	if signupResp.StatusCode != http.StatusCreated {
		t.Fatalf("signup expected 201, got %d", signupResp.StatusCode)
	}
	var ownerCookie *http.Cookie
	for _, c := range signupResp.Cookies() {
		if c.Name == middleware.AccessTokenCookieName {
			ownerCookie = c
		}
	}
	signupResp.Body.Close()

	// 1. Escalation attempt: self-register as teacher -> 400.
	badRole := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/register", map[string]any{
		"role_code":  "teacher",
		"first_name": "محاول",
		"last_name":  "اختراق",
		"email":      "hack@alhuda.com",
		"password":   "StrongPass123!",
	}, nil)
	badRole.Body.Close()
	if badRole.StatusCode != http.StatusBadRequest {
		t.Fatalf("teacher self-register expected 400, got %d", badRole.StatusCode)
	}

	// 2. Adult Student self-registers -> 201 + cookie works on /me with student role.
	stuResp := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/register", map[string]any{
		"role_code":  "student",
		"first_name": "بلال",
		"last_name":  "سالم",
		"email":      "bilal@alhuda.com",
		"password":   "StrongPass123!",
	}, nil)
	if stuResp.StatusCode != http.StatusCreated {
		t.Fatalf("student self-register expected 201, got %d", stuResp.StatusCode)
	}
	var stuCookie *http.Cookie
	for _, c := range stuResp.Cookies() {
		if c.Name == middleware.AccessTokenCookieName {
			stuCookie = c
		}
	}
	stuResp.Body.Close()

	meResp := doJSON(http.MethodGet, "alhuda.etkan.com", "/api/v1/academy/identity/me", nil, stuCookie)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("student /me expected 200, got %d", meResp.StatusCode)
	}
	var meBody struct {
		Roles []string `json:"roles"`
	}
	_ = json.NewDecoder(meResp.Body).Decode(&meBody)
	meResp.Body.Close()
	if !strings.Contains(strings.Join(meBody.Roles, ","), "student") {
		t.Fatalf("expected student role, got %v", meBody.Roles)
	}

	// 3. Guardian self-registers -> 201.
	guardResp := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/register", map[string]any{
		"role_code":  "guardian",
		"first_name": "أم",
		"last_name":  "يوسف",
		"email":      "mom@alhuda.com",
		"password":   "StrongPass123!",
	}, nil)
	guardResp.Body.Close()
	if guardResp.StatusCode != http.StatusCreated {
		t.Fatalf("guardian self-register expected 201, got %d", guardResp.StatusCode)
	}

	// 4. Owner disables self-registration -> subsequent self-registration returns 403.
	toggleResp := doJSON(http.MethodPatch, "alhuda.etkan.com", "/api/v1/academy/settings/registration", map[string]any{
		"allow_self_registration": false,
	}, ownerCookie)
	if toggleResp.StatusCode != http.StatusOK {
		t.Fatalf("toggle registration expected 200, got %d", toggleResp.StatusCode)
	}
	toggleResp.Body.Close()

	blockedResp := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/register", map[string]any{
		"role_code":  "student",
		"first_name": "متأخر",
		"last_name":  "جداً",
		"email":      "late@alhuda.com",
		"password":   "StrongPass123!",
	}, nil)
	blockedResp.Body.Close()
	if blockedResp.StatusCode != http.StatusForbidden {
		t.Fatalf("disabled self-register expected 403, got %d", blockedResp.StatusCode)
	}

	// 5. Owner creates a multi-use WhatsApp invite (max_uses: 25), lists it, revokes it, and join fails with 400.
	invResp := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/invitations", map[string]any{
		"role_code": "guardian",
		"max_uses":  25,
	}, ownerCookie)
	if invResp.StatusCode != http.StatusCreated {
		t.Fatalf("create multi-use invite expected 201, got %d", invResp.StatusCode)
	}
	var invBody struct {
		ID      string `json:"id"`
		Code    string `json:"code"`
		MaxUses int    `json:"max_uses"`
	}
	_ = json.NewDecoder(invResp.Body).Decode(&invBody)
	invResp.Body.Close()
	if invBody.MaxUses != 25 {
		t.Fatalf("expected max_uses 25, got %d", invBody.MaxUses)
	}

	listResp := doJSON(http.MethodGet, "alhuda.etkan.com", "/api/v1/academy/identity/invitations", nil, ownerCookie)
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("list invitations expected 200, got %d", listResp.StatusCode)
	}
	var listBody struct {
		Invitations []struct {
			ID      string `json:"id"`
			MaxUses int    `json:"max_uses"`
		} `json:"invitations"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listBody)
	listResp.Body.Close()
	if len(listBody.Invitations) != 1 || listBody.Invitations[0].ID != invBody.ID {
		t.Fatalf("unexpected invitations list: %+v", listBody.Invitations)
	}

	revResp := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/invitations/"+invBody.ID+"/revoke", nil, ownerCookie)
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke invitation expected 200, got %d", revResp.StatusCode)
	}

	joinRevoked := doJSON(http.MethodPost, "alhuda.etkan.com", "/api/v1/academy/identity/join/"+invBody.Code, map[string]any{
		"first_name": "بعد",
		"last_name":  "الإبطال",
		"email":      "revoked@alhuda.com",
		"password":   "StrongPass123!",
	}, nil)
	joinRevoked.Body.Close()
	if joinRevoked.StatusCode != http.StatusBadRequest {
		t.Fatalf("join revoked invite expected 400, got %d", joinRevoked.StatusCode)
	}
}
