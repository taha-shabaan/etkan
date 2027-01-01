package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	etkanapp "github.com/etkan/server/internal/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	currdomain "github.com/etkan/server/internal/modules/curriculum/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCurriculumCoreLMSAndSubjectExtensions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	clk := testkit.NewFakeClock(time.Date(2027, 4, 1, 10, 0, 0, 0, time.UTC))

	a, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: []string{"*"}},
		etkanapp.ExternalPorts{
			DB:      pool,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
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

	// 1. Core schema invariant (ADR-0002): legacy quran_assignments removed & core tables have ZERO Quran columns.
	var legacyExists bool
	if err := pool.QueryRow(t.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = 'quran_assignments'
		)
	`).Scan(&legacyExists); err != nil {
		t.Fatalf("check legacy table: %v", err)
	}
	if legacyExists {
		t.Fatal("expected legacy quran_assignments table to be dropped by migration 012")
	}
	var badCols int
	if err := pool.QueryRow(t.Context(), `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name IN ('curriculum_tracks', 'curriculum_assignments', 'curriculum_progress_logs')
		  AND (column_name LIKE '%surah%' OR column_name LIKE '%ayah%' OR column_name LIKE '%tajweed%' OR column_name LIKE '%quran%')
	`).Scan(&badCols); err != nil {
		t.Fatalf("check core columns: %v", err)
	}
	if badCols != 0 {
		t.Fatalf("expected 0 Quran-specific columns in Core LMS tables, found %d", badCols)
	}

	// Register Academy A & Academy B.
	regAc := func(name, slug string) (uuid.UUID, string) {
		r := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"`+name+`","slug":"`+slug+`"}`)
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("register %s: got %d", slug, r.StatusCode)
		}
		var ac academycontracts.AcademyView
		if err := json.NewDecoder(r.Body).Decode(&ac); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return uuid.MustParse(ac.ID), slug + ".etkan.com"
	}
	acAID, hostA := regAc("LMS Academy A", "lms-a")
	acBID, _ := regAc("LMS Academy B", "lms-b")

	seedMember := func(orgID uuid.UUID, email, role string, primaryGuardianID *uuid.UUID) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if primaryGuardianID != nil {
			uname := "child_" + uid.String()[:8]
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, is_child, child_org_id, username, pin_hash, primary_guardian_id, first_name, last_name, status) VALUES ($1,true,$2,$3,'h',$4,'C','S','active')`, uid, orgID, uname, *primaryGuardianID); err != nil {
				t.Fatalf("insert child: %v", err)
			}
		} else {
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
				t.Fatalf("insert user: %v", err)
			}
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		if err := a.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		userType := "tenant_user"
		if primaryGuardianID != nil {
			userType = "child_profile"
		}
		tok, err := a.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: userType})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, teacherATok := seedMember(acAID, "ta@lms-a.etkan.com", "teacher", nil)
	_, teacherBTok := seedMember(acAID, "tb@lms-a.etkan.com", "teacher", nil)
	guardianID, guardianTok := seedMember(acAID, "g@lms-a.etkan.com", "guardian", nil)
	childID, childTok := seedMember(acAID, "", "student", &guardianID)
	_, otherStudentTok := seedMember(acAID, "s2@lms-a.etkan.com", "student", nil)
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship) VALUES ($1,$2,$3,'parent')`, acAID, guardianID, childID); err != nil {
		t.Fatalf("link guardian: %v", err)
	}

	// 2. List subjects -> returns quran & arabic.
	subjResp := doReq(hostA, http.MethodGet, "/api/v1/academy/curriculum/subjects", childTok, "")
	var subjBody struct {
		Subjects []currdomain.Subject `json:"subjects"`
	}
	if err := json.NewDecoder(subjResp.Body).Decode(&subjBody); err != nil {
		t.Fatalf("decode subjects: %v", err)
	}
	subjResp.Body.Close()
	if subjResp.StatusCode != http.StatusOK || len(subjBody.Subjects) < 2 {
		t.Fatalf("expected >=2 seeded subjects, got status=%d subjects=%+v", subjResp.StatusCode, subjBody.Subjects)
	}

	// 3. Student cannot author progress logs (403).
	deny := doReq(hostA, http.MethodPost, "/api/v1/academy/curriculum/progress-logs", childTok, `{"subject_code":"quran","student_id":"`+childID.String()+`","extension":{"track_mode":"memorization","new_memorization":{"surah":1,"from_ayah":1,"to_ayah":7}}}`)
	deny.Body.Close()
	if deny.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student log creation -> 403, got %d", deny.StatusCode)
	}

	// 4. Validation rejections (bad surah 115, bad rating 6, unsafe voice ref, bad Arabic skill score 105).
	for _, tc := range []struct{ label, body string }{
		{"surah 115", `{"subject_code":"quran","student_id":"` + childID.String() + `","extension":{"track_mode":"memorization","new_memorization":{"surah":115,"from_ayah":1,"to_ayah":5}}}`},
		{"rating 6", `{"subject_code":"quran","student_id":"` + childID.String() + `","evaluation_rating":6,"extension":{"track_mode":"memorization","new_memorization":{"surah":67,"from_ayah":1,"to_ayah":5}}}`},
		{"javascript voice ref", `{"subject_code":"quran","student_id":"` + childID.String() + `","voice_note_ref":"javascript:alert(1)","extension":{"track_mode":"memorization","new_memorization":{"surah":67,"from_ayah":1,"to_ayah":5}}}`},
		{"arabic score 105", `{"subject_code":"arabic","student_id":"` + childID.String() + `","extension":{"level_name":"L1","unit_name":"U1","lesson_name":"D1","reading_score":105}}`},
	} {
		r := doReq(hostA, http.MethodPost, "/api/v1/academy/curriculum/progress-logs", teacherATok, tc.body)
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected %s -> 400, got %d", tc.label, r.StatusCode)
		}
	}

	// 5. Save valid 3-part Quran Recitation Log + Arabic Progress Log.
	quranPayload := `{
		"subject_code": "quran",
		"student_id": "` + childID.String() + `",
		"evaluation_rating": 5,
		"notes": "أداء ممتاز في الحفظ",
		"voice_note_ref": "https://cdn.etkan.com/voice/sura67.webm",
		"extension": {
			"track_mode": "memorization",
			"new_memorization": {"surah": 67, "from_ayah": 1, "to_ayah": 5},
			"recent_review": {"surah": 66, "from_ayah": 1, "to_ayah": 12},
			"old_review": {"surah": 1, "from_ayah": 1, "to_ayah": 7},
			"tajweed_notes": "إدغام بغنة سليم"
		}
	}`
	qResp := doReq(hostA, http.MethodPost, "/api/v1/academy/curriculum/progress-logs", teacherATok, quranPayload)
	var qLog currdomain.ProgressLog
	if err := json.NewDecoder(qResp.Body).Decode(&qLog); err != nil {
		t.Fatalf("decode quran log: %v", err)
	}
	qResp.Body.Close()
	if qResp.StatusCode != http.StatusCreated || qLog.SubjectCode != "quran" {
		t.Fatalf("expected 201 quran log, got %d %+v", qResp.StatusCode, qLog)
	}

	arabicPayload := `{
		"subject_code": "arabic",
		"student_id": "` + childID.String() + `",
		"evaluation_rating": 4,
		"notes": "تقدم ملحوظ في المحادثة",
		"extension": {
			"level_name": "المستوى الأول",
			"unit_name": "الوحدة الثانية",
			"lesson_name": "الدرس الأول: الأسرة",
			"reading_score": 92,
			"listening_score": 88,
			"speaking_score": 84,
			"writing_score": 90,
			"vocab_items": [{"word": "أب", "meaning": "father", "mastered": true}],
			"grammar_rule": "المبتدأ والخبر"
		}
	}`
	aResp := doReq(hostA, http.MethodPost, "/api/v1/academy/curriculum/progress-logs", teacherATok, arabicPayload)
	aResp.Body.Close()
	if aResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 arabic log, got %d", aResp.StatusCode)
	}

	// 6. Both Student AND linked Guardian immediately see both logs.
	for _, tc := range []struct{ label, tok string }{
		{"student", childTok},
		{"guardian", guardianTok},
	} {
		lr := doReq(hostA, http.MethodGet, "/api/v1/academy/curriculum/progress-logs?student_id="+childID.String(), tc.tok, "")
		var body struct {
			ProgressLogs []currdomain.ProgressLog `json:"progress_logs"`
		}
		if err := json.NewDecoder(lr.Body).Decode(&body); err != nil {
			t.Fatalf("decode %s logs: %v", tc.label, err)
		}
		lr.Body.Close()
		if lr.StatusCode != http.StatusOK || len(body.ProgressLogs) != 2 {
			t.Fatalf("expected %s to see 2 progress logs, got status=%d count=%d", tc.label, lr.StatusCode, len(body.ProgressLogs))
		}
	}

	// 7. Unrelated Teacher B sees 0 logs authored by Teacher A; another Student gets 403 requesting child's logs.
	tbResp := doReq(hostA, http.MethodGet, "/api/v1/academy/curriculum/progress-logs", teacherBTok, "")
	var tbBody struct {
		ProgressLogs []currdomain.ProgressLog `json:"progress_logs"`
	}
	if err := json.NewDecoder(tbResp.Body).Decode(&tbBody); err != nil {
		t.Fatalf("decode tb logs: %v", err)
	}
	tbResp.Body.Close()
	if len(tbBody.ProgressLogs) != 0 {
		t.Fatalf("expected teacher B to see 0 of teacher A's logs, got %d", len(tbBody.ProgressLogs))
	}
	s2Deny := doReq(hostA, http.MethodGet, "/api/v1/academy/curriculum/progress-logs?student_id="+childID.String(), otherStudentTok, "")
	s2Deny.Body.Close()
	if s2Deny.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unrelated student read -> 403, got %d", s2Deny.StatusCode)
	}

	// 8. Cross-Academy RLS isolation under SET LOCAL ROLE etkan_app.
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
	var logCount, qCount, arCount int
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM curriculum_progress_logs`).Scan(&logCount); err != nil {
		t.Fatalf("scan progress logs: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM curriculum_quran_recitation_logs`).Scan(&qCount); err != nil {
		t.Fatalf("scan quran logs: %v", err)
	}
	if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM curriculum_arabic_progress_logs`).Scan(&arCount); err != nil {
		t.Fatalf("scan arabic logs: %v", err)
	}
	if logCount != 0 || qCount != 0 || arCount != 0 {
		t.Fatalf("RLS leak across Academies: core=%d quran=%d arabic=%d", logCount, qCount, arCount)
	}

	// 9. Unlinking Guardian revokes read access immediately.
	if _, err := pool.Exec(t.Context(), `DELETE FROM identity_guardian_children WHERE org_id = $1 AND guardian_user_id = $2 AND child_user_id = $3`, acAID, guardianID, childID); err != nil {
		t.Fatalf("unlink guardian: %v", err)
	}
	afterUnlink := doReq(hostA, http.MethodGet, "/api/v1/academy/curriculum/progress-logs?student_id="+childID.String(), guardianTok, "")
	afterUnlink.Body.Close()
	if afterUnlink.StatusCode != http.StatusForbidden {
		t.Fatalf("expected unlinked guardian read -> 403, got %d", afterUnlink.StatusCode)
	}
}
