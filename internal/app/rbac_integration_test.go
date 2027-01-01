package app_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	academyapp "github.com/etkan/server/internal/modules/academy/app"
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	academydomain "github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/testkit"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/google/uuid"
)

func TestAcademyRBACBuiltInCustomRolesMultiRoleAndEnforcement(t *testing.T) {
	testDB := testkit.OpenTestDB(t)
	pool := &database.Pool{Pool: testDB.Pool}
	application, srv, _ := newTestApp(t, pool)
	client := srv.Client()

	// 1. Register an Academy -> automatically provisions 5 built-in Roles in Postgres.
	regResp, err := client.Post(srv.URL+"/api/v1/academies", "application/json", strings.NewReader(`{"name":"Furqan Academy","slug":"furqan"}`))
	if err != nil {
		t.Fatalf("POST /academies: %v", err)
	}
	var ac academycontracts.AcademyView
	_ = json.NewDecoder(regResp.Body).Decode(&ac)
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", regResp.StatusCode)
	}
	academyID := uuid.MustParse(ac.ID)

	// 2. Seed two members in PostgreSQL: an Academy Owner (who also teaches) and a regular Member.
	ownerID := uuid.New()
	staffID := uuid.New()
	for i, uid := range []uuid.UUID{ownerID, staffID} {
		email := "owner@furqan.etkan.com"
		if i == 1 {
			email = "staff@furqan.etkan.com"
		}
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO users (id, email, password_hash, first_name, last_name, status) VALUES ($1, $2, 'hash', 'User', 'Test', 'active')`,
			uid, email,
		); err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO organization_memberships (org_id, user_id, status) VALUES ($1, $2, 'active')`,
			academyID, uid,
		); err != nil {
			t.Fatalf("seed membership %d: %v", i, err)
		}
	}

	// Assign Academy Owner + Teacher to ownerID via app service, and Teacher-only to staffID.
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO academy_member_roles (org_id, user_id, role_id)
		 SELECT org_id, $2, id FROM academy_roles WHERE org_id = $1 AND code IN ('owner', 'teacher')`,
		academyID, ownerID,
	); err != nil {
		t.Fatalf("assign owner+teacher roles: %v", err)
	}
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO academy_member_roles (org_id, user_id, role_id)
		 SELECT org_id, $2, id FROM academy_roles WHERE org_id = $1 AND code = 'teacher'`,
		academyID, staffID,
	); err != nil {
		t.Fatalf("assign teacher role: %v", err)
	}

	ownerToken, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{
		UserID:   ownerID,
		TenantID: academyID,
		UserType: "tenant_user",
	})
	if err != nil {
		t.Fatalf("generate owner token: %v", err)
	}
	staffToken, err := application.TokenManager.IssueAccessToken(security.AccessTokenParams{
		UserID:   staffID,
		TenantID: academyID,
		UserType: "tenant_user",
	})
	if err != nil {
		t.Fatalf("generate staff token: %v", err)
	}

	doReq := func(method, path, token, body string) *http.Response {
		var reader *strings.Reader
		if body != "" {
			reader = strings.NewReader(body)
		} else {
			reader = strings.NewReader("")
		}
		req, _ := http.NewRequest(method, srv.URL+path, reader)
		req.Host = "furqan.etkan.com"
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

	// 3. Unauthenticated request -> 401; Teacher without roles.manage -> 403.
	unauthResp := doReq(http.MethodGet, "/api/v1/academy/rbac/roles", "", "")
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	forbiddenResp := doReq(http.MethodGet, "/api/v1/academy/rbac/roles", staffToken, "")
	forbiddenResp.Body.Close()
	if forbiddenResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Teacher without roles.manage, got %d", forbiddenResp.StatusCode)
	}

	// 4. Owner lists the 5 built-in Roles + 19-permission catalog.
	listResp := doReq(http.MethodGet, "/api/v1/academy/rbac/roles", ownerToken, "")
	var listPayload struct {
		Roles   []academyapp.RoleView         `json:"roles"`
		Catalog []academydomain.PermissionDef `json:"catalog"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listPayload)
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK || len(listPayload.Roles) != 5 || len(listPayload.Catalog) != 19 {
		t.Fatalf("unexpected roles list: status=%d roles=%d catalog=%d", listResp.StatusCode, len(listPayload.Roles), len(listPayload.Catalog))
	}

	var ownerRoleID, teacherRoleID string
	for _, r := range listPayload.Roles {
		if r.Code == "owner" {
			ownerRoleID = r.ID
		}
		if r.Code == "teacher" {
			teacherRoleID = r.ID
		}
	}

	// 5. Protected built-in safeguards: cannot delete built-in Role (403) or strip Academy Owner (403).
	delBuiltIn := doReq(http.MethodDelete, "/api/v1/academy/rbac/roles/"+teacherRoleID, ownerToken, "")
	delBuiltIn.Body.Close()
	if delBuiltIn.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 deleting built-in role, got %d", delBuiltIn.StatusCode)
	}

	stripOwner := doReq(http.MethodPatch, "/api/v1/academy/rbac/roles/"+ownerRoleID, ownerToken, `{"name":"Owner","permissions":["groups.view_own"]}`)
	stripOwner.Body.Close()
	if stripOwner.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 modifying Academy Owner role, got %d", stripOwner.StatusCode)
	}

	// 6. Owner creates a Custom Role ("Hifz Coordinator") with roles.manage + groups.view_all.
	createCustom := doReq(http.MethodPost, "/api/v1/academy/rbac/roles", ownerToken, `{"name":"Hifz Coordinator","description":"Manages roles","permissions":["roles.manage","groups.view_all"]}`)
	var customRole academyapp.RoleView
	_ = json.NewDecoder(createCustom.Body).Decode(&customRole)
	createCustom.Body.Close()
	if createCustom.StatusCode != http.StatusCreated || customRole.IsBuiltIn {
		t.Fatalf("expected 201 custom role, got %d (isBuiltIn=%v)", createCustom.StatusCode, customRole.IsBuiltIn)
	}

	// 7. Assign multiple Roles (Teacher + Hifz Coordinator) to staffID -> immediate 200 access!
	assignResp := doReq(http.MethodPut, "/api/v1/academy/rbac/members/"+staffID.String()+"/roles", ownerToken, `{"role_ids":["`+teacherRoleID+`","`+customRole.ID+`"]}`)
	assignResp.Body.Close()
	if assignResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 assigning multi-role membership, got %d", assignResp.StatusCode)
	}

	grantedResp := doReq(http.MethodGet, "/api/v1/academy/rbac/roles", staffToken, "")
	grantedResp.Body.Close()
	if grantedResp.StatusCode != http.StatusOK {
		t.Fatalf("expected immediate 200 access after granting roles.manage via Custom Role, got %d", grantedResp.StatusCode)
	}

	// Verify GET /members returns union of Teacher + Hifz Coordinator permissions.
	membersResp := doReq(http.MethodGet, "/api/v1/academy/rbac/members", staffToken, "")
	var membersPayload struct {
		Members []academyapp.MemberRoleView `json:"members"`
	}
	_ = json.NewDecoder(membersResp.Body).Decode(&membersPayload)
	membersResp.Body.Close()
	if membersResp.StatusCode != http.StatusOK || len(membersPayload.Members) != 2 {
		t.Fatalf("unexpected members response: status=%d count=%d", membersResp.StatusCode, len(membersPayload.Members))
	}
	var foundStaff bool
	for _, m := range membersPayload.Members {
		if m.UserID == staffID.String() {
			foundStaff = true
			if !slices.Contains(m.EffectivePermissions, "roles.manage") || !slices.Contains(m.EffectivePermissions, "logs.recitation") {
				t.Fatalf("expected union of Teacher + Custom Role permissions, got %v", m.EffectivePermissions)
			}
		}
	}
	if !foundStaff {
		t.Fatalf("staff member not returned in /members")
	}

	// 8. Remove roles.manage from Hifz Coordinator -> immediate 403 denial for staffID!
	revokeResp := doReq(http.MethodPatch, "/api/v1/academy/rbac/roles/"+customRole.ID, ownerToken, `{"name":"Hifz Coordinator","description":"Viewer only","permissions":["groups.view_all"]}`)
	revokeResp.Body.Close()
	if revokeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating custom role, got %d", revokeResp.StatusCode)
	}

	deniedAgain := doReq(http.MethodGet, "/api/v1/academy/rbac/roles", staffToken, "")
	deniedAgain.Body.Close()
	if deniedAgain.StatusCode != http.StatusForbidden {
		t.Fatalf("expected immediate 403 denial after removing roles.manage, got %d", deniedAgain.StatusCode)
	}

	// 9. Owner deletes the Custom Role -> 204 No Content.
	delCustom := doReq(http.MethodDelete, "/api/v1/academy/rbac/roles/"+customRole.ID, ownerToken, "")
	delCustom.Body.Close()
	if delCustom.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 deleting custom role, got %d", delCustom.StatusCode)
	}
}
