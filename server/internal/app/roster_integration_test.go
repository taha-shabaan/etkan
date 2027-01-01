package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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
