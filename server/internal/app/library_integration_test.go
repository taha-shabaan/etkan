package app_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	libdomain "github.com/etkan/server/internal/modules/library/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestLibraryDualScopeIsolationAudienceQuotaAndPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	storageSpy := testkit.NewStorageSpy()
	clk := testkit.NewFakeClock(time.Date(2027, 6, 1, 10, 0, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{
			BaseDomain:        "etkan.com",
			CORSOrigins:       []string{"*"},
			LibraryQuotaBytes: 100, // Small quota to exercise 413 Storage Quota Exceeded deterministically.
		},
		etkanapp.ExternalPorts{
			DB:      pool,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: storageSpy,
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(a.Close)
	srv := httptest.NewServer(a.Router)
	t.Cleanup(srv.Close)
	client := srv.Client()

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

	regAc := func(name, slug string) (uuid.UUID, string) {
		r := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"`+name+`","slug":"`+slug+`"}`)
		defer r.Body.Close()
		var ac academycontracts.AcademyView
		if err := json.NewDecoder(r.Body).Decode(&ac); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return uuid.MustParse(ac.ID), slug + ".etkan.com"
	}
	acAID, hostA := regAc("Library Academy A", "lib-a")
	acBID, hostB := regAc("Library Academy B", "lib-b")

	seedMember := func(academyID uuid.UUID, email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, academyID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), academyID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: academyID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerATok := seedMember(acAID, "owner@lib-a.etkan.com", "owner")
	_, teacherATok := seedMember(acAID, "teacher@lib-a.etkan.com", "teacher")
	_, studentATok := seedMember(acAID, "student@lib-a.etkan.com", "student")
	_, guardianATok := seedMember(acAID, "guardian@lib-a.etkan.com", "guardian")
	_, ownerBTok := seedMember(acBID, "owner@lib-b.etkan.com", "owner")

	// 1. Users without library.publish (Teacher without publish / Student / Guardian) get 403 on publish/upload.
	for _, tok := range []string{teacherATok, studentATok, guardianATok} {
		r := doReq(hostA, http.MethodPost, "/api/v1/academy/library/articles", tok, `{"subject_code":"quran","audience":"all_members","title":"x","article_body":"y"}`)
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected non-publisher create article -> 403, got %d", r.StatusCode)
		}
	}

	// 2. Owner A publishes 2 Academy Library articles (one all_members, one teachers_only).
	pubAll := doReq(hostA, http.MethodPost, "/api/v1/academy/library/articles", ownerATok, `{"subject_code":"quran","audience":"all_members","title":"ملخص التجويد الخاص","article_body":"شرح خاص بالأكاديمية"}`)
	var allItem libdomain.Item
	if err := json.NewDecoder(pubAll.Body).Decode(&allItem); err != nil {
		t.Fatalf("decode allItem: %v", err)
	}
	pubAll.Body.Close()
	if pubAll.StatusCode != http.StatusCreated || allItem.Scope != "academy" {
		t.Fatalf("expected 201 academy article, got %d %+v", pubAll.StatusCode, allItem)
	}

	pubTeachers := doReq(hostA, http.MethodPost, "/api/v1/academy/library/articles", ownerATok, `{"subject_code":"quran","audience":"teachers_only","title":"دليل المعلمين السري","article_body":"للمعلمين فقط"}`)
	var teachersItem libdomain.Item
	if err := json.NewDecoder(pubTeachers.Body).Decode(&teachersItem); err != nil {
		t.Fatalf("decode teachersItem: %v", err)
	}
	pubTeachers.Body.Close()
	if pubTeachers.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 teachers_only article, got %d", pubTeachers.StatusCode)
	}

	// 3. Audience filtering: Students & Guardians NEVER see teachers_only items (both Platform & Academy),
	//    and direct GET /items/:id returns 403. Teachers see them!
	listItems := func(host, tok, qs string) []libdomain.Item {
		r := doReq(host, http.MethodGet, "/api/v1/academy/library/items"+qs, tok, "")
		var body struct {
			Items []libdomain.Item `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode items: %v", err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("list items (%s): got %d", qs, r.StatusCode)
		}
		return body.Items
	}

	for _, tok := range []string{studentATok, guardianATok} {
		items := listItems(hostA, tok, "")
		if len(items) == 0 {
			t.Fatal("expected student/guardian to see non-empty public library items")
		}
		for _, it := range items {
			if it.Audience == "teachers_only" {
				t.Fatalf("audience leak: student/guardian received teachers_only item %+v", it)
			}
		}
		direct := doReq(hostA, http.MethodGet, "/api/v1/academy/library/items/"+teachersItem.ID.String(), tok, "")
		direct.Body.Close()
		if direct.StatusCode != http.StatusForbidden {
			t.Fatalf("expected student/guardian GET academy teachers_only -> 403, got %d", direct.StatusCode)
		}
		directPlatform := doReq(hostA, http.MethodGet, "/api/v1/academy/library/items/01950000-0000-7000-8000-000000001003", tok, "")
		directPlatform.Body.Close()
		if directPlatform.StatusCode != http.StatusForbidden {
			t.Fatalf("expected student/guardian GET platform teachers_only -> 403, got %d", directPlatform.StatusCode)
		}
	}

	teacherItems := listItems(hostA, teacherATok, "?subject_code=quran")
	foundTeachersOnly := false
	for _, it := range teacherItems {
		if it.ID == teachersItem.ID {
			foundTeachersOnly = true
		}
	}
	if !foundTeachersOnly {
		t.Fatal("expected teacher to see teachers_only item in Academy A")
	}

	// 4. Upload PDF Book -> persists via storage.Client, counts toward quota, rejects non-PDF (400) and >quota (413).
	uploadPDF := func(tok, filename, ct string, data []byte) *http.Response {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("subject_code", "arabic")
		_ = w.WriteField("audience", "all_members")
		_ = w.WriteField("title", "كتاب النحو")
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
		h.Set("Content-Type", ct)
		part, err := w.CreatePart(h)
		if err != nil {
			t.Fatalf("create multipart: %v", err)
		}
		_, _ = part.Write(data)
		_ = w.Close()

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/library/books", &buf)
		if err != nil {
			t.Fatalf("new upload req: %v", err)
		}
		req.Host = hostA
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("upload pdf: %v", err)
		}
		return resp
	}

	// Non-publisher calling POST /books (even without a file!) gets 403 immediately before multipart parsing.
	denyBook := doReq(hostA, http.MethodPost, "/api/v1/academy/library/books", studentATok, "")
	denyBook.Body.Close()
	if denyBook.StatusCode != http.StatusForbidden {
		t.Fatalf("expected non-publisher POST /books -> 403, got %d", denyBook.StatusCode)
	}

	// Spoofed application/pdf with non-PDF magic bytes is rejected (400).
	spoofPDF := uploadPDF(ownerATok, "evil.pdf", "application/pdf", []byte("<html>not a pdf</html>"))
	spoofPDF.Body.Close()
	if spoofPDF.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected spoofed PDF without %%PDF- magic bytes -> 400, got %d", spoofPDF.StatusCode)
	}

	validPDFBytes := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("P"), 51)...) // 60 bytes total
	okPDF := uploadPDF(ownerATok, "nahw.pdf", "application/pdf", validPDFBytes)
	var pdfItem libdomain.Item
	if err := json.NewDecoder(okPDF.Body).Decode(&pdfItem); err != nil {
		t.Fatalf("decode pdfItem: %v", err)
	}
	okPDF.Body.Close()
	if okPDF.StatusCode != http.StatusCreated || pdfItem.FileSizeBytes != 60 || !strings.HasPrefix(pdfItem.FileURL, "memory://presign-get/documents/") {
		t.Fatalf("expected 201 pdf upload (60 bytes) with presigned download URL, got status=%d %+v", okPDF.StatusCode, pdfItem)
	}

	// Content-type filter returns only book_pdf items AND includes presigned download URLs in list view!
	booksOnly := listItems(hostA, ownerATok, "?content_type=book_pdf")
	if len(booksOnly) != 1 || booksOnly[0].ID != pdfItem.ID || !strings.HasPrefix(booksOnly[0].FileURL, "memory://presign-get/documents/") {
		t.Fatalf("expected 1 book_pdf item with presigned URL in list view, got %+v", booksOnly)
	}

	// GET /items/:id returns a presigned download URL for authorized Academy A member.
	getPDF := doReq(hostA, http.MethodGet, "/api/v1/academy/library/items/"+pdfItem.ID.String(), studentATok, "")
	var fetchedPDF libdomain.Item
	if err := json.NewDecoder(getPDF.Body).Decode(&fetchedPDF); err != nil {
		t.Fatalf("decode fetchedPDF: %v", err)
	}
	getPDF.Body.Close()
	if getPDF.StatusCode != http.StatusOK || !strings.HasPrefix(fetchedPDF.FileURL, "memory://presign-get/documents/") {
		t.Fatalf("expected 200 with presigned URL, got status=%d %+v", getPDF.StatusCode, fetchedPDF)
	}

	// Second 60-byte PDF exceeds 100-byte quota -> 413 Request Entity Too Large!
	overQuota := uploadPDF(ownerATok, "big.pdf", "application/pdf", validPDFBytes)
	overQuota.Body.Close()
	if overQuota.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected over-quota PDF -> 413, got %d", overQuota.StatusCode)
	}

	// Storage usage gated to publishers (student 403, owner 200 with 60/100).
	uDeny := doReq(hostA, http.MethodGet, "/api/v1/academy/library/storage-usage", studentATok, "")
	uDeny.Body.Close()
	if uDeny.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student storage-usage -> 403, got %d", uDeny.StatusCode)
	}
	uOK := doReq(hostA, http.MethodGet, "/api/v1/academy/library/storage-usage", ownerATok, "")
	var usage libdomain.StorageUsage
	if err := json.NewDecoder(uOK.Body).Decode(&usage); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	uOK.Body.Close()
	if uOK.StatusCode != http.StatusOK || usage.UsedBytes != 60 || usage.QuotaBytes != 100 {
		t.Fatalf("expected 60/100 storage usage, got status=%d %+v", uOK.StatusCode, usage)
	}

	// Non-publisher PATCH/DELETE -> 403; cross-tenant Academy B PATCH/DELETE -> 404; Platform item PATCH -> 404; Owner PATCH & DELETE -> 200/204.
	if r := doReq(hostA, http.MethodPatch, "/api/v1/academy/library/items/"+allItem.ID.String(), studentATok, `{"subject_code":"quran","title":"hacked"}`); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected student PATCH -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostB, http.MethodPatch, "/api/v1/academy/library/items/"+allItem.ID.String(), ownerBTok, `{"subject_code":"quran","title":"cross"}`); r.StatusCode != http.StatusNotFound {
		r.Body.Close()
		t.Fatalf("expected cross-tenant PATCH -> 404, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPatch, "/api/v1/academy/library/items/01950000-0000-7000-8000-000000001001", ownerATok, `{"subject_code":"quran","title":"edit platform"}`); r.StatusCode != http.StatusNotFound {
		r.Body.Close()
		t.Fatalf("expected editing platform item -> 404, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPatch, "/api/v1/academy/library/items/"+allItem.ID.String(), ownerATok, `{"subject_code":"quran","audience":"all_members","title":"ملخص بلا نص","article_body":"   "}`); r.StatusCode != http.StatusBadRequest {
		r.Body.Close()
		t.Fatalf("expected clearing article_body on article -> 400, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodDelete, "/api/v1/academy/library/items/"+allItem.ID.String(), studentATok, ""); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected student DELETE -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostB, http.MethodDelete, "/api/v1/academy/library/items/"+allItem.ID.String(), ownerBTok, ""); r.StatusCode != http.StatusNotFound {
		r.Body.Close()
		t.Fatalf("expected cross-tenant DELETE -> 404, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodPatch, "/api/v1/academy/library/items/"+allItem.ID.String(), ownerATok, `{"subject_code":"quran","audience":"all_members","title":"ملخص محدث","article_body":"محتوى محدث"}`); r.StatusCode != http.StatusOK {
		r.Body.Close()
		t.Fatalf("expected owner PATCH -> 200, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodDelete, "/api/v1/academy/library/items/"+allItem.ID.String(), ownerATok, ""); r.StatusCode != http.StatusNoContent {
		r.Body.Close()
		t.Fatalf("expected owner DELETE -> 204, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}

	// 5. Cross-Tenant Isolation: Academy B sees Platform Library items, ZERO of Academy A's private items.
	acBItems := listItems(hostB, ownerBTok, "?scope=academy")
	if len(acBItems) != 0 {
		t.Fatalf("tenant leak: Academy B saw %d Academy A library items", len(acBItems))
	}
	acBPlatform := listItems(hostB, ownerBTok, "?scope=platform")
	if len(acBPlatform) < 3 {
		t.Fatalf("expected Academy B to see >=3 seeded Platform Library items, got %d", len(acBPlatform))
	}
	crossGet := doReq(hostB, http.MethodGet, "/api/v1/academy/library/items/"+pdfItem.ID.String(), ownerBTok, "")
	crossGet.Body.Close()
	if crossGet.StatusCode != http.StatusNotFound {
		t.Fatalf("expected Academy B GET Academy A PDF -> 404, got %d", crossGet.StatusCode)
	}

	// 6. RLS isolation under SET LOCAL ROLE etkan_app.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin rls tx: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `SET LOCAL ROLE etkan_app`); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(t.Context(), `SELECT set_config('app.current_org_id', $1, true)`, acBID.String()); err != nil {
		t.Fatalf("set org_id: %v", err)
	}
	var acAVisible int
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM library_items WHERE scope = 'academy'`).Scan(&acAVisible); err != nil {
		t.Fatalf("scan library_items: %v", err)
	}
	if acAVisible != 0 {
		t.Fatalf("RLS leak: Academy B saw %d academy library items", acAVisible)
	}
}
