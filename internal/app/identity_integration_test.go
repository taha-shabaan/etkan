package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	identityapp "github.com/etkan/server/internal/modules/identity/app"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestIdentityInvitationsMultiAcademyGuardiansAndChildProfiles(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, _ := newTestApp(t, pool)
	client := srv.Client()

	// 1. Verify PostgreSQL CHECK constraint (ADR-0005) rejects a user with neither email nor child username/PIN/guardian.
	_, checkErr := pool.Exec(t.Context(),
		`INSERT INTO users (id, email, password_hash, first_name, last_name, status, is_child)
		 VALUES ($1, NULL, NULL, 'Invalid', 'User', 'active', false)`,
		uuid.New(),
	)
	var pgErr *pgconn.PgError
	if !errors.As(checkErr, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("expected PostgreSQL check_violation (23514) for invalid adult user without email, got %v", checkErr)
	}
	_, childCheckErr := pool.Exec(t.Context(),
		`INSERT INTO users (id, email, password_hash, first_name, last_name, status, is_child)
		 VALUES ($1, NULL, NULL, 'Orphan', 'Child', 'active', true)`,
		uuid.New(),
	)
	var childPgErr *pgconn.PgError
	if !errors.As(childCheckErr, &childPgErr) || childPgErr.Code != "23514" {
		t.Fatalf("expected PostgreSQL check_violation (23514) for child user without username/PIN/guardian, got %v", childCheckErr)
	}

	// 2. Register two Academies (Al-Noor & Al-Bayan) to verify invite-only BYOS + multi-Academy membership.
	registerAc := func(name, slug string) academycontracts.AcademyView {
		resp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"`+name+`","slug":"`+slug+`"}`))
		if err != nil {
			t.Fatalf("POST /academies %s: %v", slug, err)
		}
		var v academycontracts.AcademyView
		_ = json.NewDecoder(resp.Body).Decode(&v)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register %s: expected 201, got %d", slug, resp.StatusCode)
		}
		return v
	}
	acA := registerAc("Al-Noor Academy", "alnoor-id")
	acB := registerAc("Al-Bayan Academy", "albayan-id")
	acAID := uuid.MustParse(acA.ID)
	acBID := uuid.MustParse(acB.ID)

	// Seed an Owner for each Academy to issue invitations.
	seedOwner := func(acID uuid.UUID, email string) string {
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'hash', 'Owner', 'One', 'active')`,
			uid, email,
		); err != nil {
			t.Fatalf("seed owner %s: %v", email, err)
		}
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, 'active')`,
			acID, uid,
		); err != nil {
			t.Fatalf("seed owner membership: %v", err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), acID, uid, "owner"); err != nil {
			t.Fatalf("assign owner role: %v", err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{
			UserID:   uid,
			TenantID: acID,
			UserType: "tenant_user",
		})
		if err != nil {
			t.Fatalf("issue owner token: %v", err)
		}
		return tok
	}
	ownerATok := seedOwner(acAID, "owner-a@etkan.com")
	ownerBTok := seedOwner(acBID, "owner-b@etkan.com")

	doReq := func(host, method, path, token, body string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Host = host
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s (%s): %v", method, path, host, err)
		}
		return resp
	}

	// 3. Owner A creates a Guardian invitation; Owner B creates a Guardian invitation.
	invAResp := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerATok, `{"role_code":"guardian","max_uses":2}`)
	var invA identityapp.InvitationResult
	_ = json.NewDecoder(invAResp.Body).Decode(&invA)
	invAResp.Body.Close()
	if invAResp.StatusCode != http.StatusCreated || !strings.Contains(invA.JoinURL, "alnoor-id.etkan.com/join/") {
		t.Fatalf("create invite A failed: status=%d res=%+v", invAResp.StatusCode, invA)
	}

	invBResp := doReq("albayan-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerBTok, `{"role_code":"guardian","max_uses":1}`)
	var invB identityapp.InvitationResult
	_ = json.NewDecoder(invBResp.Body).Decode(&invB)
	invBResp.Body.Close()
	if invBResp.StatusCode != http.StatusCreated {
		t.Fatalf("create invite B failed: status=%d", invBResp.StatusCode)
	}

	// Using Academy A's invite code on Academy B's subdomain must fail (404).
	crossJoin := doReq("albayan-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+invA.Code, "", `{"email":"parent@family.com","password":"StrongPassword1!","first_name":"Abu","last_name":"Youssef"}`)
	crossJoin.Body.Close()
	if crossJoin.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 redeeming Academy A invite on Academy B, got %d", crossJoin.StatusCode)
	}

	// 4. Same email joins BOTH Academy A and Academy B (multi-Academy membership!).
	joinA := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+invA.Code, "", `{"email":"parent@family.com","password":"StrongPassword1!","first_name":"Abu","last_name":"Youssef"}`)
	var guardianA identityapp.AuthResult
	_ = json.NewDecoder(joinA.Body).Decode(&guardianA)
	joinA.Body.Close()
	if joinA.StatusCode != http.StatusCreated || guardianA.AccessToken == "" {
		t.Fatalf("join Academy A failed: status=%d", joinA.StatusCode)
	}

	joinB := doReq("albayan-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+invB.Code, "", `{"email":"parent@family.com","password":"StrongPassword1!"}`)
	var guardianB identityapp.AuthResult
	_ = json.NewDecoder(joinB.Body).Decode(&guardianB)
	joinB.Body.Close()
	if joinB.StatusCode != http.StatusCreated || guardianB.User.ID != guardianA.User.ID {
		t.Fatalf("multi-Academy join failed: status=%d userA=%s userB=%s", joinB.StatusCode, guardianA.User.ID, guardianB.User.ID)
	}

	// 5. Guardian creates 2 email-less Child Profiles in Academy A.
	child1Resp := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", guardianA.AccessToken, `{"first_name":"Youssef","last_name":"Taha","username":"youssef_kid","pin":"1234"}`)
	var child1 identitycontracts.UserView
	_ = json.NewDecoder(child1Resp.Body).Decode(&child1)
	child1Resp.Body.Close()
	if child1Resp.StatusCode != http.StatusCreated || !child1.IsChild || child1.Email != nil {
		t.Fatalf("create child 1 failed: status=%d child=%+v", child1Resp.StatusCode, child1)
	}

	child2Resp := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", guardianA.AccessToken, `{"first_name":"Maryam","last_name":"Taha","username":"maryam_kid","pin":"5678"}`)
	var child2 identitycontracts.UserView
	_ = json.NewDecoder(child2Resp.Body).Decode(&child2)
	child2Resp.Body.Close()
	if child2Resp.StatusCode != http.StatusCreated || !child2.IsChild {
		t.Fatalf("create child 2 failed: status=%d", child2Resp.StatusCode)
	}

	// Guardian lists both linked children.
	listChildren := doReq("alnoor-id.etkan.com", http.MethodGet, "/api/v1/academy/identity/guardian/children", guardianA.AccessToken, "")
	var childrenPayload struct {
		Children []identitycontracts.UserView `json:"children"`
	}
	_ = json.NewDecoder(listChildren.Body).Decode(&childrenPayload)
	listChildren.Body.Close()
	if listChildren.StatusCode != http.StatusOK || len(childrenPayload.Children) != 2 {
		t.Fatalf("expected 2 linked children, got status=%d count=%d", listChildren.StatusCode, len(childrenPayload.Children))
	}

	// 6. Direct Child Profile Username + PIN sign-in (correct PIN -> 200; wrong PIN -> 401).
	badPIN := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/auth/child-pin", "", `{"username":"youssef_kid","pin":"9999"}`)
	badPIN.Body.Close()
	if badPIN.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong child PIN, got %d", badPIN.StatusCode)
	}

	pinLogin := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/auth/child-pin", "", `{"username":"youssef_kid","pin":"1234"}`)
	var childAuth identityapp.AuthResult
	_ = json.NewDecoder(pinLogin.Body).Decode(&childAuth)
	pinLogin.Body.Close()
	if pinLogin.StatusCode != http.StatusOK || childAuth.AccessToken == "" || childAuth.User.ID != child1.ID {
		t.Fatalf("child PIN sign-in failed: status=%d", pinLogin.StatusCode)
	}

	// 7. Guardian switches into child2 profile -> receives child JWT.
	switchResp := doReq("alnoor-id.etkan.com", http.MethodPost, "/api/v1/academy/identity/guardian/switch-child/"+child2.ID, guardianA.AccessToken, "")
	var switchedAuth identityapp.AuthResult
	_ = json.NewDecoder(switchResp.Body).Decode(&switchedAuth)
	switchResp.Body.Close()
	if switchResp.StatusCode != http.StatusOK || switchedAuth.User.ID != child2.ID {
		t.Fatalf("guardian profile switch failed: status=%d", switchResp.StatusCode)
	}

	// 8. Child Profile is blocked (403) from altering account settings; Guardian succeeds (200).
	childSettings := doReq("alnoor-id.etkan.com", http.MethodPatch, "/api/v1/academy/identity/account/settings", childAuth.AccessToken, `{"first_name":"Hacked","last_name":"Name"}`)
	childSettings.Body.Close()
	if childSettings.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Child Profile tries to alter account settings, got %d", childSettings.StatusCode)
	}

	guardianSettings := doReq("alnoor-id.etkan.com", http.MethodPatch, "/api/v1/academy/identity/account/settings", guardianA.AccessToken, `{"first_name":"Ahmed","last_name":"Taha"}`)
	guardianSettings.Body.Close()
	if guardianSettings.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when Guardian updates own account settings, got %d", guardianSettings.StatusCode)
	}
}

func TestIdentitySecurityConcurrencyAndLifecycleEdgeCases(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, clk := newTestApp(t, pool)
	client := srv.Client()

	registerAc := func(name, slug string) uuid.UUID {
		resp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"`+name+`","slug":"`+slug+`"}`))
		if err != nil {
			t.Fatalf("POST /academies %s: %v", slug, err)
		}
		var v academycontracts.AcademyView
		_ = json.NewDecoder(resp.Body).Decode(&v)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("expected 201, got %d", resp.StatusCode)
		}
		return uuid.MustParse(v.ID)
	}
	acAID := registerAc("Edge Academy A", "edge-a")
	acBID := registerAc("Edge Academy B", "edge-b")

	seedMemberWithRole := func(acID uuid.UUID, email, roleCode string) (uuid.UUID, string) {
		uid := uuid.New()
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'hash', 'Seed', 'User', 'active')`,
			uid, email,
		); err != nil {
			t.Fatalf("seed user %s: %v", email, err)
		}
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, 'active')`,
			acID, uid,
		); err != nil {
			t.Fatalf("seed membership: %v", err)
		}
		if err := application.Academy.AssignRoleByCode(t.Context(), acID, uid, roleCode); err != nil {
			t.Fatalf("assign role %s: %v", roleCode, err)
		}
		tok, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{
			UserID:   uid,
			TenantID: acID,
			UserType: "tenant_user",
		})
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		return uid, tok
	}

	_, ownerATok := seedMemberWithRole(acAID, "owner-edge-a@etkan.com", "owner")
	_, ownerBTok := seedMemberWithRole(acBID, "owner-edge-b@etkan.com", "owner")
	_, managerATok := seedMemberWithRole(acAID, "manager-edge-a@etkan.com", "manager") // has students.invite + teachers.manage, NOT roles.manage or owner
	_, studentATok := seedMemberWithRole(acAID, "student-edge-a@etkan.com", "student")
	guardianAID, guardianATok := seedMemberWithRole(acAID, "guardian1-edge-a@etkan.com", "guardian")
	_, guardianBTok := seedMemberWithRole(acAID, "guardian2-edge-a@etkan.com", "guardian")

	doReq := func(host, method, path, token, body string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Host = host
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}

	// 1. Privilege escalation guards on POST /invitations:
	// Even Academy Owner cannot mint generic "owner" invitations (403); Manager without roles.manage cannot invite "manager" (403).
	for _, tc := range []struct {
		name       string
		tok        string
		roleCode   string
		wantStatus int
	}{
		{"owner cannot invite owner role", ownerATok, "owner", http.StatusForbidden},
		{"manager cannot invite manager role without roles.manage", managerATok, "manager", http.StatusForbidden},
		{"student cannot create invitations", studentATok, "student", http.StatusForbidden},
		{"manager can invite teacher (has teachers.manage)", managerATok, "teacher", http.StatusCreated},
		{"manager can invite guardian (has students.invite)", managerATok, "guardian", http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", tc.tok, `{"role_code":"`+tc.roleCode+`"}`)
			resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("%s: expected %d, got %d", tc.name, tc.wantStatus, resp.StatusCode)
			}
		})
	}

	// 2. Email-locked invitation & expiry boundary with FakeClock:
	lockedResp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerATok, `{"role_code":"student","invited_email":"vip@family.com","expires_in_hours":1}`)
	var lockedInv identityapp.InvitationResult
	_ = json.NewDecoder(lockedResp.Body).Decode(&lockedInv)
	lockedResp.Body.Close()

	wrongEmail := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+lockedInv.Code, "", `{"email":"intruder@family.com","password":"StrongPassword1!","first_name":"In","last_name":"Truder"}`)
	wrongEmail.Body.Close()
	if wrongEmail.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for mismatched invited_email, got %d", wrongEmail.StatusCode)
	}

	// Advance clock 61 minutes past 1-hour expiry -> 400 Bad Request even for the right email!
	clk.Advance(61 * time.Minute)
	expiredJoin := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+lockedInv.Code, "", `{"email":"vip@family.com","password":"StrongPassword1!","first_name":"V","last_name":"IP"}`)
	expiredJoin.Body.Close()
	if expiredJoin.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for expired invitation, got %d", expiredJoin.StatusCode)
	}

	// 3. Concurrent max_uses=1 race: 5 concurrent redemptions -> strictly 1 succeeds (201) and 4 fail (400).
	raceInvResp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerATok, `{"role_code":"student","max_uses":1}`)
	var raceInv identityapp.InvitationResult
	_ = json.NewDecoder(raceInvResp.Body).Decode(&raceInv)
	raceInvResp.Body.Close()

	var createdCount, rejectedCount atomic.Int32
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := fmt.Sprintf(`{"email":"racer%d@family.com","password":"StrongPassword1!","first_name":"R","last_name":"%d"}`, idx, idx)
			resp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+raceInv.Code, "", payload)
			resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusCreated:
				createdCount.Add(1)
			case http.StatusBadRequest:
				rejectedCount.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if createdCount.Load() != 1 || rejectedCount.Load() != 4 {
		t.Fatalf("concurrent max_uses=1 race failed: got created=%d rejected=%d, want 1 and 4", createdCount.Load(), rejectedCount.Load())
	}

	// Custom Role with ONLY teachers.manage (no students.invite) CAN invite a Teacher (201), CANNOT invite a Student (403)!
	hrRoleResp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/rbac/roles", ownerATok, `{"name":"HR Recruiter","permissions":["teachers.manage"]}`)
	var hrRole struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(hrRoleResp.Body).Decode(&hrRole)
	hrRoleResp.Body.Close()

	hrUID, hrTok := seedMemberWithRole(acAID, "hr-only@etkan.com", "student")
	setHR := doReq("edge-a.etkan.com", http.MethodPut, "/api/v1/academy/rbac/members/"+hrUID.String()+"/roles", ownerATok, `{"role_ids":["`+hrRole.ID+`"]}`)
	setHR.Body.Close()

	hrInviteTeacher := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", hrTok, `{"role_code":"teacher"}`)
	hrInviteTeacher.Body.Close()
	if hrInviteTeacher.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 when teachers.manage-only Custom Role invites teacher, got %d", hrInviteTeacher.StatusCode)
	}
	hrInviteStudent := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", hrTok, `{"role_code":"student"}`)
	hrInviteStudent.Body.Close()
	if hrInviteStudent.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when teachers.manage-only Custom Role invites student, got %d", hrInviteStudent.StatusCode)
	}

	// 4. Multi-Academy join with WRONG password for a real bcrypt-backed existing email -> 401 Unauthorized.
	realAdultInvResp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerATok, `{"role_code":"student","max_uses":1}`)
	var realAdultInv identityapp.InvitationResult
	_ = json.NewDecoder(realAdultInvResp.Body).Decode(&realAdultInv)
	realAdultInvResp.Body.Close()
	realJoin := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+realAdultInv.Code, "", `{"email":"real-adult@family.com","password":"RealPassword123!","first_name":"Real","last_name":"Adult"}`)
	realJoin.Body.Close()

	invBResp := doReq("edge-b.etkan.com", http.MethodPost, "/api/v1/academy/identity/invitations", ownerBTok, `{"role_code":"student","max_uses":2}`)
	var invB identityapp.InvitationResult
	_ = json.NewDecoder(invBResp.Body).Decode(&invB)
	invBResp.Body.Close()

	wrongPwKnown := doReq("edge-b.etkan.com", http.MethodPost, "/api/v1/academy/identity/join/"+invB.Code, "", `{"email":"real-adult@family.com","password":"WrongPassword99!"}`)
	wrongPwKnown.Body.Close()
	if wrongPwKnown.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when existing email joins another Academy with wrong password, got %d", wrongPwKnown.StatusCode)
	}

	// 5. Child Profile & Guardian authorization boundaries:
	// Student (without guardian role or students.invite) cannot create a Child Profile -> 403.
	stuChild := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", studentATok, `{"first_name":"Kid","last_name":"One","username":"kid_one","pin":"1234"}`)
	stuChild.Body.Close()
	if stuChild.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Student tries to create Child Profile, got %d", stuChild.StatusCode)
	}

	// Manager creates Child Profile on behalf of Guardian A -> 201 Created!
	mgrChildResp := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", managerATok,
		`{"guardian_user_id":"`+guardianAID.String()+`","first_name":"Zayd","last_name":"Taha","username":"zayd_kid","pin":"4321"}`)
	var zaydChild identitycontracts.UserView
	_ = json.NewDecoder(mgrChildResp.Body).Decode(&zaydChild)
	mgrChildResp.Body.Close()
	if mgrChildResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 when Manager creates Child Profile for Guardian A, got %d", mgrChildResp.StatusCode)
	}

	// Duplicate Child username in SAME Academy (case-insensitive) -> 409 Conflict; in Academy B -> 201 Created!
	dupChild := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", guardianATok,
		`{"first_name":"Zayd2","last_name":"Taha","username":"ZAYD_KID","pin":"1111"}`)
	dupChild.Body.Close()
	if dupChild.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate child username in same Academy, got %d", dupChild.StatusCode)
	}

	guardianInBID, guardianInBTok := seedMemberWithRole(acBID, "guardian-b@etkan.com", "guardian")
	sameUsernameOtherAc := doReq("edge-b.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", guardianInBTok,
		`{"first_name":"ZaydB","last_name":"Other","username":"zayd_kid","pin":"2222"}`)
	sameUsernameOtherAc.Body.Close()
	if sameUsernameOtherAc.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for same child username in different Academy, got %d", sameUsernameOtherAc.StatusCode)
	}

	// Cross-Academy Guardian link blocked: Manager in Academy A cannot link Guardian from Academy B -> 403 Forbidden!
	crossGuardianLink := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", managerATok,
		`{"guardian_user_id":"`+guardianInBID.String()+`","first_name":"Cross","last_name":"Kid","username":"cross_kid","pin":"1234"}`)
	crossGuardianLink.Body.Close()
	if crossGuardianLink.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Manager links Guardian from another Academy, got %d", crossGuardianLink.StatusCode)
	}

	// Manager cannot pass a Child Profile ID as guardian_user_id -> 403 Forbidden.
	childAsGuardian := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/children", managerATok,
		`{"guardian_user_id":"`+zaydChild.ID+`","first_name":"Sub","last_name":"Kid","username":"sub_kid","pin":"1234"}`)
	childAsGuardian.Body.Close()
	if childAsGuardian.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when assigning Child Profile as Guardian, got %d", childAsGuardian.StatusCode)
	}

	// Unlinked Guardian B cannot switch into Guardian A's Child Profile -> 403 Forbidden.
	unlinkedSwitch := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/guardian/switch-child/"+zaydChild.ID, guardianBTok, "")
	unlinkedSwitch.Body.Close()
	if unlinkedSwitch.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when unlinked Guardian B switches into Guardian A's child, got %d", unlinkedSwitch.StatusCode)
	}

	// Guardian A CAN switch into Manager-created Zayd Child Profile -> 200 OK; and Child token cannot access guardian/children endpoints -> 403!
	validSwitch := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/guardian/switch-child/"+zaydChild.ID, guardianATok, "")
	var zaydAuth identityapp.AuthResult
	_ = json.NewDecoder(validSwitch.Body).Decode(&zaydAuth)
	validSwitch.Body.Close()
	if validSwitch.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when Guardian A switches into Manager-linked child, got %d", validSwitch.StatusCode)
	}

	for _, childForbiddenReq := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/academy/identity/guardian/children", ""},
		{http.MethodPost, "/api/v1/academy/identity/children", `{"first_name":"A","last_name":"B","username":"abc_kid","pin":"1234"}`},
		{http.MethodPost, "/api/v1/academy/identity/guardian/switch-child/" + zaydChild.ID, ""},
	} {
		resp := doReq("edge-a.etkan.com", childForbiddenReq.method, childForbiddenReq.path, zaydAuth.AccessToken, childForbiddenReq.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("child token on %s %s: expected 403, got %d", childForbiddenReq.method, childForbiddenReq.path, resp.StatusCode)
		}
	}

	// Wrong subdomain PIN login (zayd_kid with Academy A PIN on Academy B, where zayd_kid has PIN 2222) -> 401!
	crossAcPIN := doReq("edge-b.etkan.com", http.MethodPost, "/api/v1/academy/identity/auth/child-pin", "", `{"username":"zayd_kid","pin":"4321"}`)
	crossAcPIN.Body.Close()
	if crossAcPIN.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for Academy A child PIN used on Academy B, got %d", crossAcPIN.StatusCode)
	}

	// 6. Disabled Child Profile MUST be rejected strictly with 403 Forbidden on both PIN sign-in (even with wrong PIN — no PIN oracle!) and Guardian switch!
	if _, err := pool.Exec(t.Context(), `UPDATE users SET status = 'disabled' WHERE id = $1`, uuid.MustParse(zaydChild.ID)); err != nil {
		t.Fatalf("disable child: %v", err)
	}
	for _, pinAttempt := range []string{"4321", "0000"} {
		disabledPIN := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/auth/child-pin", "", `{"username":"zayd_kid","pin":"`+pinAttempt+`"}`)
		disabledPIN.Body.Close()
		if disabledPIN.StatusCode != http.StatusForbidden {
			t.Fatalf("expected strict 403 (no PIN oracle) when disabled Child Profile signs in with PIN %s, got %d", pinAttempt, disabledPIN.StatusCode)
		}
	}
	disabledSwitch := doReq("edge-a.etkan.com", http.MethodPost, "/api/v1/academy/identity/guardian/switch-child/"+zaydChild.ID, guardianATok, "")
	disabledSwitch.Body.Close()
	if disabledSwitch.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Guardian switches into disabled Child Profile, got %d", disabledSwitch.StatusCode)
	}
}
