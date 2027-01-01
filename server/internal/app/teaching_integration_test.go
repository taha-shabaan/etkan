package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	teachingapp "github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/domain/event"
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

type failOnEventTypeOutbox struct {
	outbox.Store
	failType string
}

func (f *failOnEventTypeOutbox) Append(ctx context.Context, aggregateType string, events ...event.Event) error {
	for _, evt := range events {
		if evt != nil && evt.EventType() == f.failType {
			return errors.New("simulated outbox failure")
		}
	}
	return f.Store.Append(ctx, aggregateType, events...)
}

func TestTeachingReviewFindingsAndEdgeCases(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	realOutbox := outbox.NewPostgresStore(pool)
	flakyOutbox := &failOnEventTypeOutbox{Store: realOutbox, failType: "teaching.session.scheduled"}
	application, srv, clk := newTestAppWithOutbox(t, pool, flakyOutbox)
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

	reg := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Edge Academy","slug":"edge-ac"}`)
	if reg.StatusCode != http.StatusCreated {
		t.Fatalf("register academy: got %d", reg.StatusCode)
	}
	var ac academycontracts.AcademyView
	if err := json.NewDecoder(reg.Body).Decode(&ac); err != nil {
		t.Fatalf("decode academy: %v", err)
	}
	reg.Body.Close()
	acID := uuid.MustParse(ac.ID)
	host := "edge-ac.etkan.com"

	// Standards #1: Facade returns contracts.ErrClassGroupNotFound on malformed IDs too.
	if _, err := application.Academy.Facade().GetClassGroupSnapshot(t.Context(), "not-a-uuid", uuid.NewString()); !errors.Is(err, academycontracts.ErrClassGroupNotFound) {
		t.Fatalf("expected contracts.ErrClassGroupNotFound for malformed academyID, got %v", err)
	}
	if _, err := application.Academy.Facade().GetClassGroupSnapshot(t.Context(), ac.ID, "not-a-uuid"); !errors.Is(err, academycontracts.ErrClassGroupNotFound) {
		t.Fatalf("expected contracts.ErrClassGroupNotFound for malformed groupID, got %v", err)
	}

	seed := func(orgID uuid.UUID, email string, roles ...string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1,$2,'h','U','T','active')`, uid, email); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1,$2,'active')`, orgID, uid); err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		for _, role := range roles {
			if err := application.Academy.AssignRoleByCode(t.Context(), orgID, uid, role); err != nil {
				t.Fatalf("assign role %s: %v", role, err)
			}
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: orgID, UserType: "tenant_user"})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerTok := seed(acID, "owner@edge-ac.etkan.com", "owner")
	teacherA, teacherATok := seed(acID, "ta@edge-ac.etkan.com", "teacher")
	dualUser, dualTok := seed(acID, "dual@edge-ac.etkan.com", "teacher", "student")
	student1, student1Tok := seed(acID, "s1@edge-ac.etkan.com", "student")

	createGroup := func(name, subject string, teacher uuid.UUID, max int) academyapp.ClassGroupView {
		r := doReq(host, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"`+name+`","subject_code":"`+subject+`","teacher_id":"`+teacher.String()+`","max_students":`+string(rune('0'+max))+`}`)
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
	enroll := func(gid string, sid uuid.UUID) {
		r := doReq(host, http.MethodPost, "/api/v1/academy/class-groups/"+gid+"/students", ownerTok, `{"student_id":"`+sid.String()+`"}`)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("enroll %s in %s: got %d", sid, gid, r.StatusCode)
		}
	}

	cgA := createGroup("Group A", "quran", teacherA, 3)
	cgDual := createGroup("Dual Group", "arabic", dualUser, 2)
	enroll(cgA.ID, student1)
	enroll(cgA.ID, dualUser) // dualUser is a student in Teacher A's group AND teaches cgDual!
	enroll(cgDual.ID, student1)

	// 1. Outbox failure rolls back session creation completely (zero orphan rows).
	rbResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-02-01T15:00:00Z","ends_at":"2027-02-01T16:00:00Z"}`)
	rbResp.Body.Close()
	if rbResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 when outbox fails, got %d", rbResp.StatusCode)
	}
	listAfterRB := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions", ownerTok, "")
	var rbList struct {
		Sessions []teachingapp.SessionView `json:"sessions"`
	}
	if err := json.NewDecoder(listAfterRB.Body).Decode(&rbList); err != nil {
		t.Fatalf("decode list after rollback: %v", err)
	}
	listAfterRB.Body.Close()
	if len(rbList.Sessions) != 0 {
		t.Fatalf("expected 0 orphan sessions after outbox rollback, got %d", len(rbList.Sessions))
	}
	flakyOutbox.failType = ""

	// 2. Malformed JSON & invalid UUIDs return 400; student denied scheduling/attendance (403).
	badJSON := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{bad`)
	badJSON.Body.Close()
	if badJSON.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", badJSON.StatusCode)
	}
	badUUID := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions/not-a-uuid", teacherATok, "")
	badUUID.Body.Close()
	if badUUID.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed session UUID, got %d", badUUID.StatusCode)
	}
	studentSched := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", student1Tok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-02-01T15:00:00Z","ends_at":"2027-02-01T16:00:00Z"}`)
	studentSched.Body.Close()
	if studentSched.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student schedule -> 403, got %d", studentSched.StatusCode)
	}

	// 3. Schedule Session A (with idem-edge) and verify mismatched payload returns 409.
	sAResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-02-01T15:00:00Z","ends_at":"2027-02-01T16:00:00Z","idempotency_key":"idem-edge"}`)
	var sA teachingapp.SessionDetailView
	if err := json.NewDecoder(sAResp.Body).Decode(&sA); err != nil {
		t.Fatalf("decode sA: %v", err)
	}
	sAResp.Body.Close()
	if sAResp.StatusCode != http.StatusCreated {
		t.Fatalf("schedule sA: got %d", sAResp.StatusCode)
	}
	mismatch := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-02-02T15:00:00Z","ends_at":"2027-02-02T16:00:00Z","idempotency_key":"idem-edge"}`)
	mismatch.Body.Close()
	if mismatch.StatusCode != http.StatusConflict {
		t.Fatalf("expected mismatched idempotency payload -> 409, got %d", mismatch.StatusCode)
	}

	// Student denied marking attendance (403).
	studentAtt := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sA.ID+"/attendance/"+student1.String(), student1Tok, `{"status":"present"}`)
	studentAtt.Body.Close()
	if studentAtt.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student mark attendance -> 403, got %d", studentAtt.StatusCode)
	}

	// 4. Lifecycle: start -> live -> attendance (clock-verified!) -> complete -> attendance blocked (409).
	clk.Advance(15 * time.Minute)
	expectedMarkedAt := clk.Now().UTC()

	earlyComplete := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sA.ID+"/complete", teacherATok, "")
	earlyComplete.Body.Close()
	if earlyComplete.StatusCode != http.StatusConflict {
		t.Fatalf("expected complete before start -> 409, got %d", earlyComplete.StatusCode)
	}
	startResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sA.ID+"/start", teacherATok, "")
	var started teachingapp.SessionView
	_ = json.NewDecoder(startResp.Body).Decode(&started)
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusOK || started.Status != "live" {
		t.Fatalf("expected start -> 200 live, got %d %q", startResp.StatusCode, started.Status)
	}
	repeatStart := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sA.ID+"/start", teacherATok, "")
	repeatStart.Body.Close()
	if repeatStart.StatusCode != http.StatusConflict {
		t.Fatalf("expected repeat start -> 409, got %d", repeatStart.StatusCode)
	}
	markLive := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sA.ID+"/attendance/"+student1.String(), teacherATok, `{"status":"present"}`)
	var afterMark teachingapp.SessionDetailView
	_ = json.NewDecoder(markLive.Body).Decode(&afterMark)
	markLive.Body.Close()
	if markLive.StatusCode != http.StatusOK {
		t.Fatalf("mark attendance while live: got %d", markLive.StatusCode)
	}
	sawClock := false
	for _, a := range afterMark.Attendance {
		if a.StudentID == student1.String() && a.MarkedAt != nil && a.MarkedAt.UTC().Equal(expectedMarkedAt) {
			sawClock = true
		}
	}
	if !sawClock {
		t.Fatalf("expected marked_at=%s from injected FakeClock, got %+v", expectedMarkedAt, afterMark.Attendance)
	}
	compResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sA.ID+"/complete", teacherATok, "")
	var completed teachingapp.SessionView
	_ = json.NewDecoder(compResp.Body).Decode(&completed)
	compResp.Body.Close()
	if compResp.StatusCode != http.StatusOK || completed.Status != "completed" {
		t.Fatalf("expected complete -> 200 completed, got %d %q", compResp.StatusCode, completed.Status)
	}
	markClosed := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sA.ID+"/attendance/"+dualUser.String(), teacherATok, `{"status":"absent"}`)
	markClosed.Body.Close()
	if markClosed.StatusCode != http.StatusConflict {
		t.Fatalf("expected attendance on completed session -> 409, got %d", markClosed.StatusCode)
	}

	// 5. Dual-role (teacher + student) ListSessions returns BOTH taught and enrolled sessions.
	sDualResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", dualTok, `{"class_group_id":"`+cgDual.ID+`","starts_at":"2027-02-03T15:00:00Z","ends_at":"2027-02-03T16:00:00Z"}`)
	var sDual teachingapp.SessionDetailView
	_ = json.NewDecoder(sDualResp.Body).Decode(&sDual)
	sDualResp.Body.Close()
	if sDualResp.StatusCode != http.StatusCreated {
		t.Fatalf("schedule sDual: got %d", sDualResp.StatusCode)
	}
	dualListResp := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions", dualTok, "")
	var dualList struct {
		Sessions []teachingapp.SessionView `json:"sessions"`
	}
	_ = json.NewDecoder(dualListResp.Body).Decode(&dualList)
	dualListResp.Body.Close()
	if len(dualList.Sessions) != 2 {
		t.Fatalf("expected dual-role user to see both taught & enrolled sessions (2), got %d", len(dualList.Sessions))
	}

	// 6. Marking absent frees student slot; re-marking present after overlap fails with 409.
	sSlotResp := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", teacherATok, `{"class_group_id":"`+cgA.ID+`","starts_at":"2027-02-04T15:00:00Z","ends_at":"2027-02-04T16:00:00Z"}`)
	var sSlot teachingapp.SessionDetailView
	_ = json.NewDecoder(sSlotResp.Body).Decode(&sSlot)
	sSlotResp.Body.Close()
	if sSlotResp.StatusCode != http.StatusCreated {
		t.Fatalf("schedule sSlot: got %d", sSlotResp.StatusCode)
	}
	rAbs := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sSlot.ID+"/attendance/"+student1.String(), teacherATok, `{"status":"absent"}`)
	rAbs.Body.Close()
	if rAbs.StatusCode != http.StatusOK {
		t.Fatalf("mark absent: got %d", rAbs.StatusCode)
	}
	sOverlap := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions", dualTok, `{"class_group_id":"`+cgDual.ID+`","starts_at":"2027-02-04T15:00:00Z","ends_at":"2027-02-04T16:00:00Z"}`)
	sOverlap.Body.Close()
	if sOverlap.StatusCode != http.StatusCreated {
		t.Fatalf("expected absent student free to book overlapping session, got %d", sOverlap.StatusCode)
	}
	revertPresent := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sSlot.ID+"/attendance/"+student1.String(), teacherATok, `{"status":"present"}`)
	revertPresent.Body.Close()
	if revertPresent.StatusCode != http.StatusConflict {
		t.Fatalf("expected reverting absent->present over overlap -> 409, got %d", revertPresent.StatusCode)
	}

	// 7. Concurrent CancelSession vs MarkStudentAttendance (FOR UPDATE): never leaves present inside cancelled session.
	var raceWG sync.WaitGroup
	raceGate := make(chan struct{})
	raceWG.Add(2)
	go func() {
		defer raceWG.Done()
		<-raceGate
		r := doReq(host, http.MethodPost, "/api/v1/academy/teaching/sessions/"+sSlot.ID+"/cancel", teacherATok, "")
		r.Body.Close()
	}()
	go func() {
		defer raceWG.Done()
		<-raceGate
		r := doReq(host, http.MethodPut, "/api/v1/academy/teaching/sessions/"+sSlot.ID+"/attendance/"+dualUser.String(), teacherATok, `{"status":"present"}`)
		r.Body.Close()
	}()
	close(raceGate)
	raceWG.Wait()
	finalResp := doReq(host, http.MethodGet, "/api/v1/academy/teaching/sessions/"+sSlot.ID, teacherATok, "")
	var finalView teachingapp.SessionDetailView
	_ = json.NewDecoder(finalResp.Body).Decode(&finalView)
	finalResp.Body.Close()
	if finalView.Status == "cancelled" {
		for _, a := range finalView.Attendance {
			if a.Status == "present" {
				t.Fatalf("race bug: attendance row %s left present inside cancelled session", a.StudentID)
			}
		}
	}

	// 8. Composite FK on marked_by rejects foreign-Academy user IDs at PostgreSQL level.
	regOther := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Foreign Academy","slug":"foreign-ac"}`)
	var acOther academycontracts.AcademyView
	_ = json.NewDecoder(regOther.Body).Decode(&acOther)
	regOther.Body.Close()
	foreignUser, _ := seed(uuid.MustParse(acOther.ID), "foreign@foreign-ac.etkan.com", "owner")
	if _, err := pool.Exec(t.Context(), `UPDATE teaching_session_attendance SET marked_by = $1 WHERE org_id = $2 AND session_id = $3 AND student_id = $4`, foreignUser, acID, uuid.MustParse(sA.ID), student1); err == nil {
		t.Fatalf("expected composite FK on (org_id, marked_by) to reject foreign-Academy user")
	}
}
