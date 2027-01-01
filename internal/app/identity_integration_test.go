package app_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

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
