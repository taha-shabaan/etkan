package routing_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/organization"
	orgmemory "github.com/etkan/server/internal/modules/organization/adapters/memory"
	orgpostgres "github.com/etkan/server/internal/modules/organization/adapters/postgres"
	orgcontracts "github.com/etkan/server/internal/modules/organization/contracts"
	"github.com/etkan/server/internal/platform/http/routing"
	"github.com/etkan/server/internal/platform/idgen"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func newTestServer(t *testing.T, orgs orgcontracts.Facade) (*httptest.Server, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	tr, err := i18n.NewEmbeddedTranslator()
	if err != nil {
		t.Fatalf("load embedded translator: %v", err)
	}

	router := routing.NewRouter(logger, idgen.NewUUIDGenerator(logger), []string{"*"}, tr)
	routing.MountAPIv1(router, nil)
	routing.MountAcademyRoutes(router, orgs, "etkan.com")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, router
}

func TestAcademyRegistrationAndSubdomainIsolation(t *testing.T) {
	orgMod := organization.NewModule(orgmemory.NewRepository())
	srv, _ := newTestServer(t, orgMod.Facade())
	client := srv.Client()

	// 1. Register an Academy (defaults to Arabic RTL)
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
		t.Fatalf("expected X-Request-ID response header to be set")
	}

	var created orgcontracts.OrgView
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created academy: %v", err)
	}
	if created.Slug != "alnoor" || created.Subdomain != "alnoor.etkan.com" {
		t.Fatalf("unexpected academy view: %+v", created)
	}
	if created.DefaultLocale != "ar" || created.Direction != "rtl" {
		t.Fatalf("expected default ar/rtl, got %s/%s", created.DefaultLocale, created.Direction)
	}

	// 2. Duplicate slug returns 409 Conflict
	dupResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST duplicate /academies: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for duplicate slug, got %d", dupResp.StatusCode)
	}

	// 3. Reserved slug returns 400 Bad Request
	resResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Admin","slug":"admin"}`))
	if err != nil {
		t.Fatalf("POST reserved /academies: %v", err)
	}
	resResp.Body.Close()
	if resResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for reserved slug, got %d", resResp.StatusCode)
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
		t.Fatalf("expected 200 OK for alnoor.etkan.com, got %d", getResp.StatusCode)
	}
	if got := getResp.Header.Get("X-Request-ID"); got != "req-custom-123" {
		t.Fatalf("expected echoed X-Request-ID req-custom-123, got %q", got)
	}
	var current struct {
		Academy       orgcontracts.OrgView `json:"academy"`
		RequestLocale string               `json:"request_locale"`
		Direction     string               `json:"direction"`
	}
	if err := json.NewDecoder(getResp.Body).Decode(&current); err != nil {
		t.Fatalf("decode current academy: %v", err)
	}
	if current.Academy.Slug != "alnoor" || current.RequestLocale != "ar" || current.Direction != "rtl" {
		t.Fatalf("unexpected current payload: %+v", current)
	}

	// 5. Switch locale to English LTR via header on localhost subdomain
	enReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	enReq.Host = "alnoor.localhost:3000"
	enReq.Header.Set("X-Locale", "en")
	enResp, err := client.Do(enReq)
	if err != nil {
		t.Fatalf("GET /academy/current (en): %v", err)
	}
	defer enResp.Body.Close()
	if enResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for alnoor.localhost:3000, got %d", enResp.StatusCode)
	}
	if err := json.NewDecoder(enResp.Body).Decode(&current); err != nil {
		t.Fatalf("decode en payload: %v", err)
	}
	if current.RequestLocale != "en" || current.Direction != "ltr" {
		t.Fatalf("expected en/ltr, got %s/%s", current.RequestLocale, current.Direction)
	}

	// 6. Unknown subdomain returns 404 without leaking data
	unknownReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	unknownReq.Host = "ghost.etkan.com"
	unknownResp, err := client.Do(unknownReq)
	if err != nil {
		t.Fatalf("GET unknown subdomain: %v", err)
	}
	unknownResp.Body.Close()
	if unknownResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for unknown subdomain, got %d", unknownResp.StatusCode)
	}

	// 7. Missing subdomain returns 404
	rootReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	rootReq.Host = "etkan.com"
	rootResp, err := client.Do(rootReq)
	if err != nil {
		t.Fatalf("GET bare domain: %v", err)
	}
	rootResp.Body.Close()
	if rootResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for bare domain, got %d", rootResp.StatusCode)
	}

	// 8. Mismatched X-Academy-Slug header returns 403 Forbidden
	mismatchReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/current", nil)
	mismatchReq.Host = "alnoor.etkan.com"
	mismatchReq.Header.Set("X-Academy-Slug", "other-academy")
	mismatchResp, err := client.Do(mismatchReq)
	if err != nil {
		t.Fatalf("GET mismatched tenant header: %v", err)
	}
	mismatchResp.Body.Close()
	if mismatchResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for mismatched tenant slug, got %d", mismatchResp.StatusCode)
	}
}

func TestGlobalRecoveryMiddleware(t *testing.T) {
	orgMod := organization.NewModule(orgmemory.NewRepository())
	srv, router := newTestServer(t, orgMod.Facade())
	router.GET("/boom", func(_ *gin.Context) {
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

func TestTestkitExternalBoundaryFakes(t *testing.T) {
	start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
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
	orgMod := organization.NewModule(orgpostgres.NewRepository(testDB.Pool))
	srv, _ := newTestServer(t, orgMod.Facade())

	resp, err := srv.Client().Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Iqra Circle","slug":"iqra-circle"}`))
	if err != nil {
		t.Fatalf("POST /academies (pg): %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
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
