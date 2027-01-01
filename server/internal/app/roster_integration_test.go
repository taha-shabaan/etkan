package app_test

import (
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
	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	academydomain "github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestTeacherIsolationOversightDeactivationAndReassignment(t *testing.T) {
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

	registerAcademy := func(name, slug string) academycontracts.AcademyView {
		t.Helper()
		resp := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"`+name+`","slug":"`+slug+`"}`)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register academy %s: got %d", slug, resp.StatusCode)
		}
		var view academycontracts.AcademyView
		if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
			t.Fatalf("decode academy: %v", err)
		}
		return view
	}

	seedMember := func(academyID uuid.UUID, email, first, last, roleCode string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'hash', $3, $4, 'active')`,
			uid, email, first, last,
		); err != nil {
			t.Fatalf("seed user %s: %v", email, err)
		}
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, 'active')`,
			academyID, uid,
		); err != nil {
			t.Fatalf("seed membership %s: %v", email, err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), academyID, uid, roleCode); err != nil {
			t.Fatalf("assign role %s to %s: %v", roleCode, email, err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{
			UserID:   uid,
			TenantID: academyID,
			UserType: "tenant_user",
		})
		if err != nil {
			t.Fatalf("issue token %s: %v", email, err)
		}
		return uid, tok
	}

	// Register two Academies to verify cross-Academy RLS isolation as well.
	acA := registerAcademy("Al Noor Academy", "alnoor")
	acB := registerAcademy("Al Huda Academy", "alhuda")
	acAID := uuid.MustParse(acA.ID)
	acBID := uuid.MustParse(acB.ID)
	hostA := "alnoor.etkan.com"
	hostB := "alhuda.etkan.com"

	ownerID, ownerTok := seedMember(acAID, "owner@alnoor.etkan.com", "Omar", "Farooq", "owner")
	managerID, managerTok := seedMember(acAID, "manager@alnoor.etkan.com", "Tariq", "Hassan", "manager")
	teacherAID, teacherATok := seedMember(acAID, "teacher-a@alnoor.etkan.com", "Ahmad", "Ali", "teacher")
	teacherBID, teacherBTok := seedMember(acAID, "teacher-b@alnoor.etkan.com", "Youssef", "Noor", "teacher")
	student1ID, student1Tok := seedMember(acAID, "student-1@alnoor.etkan.com", "Zaid", "Khaled", "student")
	student2ID, _ := seedMember(acAID, "student-2@alnoor.etkan.com", "Bilal", "Saad", "student")
	_, ownerBTok := seedMember(acBID, "owner@alhuda.etkan.com", "Other", "Owner", "owner")

	// 1. Manager invites a new Teacher (Teacher C) and Teacher A cannot invite Teachers.
	invForbidden := doReq(hostA, http.MethodPost, "/api/v1/academy/identity/invitations", teacherATok, `{"role_code":"teacher","invited_email":"teacher-c@alnoor.etkan.com"}`)
	invForbidden.Body.Close()
	if invForbidden.StatusCode != http.StatusForbidden {
		t.Fatalf("expected teacher invite by Teacher A -> 403, got %d", invForbidden.StatusCode)
	}
	invResp := doReq(hostA, http.MethodPost, "/api/v1/academy/identity/invitations", managerTok, `{"role_code":"teacher","invited_email":"teacher-c@alnoor.etkan.com"}`)
	var invPayload struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(invResp.Body).Decode(&invPayload)
	invResp.Body.Close()
	if invResp.StatusCode != http.StatusCreated || invPayload.Code == "" {
		t.Fatalf("expected manager teacher invite -> 201 with code, got %d", invResp.StatusCode)
	}
	joinResp := doReq(hostA, http.MethodPost, "/api/v1/academy/identity/join/"+invPayload.Code, "", `{"email":"teacher-c@alnoor.etkan.com","password":"StrongPassword1!","first_name":"Karim","last_name":"Mansour"}`)
	var joinPayload struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.NewDecoder(joinResp.Body).Decode(&joinPayload)
	joinResp.Body.Close()
	if joinResp.StatusCode != http.StatusCreated || joinPayload.User.ID == "" {
		t.Fatalf("expected Teacher C join -> 201, got %d", joinResp.StatusCode)
	}

	// 2. Manager creates ClassGroups for Teacher A (max=1) and Teacher B (max=3).
	badGroupResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", managerTok, `{"name":"Invalid Teacher","teacher_id":"`+student1ID.String()+`","max_students":2}`)
	badGroupResp.Body.Close()
	if badGroupResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected non-teacher group creation -> 400, got %d", badGroupResp.StatusCode)
	}
	teacherCreateResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", teacherATok, `{"name":"Unauthorized","teacher_id":"`+teacherAID.String()+`","max_students":1}`)
	teacherCreateResp.Body.Close()
	if teacherCreateResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Teacher A create class-group -> 403, got %d", teacherCreateResp.StatusCode)
	}

	cgAResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", managerTok, `{"name":"حلقة الفجر","subject_code":"quran","teacher_id":"`+teacherAID.String()+`","max_students":1}`)
	var cgA academyapp.ClassGroupView
	_ = json.NewDecoder(cgAResp.Body).Decode(&cgA)
	cgAResp.Body.Close()
	if cgAResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected create cgA -> 201, got %d", cgAResp.StatusCode)
	}

	cgBResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", ownerTok, `{"name":"Arabic Basics","subject_code":"arabic","teacher_id":"`+teacherBID.String()+`","max_students":3}`)
	var cgB academyapp.ClassGroupView
	_ = json.NewDecoder(cgBResp.Body).Decode(&cgB)
	cgBResp.Body.Close()
	if cgBResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected create cgB -> 201, got %d", cgBResp.StatusCode)
	}

	// 3. Enroll Student 1 in cgA (idempotent repeat + capacity enforcement for Student 2) and Student 2 in cgB.
	enroll1 := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/students", managerTok, `{"student_id":"`+student1ID.String()+`"}`)
	enroll1.Body.Close()
	if enroll1.StatusCode != http.StatusOK {
		t.Fatalf("expected enroll student1 -> 200, got %d", enroll1.StatusCode)
	}
	enroll1Dup := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/students", managerTok, `{"student_id":"`+student1ID.String()+`"}`)
	enroll1Dup.Body.Close()
	if enroll1Dup.StatusCode != http.StatusOK {
		t.Fatalf("expected idempotent re-enroll student1 -> 200, got %d", enroll1Dup.StatusCode)
	}
	enrollFull := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/students", managerTok, `{"student_id":"`+student2ID.String()+`"}`)
	enrollFull.Body.Close()
	if enrollFull.StatusCode != http.StatusConflict {
		t.Fatalf("expected full class-group -> 409, got %d", enrollFull.StatusCode)
	}
	enroll2 := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgB.ID+"/students", managerTok, `{"student_id":"`+student2ID.String()+`"}`)
	enroll2.Body.Close()
	if enroll2.StatusCode != http.StatusOK {
		t.Fatalf("expected enroll student2 in cgB -> 200, got %d", enroll2.StatusCode)
	}

	// 4. Cross-teacher isolation: Teacher A only sees cgA & student1; Teacher B's resources return 403.
	listAGroups := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups", teacherATok, "")
	var teacherAGroups struct {
		ClassGroups []academyapp.ClassGroupView `json:"class_groups"`
	}
	_ = json.NewDecoder(listAGroups.Body).Decode(&teacherAGroups)
	listAGroups.Body.Close()
	if listAGroups.StatusCode != http.StatusOK || len(teacherAGroups.ClassGroups) != 1 || teacherAGroups.ClassGroups[0].ID != cgA.ID {
		t.Fatalf("expected Teacher A to see only cgA, got status=%d groups=%+v", listAGroups.StatusCode, teacherAGroups.ClassGroups)
	}

	for _, forbiddenPath := range []string{
		"/api/v1/academy/class-groups?teacher_id=" + teacherBID.String(),
		"/api/v1/academy/class-groups/" + cgB.ID,
		"/api/v1/academy/class-groups/" + cgB.ID + "/students",
		"/api/v1/academy/class-groups/" + cgB.ID + "/reassignments",
		"/api/v1/academy/students/" + student2ID.String(),
		"/api/v1/academy/teachers",
	} {
		r := doReq(hostA, http.MethodGet, forbiddenPath, teacherATok, "")
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected Teacher A GET %s -> 403, got %d", forbiddenPath, r.StatusCode)
		}
	}

	listAStudents := doReq(hostA, http.MethodGet, "/api/v1/academy/students", teacherATok, "")
	var teacherAStudents struct {
		Students []academyapp.StudentView `json:"students"`
	}
	_ = json.NewDecoder(listAStudents.Body).Decode(&teacherAStudents)
	listAStudents.Body.Close()
	if listAStudents.StatusCode != http.StatusOK || len(teacherAStudents.Students) != 1 || teacherAStudents.Students[0].UserID != student1ID.String() {
		t.Fatalf("expected Teacher A to see only student1, got status=%d students=%+v", listAStudents.StatusCode, teacherAStudents.Students)
	}

	// Student role cannot inspect teachers or students lists.
	studentTeachersResp := doReq(hostA, http.MethodGet, "/api/v1/academy/teachers", student1Tok, "")
	studentTeachersResp.Body.Close()
	if studentTeachersResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Student GET /teachers -> 403, got %d", studentTeachersResp.StatusCode)
	}

	// 5. Academy B Owner gets 404 on Academy A's ClassGroup and Student (RLS isolation).
	crossCG := doReq(hostB, http.MethodGet, "/api/v1/academy/class-groups/"+cgA.ID, ownerBTok, "")
	crossCG.Body.Close()
	if crossCG.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cross-academy ClassGroup -> 404, got %d", crossCG.StatusCode)
	}
	crossStu := doReq(hostB, http.MethodGet, "/api/v1/academy/students/"+student1ID.String(), ownerBTok, "")
	crossStu.Body.Close()
	if crossStu.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cross-academy Student -> 404, got %d", crossStu.StatusCode)
	}

	// 6. Academy Owner & Academy Manager oversight: inspect all Teachers (including Teacher C), ClassGroups, and Students.
	for name, tok := range map[string]string{"owner": ownerTok, "manager": managerTok} {
		tResp := doReq(hostA, http.MethodGet, "/api/v1/academy/teachers", tok, "")
		var tPayload struct {
			Teachers []academyapp.TeacherView `json:"teachers"`
		}
		_ = json.NewDecoder(tResp.Body).Decode(&tPayload)
		tResp.Body.Close()
		if tResp.StatusCode != http.StatusOK || len(tPayload.Teachers) != 3 {
			t.Fatalf("expected %s to see 3 teachers, got status=%d len=%d", name, tResp.StatusCode, len(tPayload.Teachers))
		}

		gResp := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups", tok, "")
		var gPayload struct {
			ClassGroups []academyapp.ClassGroupView `json:"class_groups"`
		}
		_ = json.NewDecoder(gResp.Body).Decode(&gPayload)
		gResp.Body.Close()
		if gResp.StatusCode != http.StatusOK || len(gPayload.ClassGroups) != 2 {
			t.Fatalf("expected %s to see 2 class groups, got status=%d len=%d", name, gResp.StatusCode, len(gPayload.ClassGroups))
		}

		sResp := doReq(hostA, http.MethodGet, "/api/v1/academy/students", tok, "")
		var sPayload struct {
			Students []academyapp.StudentView `json:"students"`
		}
		_ = json.NewDecoder(sResp.Body).Decode(&sPayload)
		sResp.Body.Close()
		if sResp.StatusCode != http.StatusOK || len(sPayload.Students) != 2 {
			t.Fatalf("expected %s to see 2 students, got status=%d len=%d", name, sResp.StatusCode, len(sPayload.Students))
		}
	}

	// 7. Granting Teacher A a Custom Role with groups.view_all ONLY allows viewing cgB but NOT leaking its student_ids.
	rolesListResp := doReq(hostA, http.MethodGet, "/api/v1/academy/rbac/roles", ownerTok, "")
	var rolesList struct {
		Roles []academyapp.RoleView `json:"roles"`
	}
	_ = json.NewDecoder(rolesListResp.Body).Decode(&rolesList)
	rolesListResp.Body.Close()
	var teacherRoleID string
	for _, r := range rolesList.Roles {
		if r.Code == academydomain.RoleCodeTeacher {
			teacherRoleID = r.ID
			break
		}
	}

	groupOnlyRoleResp := doReq(hostA, http.MethodPost, "/api/v1/academy/rbac/roles", ownerTok, `{"name":"Group Observer","description":"Groups only","permissions":["groups.view_all"]}`)
	var groupOnlyRole academyapp.RoleView
	_ = json.NewDecoder(groupOnlyRoleResp.Body).Decode(&groupOnlyRole)
	groupOnlyRoleResp.Body.Close()
	if groupOnlyRoleResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected create group-only role -> 201, got %d", groupOnlyRoleResp.StatusCode)
	}
	assignGroupOnlyResp := doReq(hostA, http.MethodPut, "/api/v1/academy/rbac/members/"+teacherAID.String()+"/roles", ownerTok, `{"role_ids":["`+teacherRoleID+`","`+groupOnlyRole.ID+`"]}`)
	assignGroupOnlyResp.Body.Close()
	if assignGroupOnlyResp.StatusCode != http.StatusOK {
		t.Fatalf("expected assign group-only role -> 200, got %d", assignGroupOnlyResp.StatusCode)
	}
	teacherACgBOnly := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgB.ID, teacherATok, "")
	teacherACgBOnly.Body.Close()
	if teacherACgBOnly.StatusCode != http.StatusOK {
		t.Fatalf("expected Teacher A with groups.view_all to view cgB -> 200, got %d", teacherACgBOnly.StatusCode)
	}
	teacherALeakStudents := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgB.ID+"/students", teacherATok, "")
	teacherALeakStudents.Body.Close()
	if teacherALeakStudents.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Teacher A without students.view_all -> 403 on foreign group students, got %d", teacherALeakStudents.StatusCode)
	}

	// Adding students.view_all expands Teacher A's visibility to student2 and cgB students.
	supervisorRoleResp := doReq(hostA, http.MethodPost, "/api/v1/academy/rbac/roles", ownerTok, `{"name":"Academic Supervisor","description":"Read oversight","permissions":["groups.view_all","students.view_all"]}`)
	var supervisorRole academyapp.RoleView
	_ = json.NewDecoder(supervisorRoleResp.Body).Decode(&supervisorRole)
	supervisorRoleResp.Body.Close()
	if supervisorRoleResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected create supervisor role -> 201, got %d", supervisorRoleResp.StatusCode)
	}
	assignSupResp := doReq(hostA, http.MethodPut, "/api/v1/academy/rbac/members/"+teacherAID.String()+"/roles", ownerTok, `{"role_ids":["`+teacherRoleID+`","`+supervisorRole.ID+`"]}`)
	assignSupResp.Body.Close()
	if assignSupResp.StatusCode != http.StatusOK {
		t.Fatalf("expected assign supervisor role -> 200, got %d", assignSupResp.StatusCode)
	}

	teacherAExpanded := doReq(hostA, http.MethodGet, "/api/v1/academy/students/"+student2ID.String(), teacherATok, "")
	teacherAExpanded.Body.Close()
	if teacherAExpanded.StatusCode != http.StatusOK {
		t.Fatalf("expected Teacher A with students.view_all to view student2 -> 200, got %d", teacherAExpanded.StatusCode)
	}
	teacherAExpandedCGStudents := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgB.ID+"/students", teacherATok, "")
	teacherAExpandedCGStudents.Body.Close()
	if teacherAExpandedCGStudents.StatusCode != http.StatusOK {
		t.Fatalf("expected Teacher A with students.view_all to view cgB students -> 200, got %d", teacherAExpandedCGStudents.StatusCode)
	}

	// 8. Owner protection guards on deactivation.
	mgrDeactOwner := doReq(hostA, http.MethodPost, "/api/v1/academy/teachers/"+ownerID.String()+"/deactivate", managerTok, "")
	mgrDeactOwner.Body.Close()
	if mgrDeactOwner.StatusCode != http.StatusForbidden {
		t.Fatalf("expected Manager deactivating Owner -> 403, got %d", mgrDeactOwner.StatusCode)
	}
	selfDeactLastOwner := doReq(hostA, http.MethodPost, "/api/v1/academy/teachers/"+ownerID.String()+"/deactivate", ownerTok, "")
	selfDeactLastOwner.Body.Close()
	if selfDeactLastOwner.StatusCode != http.StatusForbidden {
		t.Fatalf("expected last Owner self-deactivation -> 403, got %d", selfDeactLastOwner.StatusCode)
	}

	// 9. History-preserving deactivation of Teacher A returns active ClassGroups & blocks API access.
	deactResp := doReq(hostA, http.MethodPost, "/api/v1/academy/teachers/"+teacherAID.String()+"/deactivate", managerTok, "")
	var deactResult academyapp.DeactivateTeacherResult
	_ = json.NewDecoder(deactResp.Body).Decode(&deactResult)
	deactResp.Body.Close()
	if deactResp.StatusCode != http.StatusOK || deactResult.Status != "disabled" || len(deactResult.ActiveClassGroups) != 1 || deactResult.ActiveClassGroups[0].ID != cgA.ID {
		t.Fatalf("expected deactivate Teacher A to return cgA, got status=%d res=%+v", deactResp.StatusCode, deactResult)
	}

	// Idempotent repeat deactivation does not fail or duplicate outbox event.
	deactRepeat := doReq(hostA, http.MethodPost, "/api/v1/academy/teachers/"+teacherAID.String()+"/deactivate", managerTok, "")
	deactRepeat.Body.Close()
	if deactRepeat.StatusCode != http.StatusOK {
		t.Fatalf("expected repeat deactivation -> 200, got %d", deactRepeat.StatusCode)
	}
	var deactEventCount int
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM outbox_events WHERE event_type = $1`, academydomain.EventTypeTeacherDeactivated).Scan(&deactEventCount); err != nil {
		t.Fatalf("count deactivated outbox events: %v", err)
	}
	if deactEventCount != 1 {
		t.Fatalf("expected exactly 1 teacher.deactivated event, got %d", deactEventCount)
	}

	// Deactivated Teacher A can no longer access any protected endpoint.
	deactAccess := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups", teacherATok, "")
	deactAccess.Body.Close()
	if deactAccess.StatusCode != http.StatusForbidden {
		t.Fatalf("expected deactivated Teacher A -> 403, got %d", deactAccess.StatusCode)
	}

	// 10. ClassGroup reassignment rejects deactivated target & same teacher, then succeeds to Teacher B.
	reassignSame := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/reassign", managerTok, `{"new_teacher_id":"`+teacherAID.String()+`","reason":"noop"}`)
	reassignSame.Body.Close()
	if reassignSame.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected reassign to deactivated teacher -> 400, got %d", reassignSame.StatusCode)
	}
	reassignSameActive := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgB.ID+"/reassign", managerTok, `{"new_teacher_id":"`+teacherBID.String()+`","reason":"same"}`)
	reassignSameActive.Body.Close()
	if reassignSameActive.StatusCode != http.StatusConflict {
		t.Fatalf("expected reassign to same active teacher -> 409, got %d", reassignSameActive.StatusCode)
	}

	reassignResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+cgA.ID+"/reassign", managerTok, `{"new_teacher_id":"`+teacherBID.String()+`","reason":"Teacher A departed"}`)
	var reassignRes academyapp.ReassignClassGroupResult
	_ = json.NewDecoder(reassignResp.Body).Decode(&reassignRes)
	reassignResp.Body.Close()
	if reassignResp.StatusCode != http.StatusOK {
		t.Fatalf("expected reassign cgA -> 200, got %d", reassignResp.StatusCode)
	}
	if reassignRes.ClassGroup.TeacherID != teacherBID.String() || reassignRes.Reassignment.PreviousTeacherID != teacherAID.String() || reassignRes.Reassignment.ReassignedBy != managerID.String() {
		t.Fatalf("unexpected reassignment result: %+v", reassignRes)
	}

	// Teacher B now owns both cgA & cgB and sees both Student 1 & Student 2!
	teacherBStudentsResp := doReq(hostA, http.MethodGet, "/api/v1/academy/students", teacherBTok, "")
	var teacherBStudents struct {
		Students []academyapp.StudentView `json:"students"`
	}
	_ = json.NewDecoder(teacherBStudentsResp.Body).Decode(&teacherBStudents)
	teacherBStudentsResp.Body.Close()
	if teacherBStudentsResp.StatusCode != http.StatusOK || len(teacherBStudents.Students) != 2 {
		t.Fatalf("expected Teacher B to see 2 students after reassignment, got status=%d len=%d", teacherBStudentsResp.StatusCode, len(teacherBStudents.Students))
	}

	// Immutable reassignment audit trail is preserved and readable by Teacher B.
	auditResp := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgA.ID+"/reassignments", teacherBTok, "")
	var auditPayload struct {
		Reassignments []academyapp.ClassGroupReassignmentView `json:"reassignments"`
	}
	_ = json.NewDecoder(auditResp.Body).Decode(&auditPayload)
	auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK || len(auditPayload.Reassignments) != 1 || auditPayload.Reassignments[0].Reason != "Teacher A departed" {
		t.Fatalf("expected 1 reassignment audit record, got status=%d records=%+v", auditResp.StatusCode, auditPayload.Reassignments)
	}

	// Historical teacher record still exists with disabled status and 0 active groups after reassignment.
	mgrTeachersAfter := doReq(hostA, http.MethodGet, "/api/v1/academy/teachers", managerTok, "")
	var teachersAfter struct {
		Teachers []academyapp.TeacherView `json:"teachers"`
	}
	_ = json.NewDecoder(mgrTeachersAfter.Body).Decode(&teachersAfter)
	mgrTeachersAfter.Body.Close()
	foundDisabled := false
	for _, tv := range teachersAfter.Teachers {
		if tv.UserID == teacherAID.String() && tv.Status == "disabled" && tv.ActiveClassGroupCount == 0 {
			foundDisabled = true
		}
	}
	if !foundDisabled {
		t.Fatalf("expected deactivated Teacher A preserved in roster with 0 active groups, got %+v", teachersAfter.Teachers)
	}
}

