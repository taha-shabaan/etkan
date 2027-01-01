package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academypg "github.com/etkan/server/internal/modules/academy/adapters/postgres"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	academydomain "github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func newTestAppWithOrigins(t *testing.T, db *database.Pool, origins []string) (*etkanapp.Application, *httptest.Server, *testkit.FakeClock) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	clk := testkit.NewFakeClock(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	application, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: origins},
		etkanapp.ExternalPorts{
			DB:      db,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}

	srv := httptest.NewServer(application.Router)
	t.Cleanup(srv.Close)
	return application, srv, clk
}

func newTestApp(t *testing.T, db *database.Pool) (*etkanapp.Application, *httptest.Server, *testkit.FakeClock) {
	t.Helper()
	return newTestAppWithOrigins(t, db, []string{"*"})
}

func TestAcademyRegistrationSubdomainAndOutbox(t *testing.T) {
	application, srv, _ := newTestApp(t, nil)
	client := srv.Client()

	// Subscribe another context listener to verify the Transactional Outbox seam.
	var received []event.Event
	application.EventBus.Subscribe(academycontracts.EventAcademyRegistered, func(_ context.Context, evt event.Event) error {
		received = append(received, evt)
		return nil
	})

	// 1. Register Academy (defaults to Arabic RTL)
	body := `{"name":"Al-Noor Academy","slug":"alnoor"}`
	resp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /academies: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Request-ID") == "" {
		t.Fatalf("expected X-Request-ID header")
	}

	var created academycontracts.AcademyView
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created academy: %v", err)
	}
	if created.Slug != "alnoor" || created.Subdomain != "alnoor.etkan.com" || created.DefaultLocale != "ar" || created.Direction != "rtl" {
		t.Fatalf("unexpected academy view: %+v", created)
	}

	// Verify Outbox -> EventBus dispatch delivers AcademyRegistered exactly once.
	n, err := application.Dispatcher.DispatchOnce(t.Context(), 10)
	if err != nil || n != 1 || len(received) != 1 {
		t.Fatalf("expected 1 dispatched AcademyRegistered event, got n=%d received=%d err=%v", n, len(received), err)
	}
	n2, err := application.Dispatcher.DispatchOnce(t.Context(), 10)
	if err != nil || n2 != 0 {
		t.Fatalf("expected idempotent 0 pending events on second pass, got n=%d err=%v", n2, err)
	}

	// 2. Duplicate slug -> 409 Conflict
	dupResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST duplicate: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d", dupResp.StatusCode)
	}

	// 3. Reserved slug -> 400 Bad Request
	resResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Admin","slug":"admin"}`))
	if err != nil {
		t.Fatalf("POST reserved: %v", err)
	}
	resResp.Body.Close()
	if resResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", resResp.StatusCode)
	}

	// 4. Resolve by Host subdomain (Arabic RTL default)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	req.Host = "alnoor.etkan.com"
	req.Header.Set("X-Request-ID", "req-custom-123")
	getResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /academy/current: %v", err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", getResp.StatusCode)
	}
	if got := getResp.Header.Get("X-Request-ID"); got != "req-custom-123" {
		t.Fatalf("expected echoed X-Request-ID, got %q", got)
	}
	var current struct {
		Academy       academycontracts.AcademyView `json:"academy"`
		RequestLocale string                       `json:"request_locale"`
		Direction     string                       `json:"direction"`
	}
	if err := json.NewDecoder(getResp.Body).Decode(&current); err != nil {
		t.Fatalf("decode current: %v", err)
	}
	if current.Academy.Slug != "alnoor" || current.RequestLocale != "ar" || current.Direction != "rtl" {
		t.Fatalf("unexpected current payload: %+v", current)
	}

	// 5. Switch locale to English LTR on localhost subdomain
	enReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	enReq.Host = "alnoor.localhost:3000"
	enReq.Header.Set("X-Locale", "en")
	enResp, err := client.Do(enReq)
	if err != nil {
		t.Fatalf("GET en: %v", err)
	}
	defer enResp.Body.Close()
	if enResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", enResp.StatusCode)
	}
	if err := json.NewDecoder(enResp.Body).Decode(&current); err != nil {
		t.Fatalf("decode en: %v", err)
	}
	if current.RequestLocale != "en" || current.Direction != "ltr" {
		t.Fatalf("expected en/ltr, got %s/%s", current.RequestLocale, current.Direction)
	}

	// 6. Register an English-default Academy and verify /academy/current honors DefaultLocale="en" when no header is sent
	enAcResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"London Quran Institute","slug":"london-quran","default_locale":"en"}`))
	if err != nil {
		t.Fatalf("POST en academy: %v", err)
	}
	enAcResp.Body.Close()
	if enAcResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for en academy, got %d", enAcResp.StatusCode)
	}

	enDefaultReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	enDefaultReq.Host = "london-quran.etkan.com"
	enDefaultResp, err := client.Do(enDefaultReq)
	if err != nil {
		t.Fatalf("GET en-default academy: %v", err)
	}
	defer enDefaultResp.Body.Close()
	if err := json.NewDecoder(enDefaultResp.Body).Decode(&current); err != nil {
		t.Fatalf("decode en-default academy: %v", err)
	}
	if current.RequestLocale != "en" || current.Direction != "ltr" {
		t.Fatalf("expected Academy DefaultLocale en/ltr when no header sent, got %s/%s", current.RequestLocale, current.Direction)
	}

	// 7. Unknown subdomain -> 404
	unknownReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	unknownReq.Host = "ghost.etkan.com"
	unknownResp, err := client.Do(unknownReq)
	if err != nil {
		t.Fatalf("GET unknown: %v", err)
	}
	unknownResp.Body.Close()
	if unknownResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", unknownResp.StatusCode)
	}

	// 8. Bare domain -> 404
	rootReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	rootReq.Host = "etkan.com"
	rootResp, err := client.Do(rootReq)
	if err != nil {
		t.Fatalf("GET bare: %v", err)
	}
	rootResp.Body.Close()
	if rootResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", rootResp.StatusCode)
	}

	// 9. Mismatched X-Academy-Slug -> 403 Forbidden
	mismatchReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	mismatchReq.Host = "alnoor.etkan.com"
	mismatchReq.Header.Set("X-Academy-Slug", "other-academy")
	mismatchResp, err := client.Do(mismatchReq)
	if err != nil {
		t.Fatalf("GET mismatch: %v", err)
	}
	mismatchResp.Body.Close()
	if mismatchResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden, got %d", mismatchResp.StatusCode)
	}
}

func TestGlobalCORSMiddleware(t *testing.T) {
	_, srv, _ := newTestAppWithOrigins(t, nil, []string{"https://alnoor.etkan.com"})

	// Allowed Origin preflight
	preflight, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/academies", nil)
	preflight.Header.Set("Origin", "https://alnoor.etkan.com")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := srv.Client().Do(preflight)
	if err != nil {
		t.Fatalf("OPTIONS preflight: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 200/204 on CORS preflight, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://alnoor.etkan.com" {
		t.Fatalf("expected Access-Control-Allow-Origin https://alnoor.etkan.com, got %q", got)
	}

	// Disallowed Origin omits Access-Control-Allow-Origin
	badReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/health", nil)
	badReq.Header.Set("Origin", "https://evil.example.com")
	badResp, err := srv.Client().Do(badReq)
	if err != nil {
		t.Fatalf("GET disallowed origin: %v", err)
	}
	badResp.Body.Close()
	if got := badResp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}
}

func TestGlobalRecoveryMiddleware(t *testing.T) {
	application, srv, _ := newTestApp(t, nil)
	application.Router.GET("/boom", func(_ *gin.Context) {
		panic("boom")
	})

	resp, err := srv.Client().Get(srv.URL + "/boom")
	if err != nil {
		t.Fatalf("GET /boom: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 Internal Server Error, got %d", resp.StatusCode)
	}
}

func TestExternalBoundaryFakes(t *testing.T) {
	start := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	clk := testkit.NewFakeClock(start)
	clk.Advance(7 * 24 * time.Hour)
	if got := clk.Now(); !got.Equal(start.Add(7 * 24 * time.Hour)) {
		t.Fatalf("unexpected clock time: %v", got)
	}

	mailSpy := testkit.NewEmailSpy()
	if _, err := mailSpy.Send(t.Context(), email.Message{
		To:      []string{"owner@alnoor.etkan.com"},
		Subject: "Welcome",
		Text:    "Academy ready",
	}); err != nil {
		t.Fatalf("email spy send: %v", err)
	}
	if len(mailSpy.Messages()) != 1 {
		t.Fatalf("expected 1 recorded email, got %d", len(mailSpy.Messages()))
	}

	storeSpy := testkit.NewStorageSpy()
	res, err := storeSpy.Upload(t.Context(), storage.UploadInput{
		Purpose:     storage.PurposeDocuments,
		Key:         storage.KeyParams{TenantID: uuid.New(), EntityType: "library", EntityID: uuid.New(), Filename: "tajweed.pdf"},
		Body:        bytes.NewReader([]byte("pdf-bytes")),
		ContentType: "application/pdf",
	})
	if err != nil {
		t.Fatalf("storage spy upload: %v", err)
	}
	data, ok := storeSpy.Get(storage.PurposeDocuments, res.Key)
	if !ok || string(data) != "pdf-bytes" {
		t.Fatalf("unexpected stored object: ok=%v data=%q", ok, string(data))
	}
}

func TestAcademyPostgresIntegration(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, clk := newTestApp(t, pool)

	var received []event.Event
	application.EventBus.Subscribe(academycontracts.EventAcademyRegistered, func(_ context.Context, evt event.Event) error {
		received = append(received, evt)
		return nil
	})

	resp, err := srv.Client().Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Iqra Circle","slug":"iqra-circle"}`))
	if err != nil {
		t.Fatalf("POST /academies (pg): %v", err)
	}
	var created academycontracts.AcademyView
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}

	// Verify Transactional Outbox persisted and dispatches AcademyRegistered from real Postgres.
	n, err := application.Dispatcher.DispatchOnce(t.Context(), 10)
	if err != nil || n != 1 || len(received) != 1 {
		t.Fatalf("expected 1 dispatched AcademyRegistered event from postgres outbox, got n=%d received=%d err=%v", n, len(received), err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	req.Host = "iqra-circle.etkan.com"
	getResp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET /academy/current (pg): %v", err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", getResp.StatusCode)
	}

	// Verify GraceEndsAt round-trips through Postgres and EnforceSoftLock succeeds after reload.
	repo := academypg.NewRepository(pool)
	acID := uuid.MustParse(created.ID)
	ac, err := repo.GetByID(t.Context(), acID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if err := ac.EnterGracePeriod(clk.Now()); err != nil {
		t.Fatalf("EnterGracePeriod: %v", err)
	}
	if err := repo.Save(t.Context(), ac); err != nil {
		t.Fatalf("Save grace_period: %v", err)
	}
	clk.Advance(academydomain.GracePeriodDuration + time.Minute)
	reloaded, err := repo.GetByID(t.Context(), acID)
	if err != nil {
		t.Fatalf("reload after grace_period: %v", err)
	}
	if reloaded.GraceEndsAt == nil {
		t.Fatalf("expected GraceEndsAt to round-trip in Postgres")
	}
	if err := reloaded.EnforceSoftLock(clk.Now()); err != nil {
		t.Fatalf("EnforceSoftLock after reload: %v", err)
	}
	if err := repo.Save(t.Context(), reloaded); err != nil {
		t.Fatalf("Save read_only_lock: %v", err)
	}

	// Verify defense-in-depth PostgreSQL RLS hides rows belonging to another Academy inside WithinTx.
	otherAc, err := academydomain.NewAcademy("Other Academy", "other-rls", "ar", clk.Now())
	if err != nil {
		t.Fatalf("NewAcademy other: %v", err)
	}
	if err := repo.Create(t.Context(), otherAc); err != nil {
		t.Fatalf("Create other academy: %v", err)
	}
	userID := uuid.New()
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, 'rls@example.com', 'hash', 'A', 'B', 'active')`,
		userID,
	); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO organization_memberships (org_id, user_id, role, status) VALUES ($1, $2, 'owner', 'active')`,
		otherAc.ID, userID,
	); err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	txMgr := database.NewTxManager(pool)
	scopedCtx := tenant.WithTenantID(t.Context(), acID.String())
	if err := txMgr.WithinTx(scopedCtx, func(txCtx context.Context) error {
		var count int
		if err := pool.QueryRow(txCtx, `SELECT COUNT(*) FROM organization_memberships`).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			t.Fatalf("RLS leak: expected 0 memberships visible to %s, got %d", acID, count)
		}
		return nil
	}); err != nil {
		t.Fatalf("WithinTx RLS check: %v", err)
	}

	// Verify OpenTestDB supports parallel concurrent schemas with citext without collision.
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			otherDB := testkit.OpenTestDB(t)
			var slug string
			if err := otherDB.Pool.QueryRow(t.Context(), `SELECT 'Concurrent'::citext::text`).Scan(&slug); err != nil {
				t.Errorf("concurrent citext query failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestAcademyHTTPAndLocaleEdgeCases(t *testing.T) {
	_, srv, _ := newTestApp(t, nil)
	client := srv.Client()

	// Seed an Arabic-default Academy through the public HTTP seam.
	seedResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Al-Noor","slug":"alnoor"}`))
	if err != nil {
		t.Fatalf("seed academy: %v", err)
	}
	seedResp.Body.Close()
	if seedResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", seedResp.StatusCode)
	}

	// Malformed JSON and missing required fields -> 400 Bad Request
	for _, tc := range []struct {
		name string
		body string
	}{
		{"malformed json", `{not-json`},
		{"missing slug", `{"name":"Only Name"}`},
		{"missing name", `{"slug":"only-slug"}`},
		{"invalid locale", `{"name":"Al-Huda","slug":"alhuda","default_locale":"de"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(tc.body))
			if err != nil {
				t.Fatalf("POST %s: %v", tc.name, err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("%s: expected 400, got %d", tc.name, resp.StatusCode)
			}
		})
	}

	// Host normalization & subdomain spoofing edge cases
	hostCases := []struct {
		name       string
		host       string
		slugHeader string
		wantStatus int
	}{
		{"multi-level subdomain rejected", "a.alnoor.etkan.com", "", http.StatusNotFound},
		{"trailing dot FQDN accepted", "alnoor.etkan.com.", "", http.StatusOK},
		{"uppercase host with port accepted", "ALNOOR.ETKAN.COM:8443", "", http.StatusOK},
		{"matching X-Academy-Slug case-insensitive accepted", "alnoor.etkan.com", "  ALNOOR ", http.StatusOK},
		{"empty leading label rejected", ".etkan.com", "", http.StatusNotFound},
	}
	for _, tc := range hostCases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
			req.Host = tc.host
			if tc.slugHeader != "" {
				req.Header.Set("X-Academy-Slug", tc.slugHeader)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("GET %s: %v", tc.name, err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("%s: expected %d, got %d", tc.name, tc.wantStatus, resp.StatusCode)
			}
		})
	}

	// Locale negotiation edge cases: weighted Accept-Language & X-Locale precedence
	localeCases := []struct {
		name           string
		xLocale        string
		acceptLanguage string
		wantLocale     string
		wantDir        string
	}{
		{"weighted Accept-Language selects en over lower-q ar", "", "fr-FR;q=0.9, en-US;q=0.8, ar-EG;q=0.5", "en", "ltr"},
		{"X-Locale overrides Accept-Language", "ar", "en-US;q=1.0", "ar", "rtl"},
		{"unsupported X-Locale falls back to Accept-Language", "de", "en-GB;q=0.9", "en", "ltr"},
	}
	for _, tc := range localeCases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
			req.Host = "alnoor.etkan.com"
			if tc.xLocale != "" {
				req.Header.Set("X-Locale", tc.xLocale)
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("GET %s: %v", tc.name, err)
			}
			defer resp.Body.Close()
			var body struct {
				RequestLocale string `json:"request_locale"`
				Direction     string `json:"direction"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body.RequestLocale != tc.wantLocale || body.Direction != tc.wantDir {
				t.Fatalf("%s: got %s/%s, want %s/%s", tc.name, body.RequestLocale, body.Direction, tc.wantLocale, tc.wantDir)
			}
		})
	}
}

