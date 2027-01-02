package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/gorilla/websocket"
)

func TestTrustedProxyTenancyAndWSTicketCrossOriginUpgrade(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	testRedis := testkit.OpenTestRedis(t)

	const proxySecret = "super-secret-vercel-proxy-key"
	application, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:         "etkan.com",
			TrustedProxySecret: proxySecret,
			CORSOrigins:        []string{"https://etkan-web.vercel.app"},
			ChatChannelPrefix:  "etkan:test:" + testRedis.Prefix + ":deployws:",
			JWTSecret:          "test-deploy-secret-key-at-least-32-chars",
		},
		etkanapp.ExternalPorts{
			DB:    pool,
			Redis: testRedis.Client,
		},
	)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	defer application.Close()

	srv := httptest.NewServer(application.Router)
	defer srv.Close()

	// 1. Atomic signup creates Academy "alnoor" + Owner session cookie.
	signupPayload := `{"academy_name":"أكاديمية النور","academy_slug":"alnoor-proxy","default_locale":"ar","first_name":"أحمد","last_name":"محمود","email":"owner@alnoor-proxy.com","password":"StrongPass123!"}`
	resp, err := http.Post(srv.URL+"/api/v1/academies/signup", "application/json", strings.NewReader(signupPayload))
	if err != nil {
		t.Fatalf("POST signup: %v", err)
	}
	var accessCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == middleware.AccessTokenCookieName {
			accessCookie = c
		}
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || accessCookie == nil {
		t.Fatalf("signup expected 201 + cookie, got status=%d", resp.StatusCode)
	}

	// 2. Calling root PaaS Host (etkan-api.onrender.com) with X-Academy-Slug WITHOUT valid X-Proxy-Secret is rejected (404).
	badProxyReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	badProxyReq.Host = "etkan-api.onrender.com"
	badProxyReq.Header.Set("X-Academy-Slug", "alnoor-proxy")
	badProxyReq.Header.Set("X-Proxy-Secret", "wrong-secret")
	badProxyResp, err := http.DefaultClient.Do(badProxyReq)
	if err != nil {
		t.Fatalf("bad proxy req: %v", err)
	}
	badProxyResp.Body.Close()
	if badProxyResp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing/wrong X-Proxy-Secret expected 404, got %d", badProxyResp.StatusCode)
	}

	// 3. Valid X-Proxy-Secret + X-Academy-Slug resolves tenant on root PaaS Host (200) and issues a 60s WS ticket.
	ticketReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/communication/ws-ticket", nil)
	ticketReq.Host = "etkan-api.onrender.com"
	ticketReq.Header.Set("X-Academy-Slug", "alnoor-proxy")
	ticketReq.Header.Set("X-Proxy-Secret", proxySecret)
	ticketReq.AddCookie(accessCookie)
	ticketResp, err := http.DefaultClient.Do(ticketReq)
	if err != nil {
		t.Fatalf("ws-ticket req: %v", err)
	}
	if ticketResp.StatusCode != http.StatusOK {
		ticketResp.Body.Close()
		t.Fatalf("ws-ticket expected 200, got %d", ticketResp.StatusCode)
	}
	var ticketBody struct {
		Ticket    string `json:"ticket"`
		ExpiresIn int    `json:"expires_in"`
	}
	if err := json.NewDecoder(ticketResp.Body).Decode(&ticketBody); err != nil {
		t.Fatalf("decode ws-ticket: %v", err)
	}
	ticketResp.Body.Close()
	if ticketBody.Ticket == "" || ticketBody.ExpiresIn != 60 {
		t.Fatalf("unexpected ws-ticket response: %+v", ticketBody)
	}

	// 4. Security boundary: a WS ticket MUST NOT be accepted as a REST Bearer access token!
	restWithTicket, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/identity/me", nil)
	restWithTicket.Host = "etkan-api.onrender.com"
	restWithTicket.Header.Set("X-Academy-Slug", "alnoor-proxy")
	restWithTicket.Header.Set("X-Proxy-Secret", proxySecret)
	restWithTicket.Header.Set("Authorization", "Bearer "+ticketBody.Ticket)
	restResp, err := http.DefaultClient.Do(restWithTicket)
	if err != nil {
		t.Fatalf("rest with ws ticket: %v", err)
	}
	restResp.Body.Close()
	if restResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ws ticket on REST endpoint expected 401, got %d", restResp.StatusCode)
	}

	// 5. Direct browser-style cross-origin WebSocket upgrade to root PaaS Host succeeds with ?academy=...&ticket=...
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/academy/communication/ws?academy=alnoor-proxy&ticket=" + ticketBody.Ticket
	headers := http.Header{}
	headers.Set("Origin", "https://etkan-web.vercel.app")
	conn, wsResp, err := websocket.DefaultDialer.Dial(wsURL, headers)
	if err != nil {
		status := 0
		if wsResp != nil {
			status = wsResp.StatusCode
		}
		t.Fatalf("websocket dial failed (status=%d): %v", status, err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	conn.Close()

	// 6. Cross-tenant ticket mismatch on WS upgrade is rejected (403/404).
	otherWS := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/academy/communication/ws?academy=nonexistent&ticket=" + ticketBody.Ticket
	if _, badWSResp, err := websocket.DefaultDialer.Dial(otherWS, headers); err == nil {
		t.Fatalf("expected cross-tenant WS dial to fail")
	} else if badWSResp != nil && badWSResp.StatusCode != http.StatusNotFound && badWSResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403/404 on wrong academy, got %d", badWSResp.StatusCode)
	}
}