type failingOutboxOnReassign struct {
	real outbox.Store
}

func (f failingOutboxOnReassign) Append(ctx context.Context, aggregate string, events ...event.Event) error {
	for _, evt := range events {
		if evt.EventType() == academydomain.EventTypeClassGroupTeacherReassigned {
			return errors.New("simulated outbox outage")
		}
	}
	return f.real.Append(ctx, aggregate, events...)
}

func (f failingOutboxOnReassign) FetchPending(ctx context.Context, limit int) ([]outbox.Record, error) {
	return f.real.FetchPending(ctx, limit)
}

func (f failingOutboxOnReassign) MarkPublished(ctx context.Context, id uuid.UUID, publishedAt time.Time) error {
	return f.real.MarkPublished(ctx, id, publishedAt)
}

func newTestAppWithOutbox(t *testing.T, db *database.Pool, store outbox.Store) (*etkanapp.Application, *httptest.Server, *testkit.FakeClock) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	clk := testkit.NewFakeClock(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC))
	application, err := etkanapp.New(
		etkanapp.Options{BaseDomain: "etkan.com", CORSOrigins: []string{"*"}},
		etkanapp.ExternalPorts{
			DB:      db,
			Clock:   clk,
			Email:   testkit.NewEmailSpy(),
			Storage: testkit.NewStorageSpy(),
			Outbox:  store,
		},
	)
	if err != nil {
		t.Fatalf("bootstrap app with custom outbox: %v", err)
	}
	srv := httptest.NewServer(application.Router)
	t.Cleanup(srv.Close)
	return application, srv, clk
}

