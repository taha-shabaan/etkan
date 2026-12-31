package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func newTestApp(t *testing.T, db *database.Pool) (*etkanapp.Application, *httptest.Server, *testkit.FakeClock) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	clk := testkit.NewFakeClock(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	application, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: []string{"*"}},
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

	// 6. Unknown subdomain -> 404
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

	// 7. Bare domain -> 404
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

	// 8. Mismatched X-Academy-Slug -> 403 Forbidden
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
	application, srv, _ := newTestApp(t, &database.Pool{Pool: testDB.Pool})

	var received []event.Event
	application.EventBus.Subscribe(academycontracts.EventAcademyRegistered, func(_ context.Context, evt event.Event) error {
		received = append(received, evt)
		return nil
	})

	resp, err := srv.Client().Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Iqra Circle","slug":"iqra-circle"}`))
	if err != nil {
		t.Fatalf("POST /academies (pg): %v", err)
	}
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
}
