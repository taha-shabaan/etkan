package app_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	teachingapp "github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/google/uuid"
)

func TestTeachingClassGroupsSessionsAttendanceAndGiST(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, _ := newTestApp(t, pool)
	client := srv.Client()

	doReq := func(host, method, path, token, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = host
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	reg := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Teaching Academy","slug":"teach-ac"}`)
	if reg.StatusCode != http.StatusCreated {
		t.Fatalf("register academy: got %d", reg.StatusCode)
	}
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(reg.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "teach-ac.etkan.com"

	seed := func(targetOrgID uuid.UUID, email, role string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, targetOrgID, uid); err != nil {
			t.Fatalf("insert membership %s: %v", email, err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), targetOrgID, uid, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: targetOrgID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token %s: %v", email, err)
		}
		return uid, tok
	}

	_, ownerTok := seed(acID, "owner@teach-ac.etkan.com", "owner")
	teacherA, teacherATok := seed(acID, "ta@teach-ac.etkan.com", "teacher")
	teacherB, teacherBTok := seed(acID, "tb@teach-ac.etkan.com", "teacher")
	student1, student1Tok := seed(acID, "s1@teach-ac.etkan.com", "student")
	student2, _ := seed(acID, "s2@teach-ac.etkan.com", "student")

	// 1. Create small-group (max_students=4) for Teacher A (enroll s1 & s2) and 1-on-1 (max_students=1) for Teacher B (enroll s1).
	cgAResp := doReq(host, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"Halaqah Group","subject_code":"quran","teacher_id":"`+teacherA.String()+`","max_students":4}`)
	if cgAResp.StatusCode != http.StatusCreated {
		t.Fatalf("create cgA: got %d", cgAResp.StatusCode)
	}
	var cgA academyapp.ClassGroupView
	if err := json.NewDecoder(cgAResp.Body).Decode(&cgA); err != nil {
		t.Fatalf("decode cgA: %v", err)
	}
	cgAResp.Body.Close()

	cgBResp := doReq(host, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"1-on-1 Arabic","subject_code":"arabic","teacher_id":"`+teacherB.String()+`","max_students":1}`)
	if cgBResp.StatusCode != http.StatusCreated {
		t.Fatalf("create cgB: got %d", cgBResp.StatusCode)
	}
	var cgB academyapp.ClassGroupView
	if err := json.NewDecoder(cgBResp.Body).Decode(&cgB); err != nil {
		t.Fatalf("decode cgB: %v", err)
	}
	cgBResp.Body.Close()

	for _, e := range []struct{ g, s string }{
		{cgA.ID, student1.String()},
		{cgA.ID, student2.String()},
		{cgB.ID, student1.String()},
	} {
		r := doReq(host, http.MethodPost, "/api/v1/academy/class-groups/"+e.g+"/students", ownerTok, `{"student_id":"`+e.s+`"}`)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("enroll %s in %s: got %d", e.s, e.g, r.StatusCode)
		}
	}

	// 2. Teacher A schedules a winter Session (15:00-16:00 UTC) with idempotency_key.
	sessPayload := `{"class_group_id":"` + cgA.ID + `","starts_at":"2027-01-15T15:00:00Z","ends_at":"2027-01-15T16:00:00Z","meeting_url":"https://zoom.us/j/111","idempotency_key":"sess-1"}`
	s1Resp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, sessPayload)
	var sess1 teachingapp.SessionDetailView
	_ = json.NewDecoder(s1Resp.Body).Decode(&sess1)
	s1Resp.Body.Close()
	if s1Resp.StatusCode != http.StatusCreated || len(sess1.Attendance) != 2 {
		t.Fatalf("expected 201 with 2 attendance rows, got %d att=%d", s1Resp.StatusCode, len(sess1.Attendance))
	}

	// Idempotent retry returns the same Session ID.
	s1Retry := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, sessPayload)
	var sess1Retry teachingapp.SessionDetailView
	_ = json.NewDecoder(s1Retry.Body).Decode(&sess1Retry)
	s1Retry.Body.Close()
	if s1Retry.StatusCode != http.StatusCreated || sess1Retry.ID != sess1.ID {
		t.Fatalf("expected idempotent retry to return same session %s, got %s", sess1.ID, sess1Retry.ID)
	}

	// 3. PostgreSQL GiST rejects Teacher A overlap AND Teacher B student1 overlap (409 Conflict).
	teacherOverlap := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-15T15:30:00Z","ends_at":"2027-01-15T16:30:00Z"}`)
	teacherOverlap.Body.Close()
	if teacherOverlap.StatusCode != http.StatusConflict {
		t.Fatalf("expected teacher overlap -> 409 Conflict, got %d", teacherOverlap.StatusCode)
	}

	studentOverlap := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherBTok, `{"class_group_id":"`+cgB.ID+`","starts_at":"2027-01-15T15:30:00Z","ends_at":"2027-01-15T16:30:00Z"}`)
	studentOverlap.Body.Close()
	if studentOverlap.StatusCode != http.StatusConflict {
		t.Fatalf("expected student overlap across ClassGroups -> 409 Conflict, got %d", studentOverlap.StatusCode)
	}

	// Concurrent GiST race on Teacher B scheduling two overlapping slots for cgB: strictly 1 succeeds, 1 conflicts.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var raceCodes []int
	gate := make(chan struct{})
	for _, slot := range []string{
		`{"class_group_id":"` + cgB.ID + `","starts_at":"2027-01-15T17:00:00Z","ends_at":"2027-01-15T18:00:00Z"}`,
		`{"class_group_id":"` + cgB.ID + `","starts_at":"2027-01-15T17:30:00Z","ends_at":"2027-01-15T18:30:00Z"}`,
	} {
		wg.Add(1)
		go func(body string) {
			defer wg.Done()
			<-gate
			r := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherBTok, body)
			r.Body.Close()
			mu.Lock()
			raceCodes = append(raceCodes, r.StatusCode)
			mu.Unlock()
		}(slot)
	}
	close(gate)
	wg.Wait()
	c201, c409 := 0, 0
	for _, code := range raceCodes {
		if code == http.StatusCreated {
			c201++
		} else if code == http.StatusConflict {
			c409++
		}
	}
	if c201 != 1 || c409 != 1 {
		t.Fatalf("expected 1x 201 and 1x 409 on concurrent GiST race, got %v", raceCodes)
	}

	// 4. Marking Student 1 absent keeps group Session active for Student 2!
	markAbsent := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sess1.ID+"/attendance/"+student1.String(), teacherATok, `{"status":"absent","notes":"sick"}`)
	var afterAbsent teachingapp.SessionDetailView
	_ = json.NewDecoder(markAbsent.Body).Decode(&afterAbsent)
	markAbsent.Body.Close()
	if markAbsent.StatusCode != http.StatusOK || afterAbsent.Status != "scheduled" {
		t.Fatalf("expected parent session to stay scheduled, got status=%d sessionStatus=%q", markAbsent.StatusCode, afterAbsent.Status)
	}
	statusByStudent := map[string]string{}
	for _, a := range afterAbsent.Attendance {
		statusByStudent[a.StudentID] = a.Status
	}
	if statusByStudent[student1.String()] != "absent" || statusByStudent[student2.String()] != "scheduled" {
		t.Fatalf("unexpected per-student attendance: %+v", statusByStudent)
	}

	// 5. Teacher B cannot mark attendance or view Teacher A's session (403).
	forbiddenGet := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions/"+sess1.ID, teacherBTok, "")
	forbiddenGet.Body.Close()
	if forbiddenGet.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Teacher B get Teacher A session -> 403, got %d", forbiddenGet.StatusCode)
	}
	forbiddenMark := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sess1.ID+"/attendance/"+student2.String(), teacherBTok, `{"status":"present"}`)
	forbiddenMark.Body.Close()
	if forbiddenMark.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Teacher B mark attendance on Teacher A session -> 403, got %d", forbiddenMark.StatusCode)
	}

	// 6. DST-aware timezone rendering: Student 1 sets America/New_York and schedules winter + summer sessions.
	tzBad := doReq(host, http.MethodPatch, "/api/v1/academy/teaching/timezone", student1Tok, `{"timezone":"Mars/Olympus"}`)
	tzBad.Body.Close()
	if tzBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid timezone -> 400, got %d", tzBad.StatusCode)
	}
	tzSet := doReq(host, http.MethodPatch, "/api/v1/academy/teaching/timezone", student1Tok, `{"timezone":"America/New_York"}`)
	tzSet.Body.Close()
	if tzSet.StatusCode != http.StatusOK {
		t.Fatalf("expected set timezone -> 200, got %d", tzSet.StatusCode)
	}

	summerResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-07-15T15:00:00Z","ends_at":"2027-07-15T16:00:00Z"}`)
	summerResp.Body.Close()
	if summerResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected summer session -> 201, got %d", summerResp.StatusCode)
	}

	listS1 := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions", student1Tok, "")
	var s1Sessions struct {
		Sessions []teachingapp.SessionView `json:"sessions"`
	}
	_ = json.NewDecoder(listS1.Body).Decode(&s1Sessions)
	listS1.Body.Close()
	if listS1.StatusCode != http.StatusOK {
		t.Fatalf("student list sessions: got %d", listS1.StatusCode)
	}
	sawWinterNY, sawSummerNY := false, false
	for _, sv := range s1Sessions.Sessions {
		if sv.StartsAtLocal == "2027-01-15T10:00:00-05:00" {
			sawWinterNY = true
		}
		if sv.StartsAtLocal == "2027-07-15T11:00:00-04:00" {
			sawSummerNY = true
		}
	}
	if !sawWinterNY || !sawSummerNY {
		t.Fatalf("expected DST-aware America/New_York local times, got %+v", s1Sessions.Sessions)
	}

	// 7. Cancelling sess1 frees student1's GiST slot so Teacher B can book that exact slot,
	//    and blocks further attendance updates on the cancelled session (409).
	cancelResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sess1.ID+"/cancel", teacherATok, "")
	cancelResp.Body.Close()
	if cancelResp.StatusCode != http.StatusOK {
		t.Fatalf("expected cancel sess1 -> 200, got %d", cancelResp.StatusCode)
	}
	cancelledAtt := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sess1.ID+"/attendance/"+student2.String(), teacherATok, `{"status":"present"}`)
	cancelledAtt.Body.Close()
	if cancelledAtt.StatusCode != http.StatusConflict {
		t.Fatalf("expected attendance update on cancelled session -> 409, got %d", cancelledAtt.StatusCode)
	}
	rebookB := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherBTok, `{"class_group_id":"`+cgB.ID+`","starts_at":"2027-01-15T15:00:00Z","ends_at":"2027-01-15T16:00:00Z"}`)
	rebookB.Body.Close()
	if rebookB.StatusCode != http.StatusCreated {
		t.Fatalf("expected Teacher B to book slot after sess1 cancellation -> 201, got %d", rebookB.StatusCode)
	}

	// 8. Concurrent idempotent scheduling with identical Idempotency-Key returns the same session without 409.
	idemPayload := `{"class_group_id":"` + cgA.ID + `","starts_at":"2027-01-16T15:00:00Z","ends_at":"2027-01-16T16:00:00Z","idempotency_key":"race-idem-1"}`
	var idemWG sync.WaitGroup
	var idemIDs []string
	idemGate := make(chan struct{})
	for i := 0; i < 2; i++ {
		idemWG.Add(1)
		go func() {
			defer idemWG.Done()
			<-idemGate
			r := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, idemPayload)
			defer r.Body.Close()
			if r.StatusCode != http.StatusCreated {
				t.Errorf("concurrent idempotent schedule: got %d", r.StatusCode)
				return
			}
			var v teachingapp.SessionDetailView
			if err := json.NewDecoder(r.Body).Decode(&v); err == nil {
				mu.Lock()
				idemIDs = append(idemIDs, v.ID)
				mu.Unlock()
			}
		}()
	}
	close(idemGate)
	idemWG.Wait()
	if len(idemIDs) != 2 || idemIDs[0] != idemIDs[1] {
		t.Fatalf("expected 2 identical session IDs on concurrent idempotency race, got %v", idemIDs)
	}

	// 9. Cross-Academy RLS isolation returns 404 for Academy B accessing Academy A's ClassGroup or Session.
	regB := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Other Academy","slug":"other-ac"}`)
	if regB.StatusCode != http.StatusCreated {
		t.Fatalf("register other academy: got %d", regB.StatusCode)
	}
	var acB academycontracts.AcademyView
	if err := json.NewDecoder(regB.Body).Decode(&acB); err != nil {
		t.Fatalf("decode other academy: %v", err)
	}
	regB.Body.Close()
	_, ownerBTok := seed(uuid.MustParse(acB.ID), "owner@other-ac.etkan.com", "owner")

	crossGet := doReq("other-ac.etkan.com", http.MethodGet, "/api/v1/academy/teaching/sessions/"+sess1.ID, ownerBTok, "")
	crossGet.Body.Close()
	if crossGet.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cross-academy get session -> 404, got %d", crossGet.StatusCode)
	}
	crossSched := doReq("other-ac.etkan.com", http.MethodPost, "/api/v1/academy/teaching/sessions", ownerBTok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-17T15:00:00Z","ends_at":"2027-01-17T16:00:00Z"}`)
	crossSched.Body.Close()
	if crossSched.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cross-academy schedule on foreign class group -> 404, got %d", crossSched.StatusCode)
	}

	// 10. Inactive ClassGroup rejects session scheduling with 409 Conflict, and outbox records teaching events.
	if _, err := pool.Exec(t.Context(), `UPDATE academy_class_groups SET status = 'archived' WHERE org_id = $1 AND id = $2`, acID, uuid.MustParse(cgA.ID)); err != nil {
		t.Fatalf("archive cgA: %v", err)
	}
	inactiveSched := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-01-18T15:00:00Z","ends_at":"2027-01-18T16:00:00Z"}`)
	inactiveSched.Body.Close()
	if inactiveSched.StatusCode != http.StatusConflict {
		t.Fatalf("expected inactive class group -> 409, got %d", inactiveSched.StatusCode)
	}

	var outboxCount int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox_events WHERE org_id = $1 AND event_type LIKE 'teaching.%'`, acID).Scan(&outboxCount); err != nil {
		t.Fatalf("query outbox_events: %v", err)
	}
	if outboxCount < 3 {
		t.Fatalf("expected teaching outbox events persisted, got %d", outboxCount)
	}
}