func TestReassignClassGroup_RollsBackWhenOutboxFails(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	realOutbox := outbox.NewPostgresStore(pool)
	application, srv, _ := newTestAppWithOutbox(t, pool, failingOutboxOnReassign{real: realOutbox})
	client := srv.Client()

	post := func(host, path, token, body string) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}

	regResp := post("etkan.com", "/api/v1/academies", "", `{"name":"Rollback Academy","slug":"rollback"}`)
	var ac academycontracts.AcademyView
	_ = json.NewDecoder(regResp.Body).Decode(&ac)
	regResp.Body.Close()
	acID := uuid.MustParse(ac.ID)

	seed := func(email, role string) (uuid.UUID, string) {
		uid := uuid.New()
		_, _ = pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'h', 'A', 'B', 'active')`, uid, email)
		_, _ = pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, 'active')`, acID, uid)
		_ = application.Academy.AssignRoleByCode(t.Context(), acID, uid, role)
		tok, _ := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: acID, UserType: "tenant_user"})
		return uid, tok
	}

	_, ownerTok := seed("o@rollback.etkan.com", "owner")
	tA, _ := seed("a@rollback.etkan.com", "teacher")
	tB, _ := seed("b@rollback.etkan.com", "teacher")

	cgResp := post("rollback.etkan.com", "/api/v1/academy/class-groups", ownerTok, `{"name":"Atomic Group","teacher_id":"`+tA.String()+`","max_students":2}`)
	var cg academyapp.ClassGroupView
	_ = json.NewDecoder(cgResp.Body).Decode(&cg)
	cgResp.Body.Close()

	failResp := post("rollback.etkan.com", "/api/v1/academy/class-groups/"+cg.ID+"/reassign", ownerTok, `{"new_teacher_id":"`+tB.String()+`","reason":"should rollback"}`)
	failResp.Body.Close()
	if failResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 on outbox failure, got %d", failResp.StatusCode)
	}

	// Verify ownership remained Teacher A and zero reassignment audit rows persisted.
	getReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/class-groups/"+cg.ID, nil)
	getReq.Host = "rollback.etkan.com"
	getReq.Header.Set("Authorization", "Bearer "+ownerTok)
	getResp, err := client.Do(getReq)
	if err != nil {
		t.Fatalf("GET class-group: %v", err)
	}
	var persisted academyapp.ClassGroupView
	_ = json.NewDecoder(getResp.Body).Decode(&persisted)
	getResp.Body.Close()
	if persisted.TeacherID != tA.String() {
		t.Fatalf("expected teacher_id to roll back to %s, got %s", tA, persisted.TeacherID)
	}
	auditReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/academy/class-groups/"+cg.ID+"/reassignments", nil)
	auditReq.Host = "rollback.etkan.com"
	auditReq.Header.Set("Authorization", "Bearer "+ownerTok)
	auditResp, err := client.Do(auditReq)
	if err != nil {
		t.Fatalf("GET reassignments: %v", err)
	}
	var auditPayload struct {
		Reassignments []academyapp.ClassGroupReassignmentView `json:"reassignments"`
	}
	_ = json.NewDecoder(auditResp.Body).Decode(&auditPayload)
	auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK || len(auditPayload.Reassignments) != 0 {
		t.Fatalf("expected 0 reassignment rows after rollback, got status=%d len=%d", auditResp.StatusCode, len(auditPayload.Reassignments))
	}
}