type failingOutboxStore struct{}

func (failingOutboxStore) Append(context.Context, string, ...event.Event) error {
	return errors.New("simulated outbox failure")
}
func (failingOutboxStore) FetchPending(context.Context, int) ([]outbox.Record, error) {
	return nil, nil
}
func (failingOutboxStore) MarkPublished(context.Context, uuid.UUID, time.Time) error { return nil }

func TestAcademyOutboxFailureRollsBackPostgresTx(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	gin.SetMode(gin.TestMode)

	application, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: []string{"*"}},
		etkanapp.ExternalPorts{
			DB:     pool,
			Clock:  testkit.NewFakeClock(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)),
			Outbox: failingOutboxStore{},
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	srv := httptest.NewServer(application.Router)
	t.Cleanup(srv.Close)

	// Registration must fail when outbox append fails.
	resp, err := srv.Client().Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Atomic Academy","slug":"atomic-rollback"}`))
	if err != nil {
		t.Fatalf("POST /academies: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 on outbox failure, got %d", resp.StatusCode)
	}

	// Verify via public HTTP seam that the Academy row was rolled back (no orphan tenant).
	checkReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	checkReq.Host = "atomic-rollback.etkan.com"
	checkResp, err := srv.Client().Do(checkReq)
	if err != nil {
		t.Fatalf("GET /academy/current: %v", err)
	}
	checkResp.Body.Close()
	if checkResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after rolled-back tx, got %d (orphan Academy leaked!)", checkResp.StatusCode)
	}
}

func TestRedisHarnessIntegration(t *testing.T) {
	tr := testkit.OpenTestRedis(t)
	key := tr.Key("ping_check")
	if err := tr.Client.Set(t.Context(), key, "ok", 10*time.Second).Err(); err != nil {
		t.Fatalf("redis set: %v", err)
	}
	got, err := tr.Client.Get(t.Context(), key).Result()
	if err != nil || got != "ok" {
		t.Fatalf("redis get: got=%q err=%v", got, err)
	}
}