func TestRosterEdgeCasesConcurrencyPermissionsAndValidation(t *testing.T) {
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

	regA := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Edge Academy A","slug":"edge-a"}`)
	var acA academycontracts.AcademyView
	_ = json.NewDecoder(regA.Body).Decode(&acA)
	regA.Body.Close()
	acAID := uuid.MustParse(acA.ID)

	regB := doReq("etkan.com", http.MethodPost, "/api/v1/academies", "", `{"name":"Edge Academy B","slug":"edge-b"}`)
	var acB academycontracts.AcademyView
	_ = json.NewDecoder(regB.Body).Decode(&acB)
	regB.Body.Close()
	acBID := uuid.MustParse(acB.ID)

	seed := func(academyID uuid.UUID, email, status, roleCode string) (uuid.UUID, string) {
		t.Helper()
		uid := uuid.New()
		_, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'hash', 'User', 'Edge', $3)`, uid, email, status)
		if err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		_, err = pool.Exec(t.Context(), `INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, $3)`, academyID, uid, status)
		if err != nil {
			t.Fatalf("insert membership %s: %v", email, err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), academyID, uid, roleCode); err != nil {
			t.Fatalf("assign role %s: %v", roleCode, err)
		}
		tok, _ := application.TokenManager.IssueAccessToken(security.AccessTokenParams{UserID: uid, TenantID: academyID, UserType: "tenant_user"})
		return uid, tok
	}

	hostA := "edge-a.etkan.com"
	ownerID, ownerTok := seed(acAID, "owner@edge-a.etkan.com", "active", "owner")
	managerID, managerTok := seed(acAID, "manager@edge-a.etkan.com", "active", "manager")
	teacherA, teacherATok := seed(acAID, "teacher-a@edge-a.etkan.com", "active", "teacher")
	invitedTeacher, _ := seed(acAID, "invited-teacher@edge-a.etkan.com", "invited", "teacher")
	disabledStudent, _ := seed(acAID, "disabled-stu@edge-a.etkan.com", "disabled", "student")
	foreignTeacher, _ := seed(acBID, "teacher@edge-b.etkan.com", "active", "teacher")
	foreignStudent, _ := seed(acBID, "student@edge-b.etkan.com", "active", "student")
	_, foreignOwnerTok := seed(acBID, "owner@edge-b.etkan.com", "active", "owner")

	// Seed 4 active students for concurrent capacity race test.
	students := make([]uuid.UUID, 4)
	for i := range students {
		id, _ := seed(acAID, "s"+string(rune('0'+i))+"@edge-a.etkan.com", "active", "student")
		students[i] = id
	}

	// 1. Invited Teacher deactivation must actually persist status='disabled' (not remain 'invited').
	deactInvited := doReq(hostA, http.MethodPost, "/api/v1/academy/teachers/"+invitedTeacher.String()+"/deactivate", managerTok, "")
	deactInvited.Body.Close()
	if deactInvited.StatusCode != http.StatusOK {
		t.Fatalf("expected deactivate invited teacher -> 200, got %d", deactInvited.StatusCode)
	}
	teachersList := doReq(hostA, http.MethodGet, "/api/v1/academy/teachers", ownerTok, "")
	var teachersPayload struct {
		Teachers []academyapp.TeacherView `json:"teachers"`
	}
	_ = json.NewDecoder(teachersList.Body).Decode(&teachersPayload)
	teachersList.Body.Close()
	for _, tv := range teachersPayload.Teachers {
		if tv.UserID == invitedTeacher.String() && tv.Status != "disabled" {
			t.Fatalf("expected invited teacher persisted status='disabled', got %q", tv.Status)
		}
	}

	// 2. Concurrent enrollment on max_students=1 group must allow strictly 1 student (FOR UPDATE lock).
	cgRaceResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", managerTok, `{"name":"1-on-1 Race","teacher_id":"`+teacherA.String()+`","max_students":1}`)
	var cgRace academyapp.ClassGroupView
	_ = json.NewDecoder(cgRaceResp.Body).Decode(&cgRace)
	cgRaceResp.Body.Close()

	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		statusCodes []int
	)
	startGate := make(chan struct{})
	for _, sid := range students {
		wg.Add(1)
		go func(studentID uuid.UUID) {
			defer wg.Done()
			<-startGate
			req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/academy/class-groups/"+cgRace.ID+"/students", strings.NewReader(`{"student_id":"`+studentID.String()+`"}`))
			req.Host = hostA
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+managerTok)
			resp, err := client.Do(req)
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
		}(sid)
	}
	close(startGate)
	wg.Wait()

	okCount, conflictCount := 0, 0
	for _, code := range statusCodes {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		}
	}
	if okCount != 1 || conflictCount != len(students)-1 {
		t.Fatalf("expected 1 success + %d conflicts under concurrent max_students=1 race, got statusCodes=%v", len(students)-1, statusCodes)
	}
	enrolledAfterRace := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgRace.ID+"/students", ownerTok, "")
	var enrolledPayload struct {
		StudentIDs []string `json:"student_ids"`
	}
	_ = json.NewDecoder(enrolledAfterRace.Body).Decode(&enrolledPayload)
	enrolledAfterRace.Body.Close()
	if len(enrolledPayload.StudentIDs) != 1 {
		t.Fatalf("expected strictly 1 student persisted after concurrent race, got %d (%v)", len(enrolledPayload.StudentIDs), enrolledPayload.StudentIDs)
	}

	// 3. ListClassGroupStudentIDs requires BOTH group read permission AND student read permission:
	// A member holding ONLY students.view_all (no groups.view_own/groups.view_all) gets 403.
	rolesResp := doReq(hostA, http.MethodGet, "/api/v1/academy/rbac/roles", ownerTok, "")
	var rolesPayload struct {
		Roles []academyapp.RoleView `json:"roles"`
	}
	_ = json.NewDecoder(rolesResp.Body).Decode(&rolesPayload)
	rolesResp.Body.Close()
	var teacherRoleID, managerRoleID string
	for _, r := range rolesPayload.Roles {
		if r.Code == "teacher" {
			teacherRoleID = r.ID
		}
		if r.Code == "manager" {
			managerRoleID = r.ID
		}
	}

	studentViewOnlyRoleResp := doReq(hostA, http.MethodPost, "/api/v1/academy/rbac/roles", ownerTok, `{"name":"Student Auditor","description":"Only students.view_all","permissions":["students.view_all"]}`)
	var studentViewOnlyRole academyapp.RoleView
	_ = json.NewDecoder(studentViewOnlyRoleResp.Body).Decode(&studentViewOnlyRole)
	studentViewOnlyRoleResp.Body.Close()

	auditorID, auditorTok := seed(acAID, "auditor@edge-a.etkan.com", "active", "student")
	assignAud := doReq(hostA, http.MethodPut, "/api/v1/academy/rbac/members/"+auditorID.String()+"/roles", ownerTok, `{"role_ids":["`+studentViewOnlyRole.ID+`"]}`)
	assignAud.Body.Close()
	if assignAud.StatusCode != http.StatusOK {
		t.Fatalf("assign auditor role: got %d", assignAud.StatusCode)
	}
	leakCheck := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups/"+cgRace.ID+"/students", auditorTok, "")
	leakCheck.Body.Close()
	if leakCheck.StatusCode != http.StatusForbidden {
		t.Fatalf("expected member with students.view_all ONLY (no groups.view_*) -> 403 on class-group students, got %d", leakCheck.StatusCode)
	}

	// 4. Teaching Academy Owner remains visible in GET /teachers even after their ClassGroup is reassigned.
	ownerGroupResp := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups", managerTok, `{"name":"Owner Group","teacher_id":"`+ownerID.String()+`","max_students":3}`)
	var ownerGroup academyapp.ClassGroupView
	_ = json.NewDecoder(ownerGroupResp.Body).Decode(&ownerGroup)
	ownerGroupResp.Body.Close()
	reassignOwnerGroup := doReq(hostA, http.MethodPost, "/api/v1/academy/class-groups/"+ownerGroup.ID+"/reassign", managerTok, `{"new_teacher_id":"`+teacherA.String()+`","reason":"Owner focuses on admin"}`)
	reassignOwnerGroup.Body.Close()
	if reassignOwnerGroup.StatusCode != http.StatusOK {
		t.Fatalf("reassign owner group: got %d", reassignOwnerGroup.StatusCode)
	}
	teachersAfterOwnerReassign := doReq(hostA, http.MethodGet, "/api/v1/academy/teachers", managerTok, "")
	var teachersAfterOwnerPayload struct {
		Teachers []academyapp.TeacherView `json:"teachers"`
	}
	_ = json.NewDecoder(teachersAfterOwnerReassign.Body).Decode(&teachersAfterOwnerPayload)
	teachersAfterOwnerReassign.Body.Close()
	foundOwnerTeacher := false
	for _, tv := range teachersAfterOwnerPayload.Teachers {
		if tv.UserID == ownerID.String() {
			foundOwnerTeacher = true
		}
	}
	if !foundOwnerTeacher {
		t.Fatalf("expected former teaching Owner preserved in GET /teachers history")
	}

	// 5. Authorized Manager granted roles.manage can assign Teacher + Custom Role.
	roleMgrRoleResp := doReq(hostA, http.MethodPost, "/api/v1/academy/rbac/roles", ownerTok, `{"name":"Delegated Role Admin","description":"Allows assigning roles","permissions":["roles.manage"]}`)
	var roleMgrRole academyapp.RoleView
	_ = json.NewDecoder(roleMgrRoleResp.Body).Decode(&roleMgrRole)
	roleMgrRoleResp.Body.Close()
	grantMgr := doReq(hostA, http.MethodPut, "/api/v1/academy/rbac/members/"+managerID.String()+"/roles", ownerTok, `{"role_ids":["`+managerRoleID+`","`+roleMgrRole.ID+`"]}`)
	grantMgr.Body.Close()
	if grantMgr.StatusCode != http.StatusOK {
		t.Fatalf("grant roles.manage to manager: got %d", grantMgr.StatusCode)
	}
	mgrAssign := doReq(hostA, http.MethodPut, "/api/v1/academy/rbac/members/"+teacherA.String()+"/roles", managerTok, `{"role_ids":["`+teacherRoleID+`","`+studentViewOnlyRole.ID+`"]}`)
	mgrAssign.Body.Close()
	if mgrAssign.StatusCode != http.StatusOK {
		t.Fatalf("expected authorized Manager to assign Teacher + Custom Role -> 200, got %d", mgrAssign.StatusCode)
	}

	// 6. Malformed UUIDs, missing IDs, disabled students, foreign-Academy references, and cross-tenant tokens.
	if r := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups", "", ""); r.StatusCode != http.StatusUnauthorized {
		r.Body.Close()
		t.Fatalf("expected unauthenticated -> 401, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(hostA, http.MethodGet, "/api/v1/academy/class-groups", foreignOwnerTok, ""); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("expected foreign tenant JWT -> 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/api/v1/academy/class-groups/not-a-uuid", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/academy/class-groups?teacher_id=bad-uuid", "", http.StatusBadRequest},
		{http.MethodPost, "/api/v1/academy/teachers/not-a-uuid/deactivate", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/academy/students/not-a-uuid", "", http.StatusBadRequest},
		{http.MethodPost, "/api/v1/academy/class-groups", `{"name":"Foreign Teacher","teacher_id":"` + foreignTeacher.String() + `","max_students":2}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/academy/class-groups/" + cgRace.ID + "/students", `{"student_id":"` + disabledStudent.String() + `"}`, http.StatusNotFound},
		{http.MethodPost, "/api/v1/academy/class-groups/" + cgRace.ID + "/students", `{"student_id":"` + foreignStudent.String() + `"}`, http.StatusNotFound},
		{http.MethodGet, "/api/v1/academy/class-groups/" + uuid.New().String(), "", http.StatusNotFound},
		{http.MethodPost, "/api/v1/academy/teachers/" + uuid.New().String() + "/deactivate", "", http.StatusNotFound},
		{http.MethodPost, "/api/v1/academy/class-groups/" + uuid.New().String() + "/reassign", `{"new_teacher_id":"` + teacherA.String() + `"}`, http.StatusNotFound},
		{http.MethodGet, "/api/v1/academy/teachers", teacherATok, http.StatusForbidden},
	} {
		tok := ownerTok
		if tc.want == http.StatusForbidden && tc.path == "/api/v1/academy/teachers" {
			tok = teacherATok
		}
		resp := doReq(hostA, tc.method, tc.path, tok, tc.body)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("%s %s -> expected %d, got %d", tc.method, tc.path, tc.want, resp.StatusCode)
		}
	}
}
