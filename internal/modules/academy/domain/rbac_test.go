package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
)

func TestBuiltInRolesAnd19PermissionCatalog(t *testing.T) {
	expectedCatalog := []string{
		"groups.view_own", "groups.view_all", "groups.manage",
		"sessions.conduct", "sessions.attendance",
		"logs.recitation",
		"students.view_own", "students.view_all", "students.invite",
		"teachers.manage", "roles.manage",
		"chat.own", "chat.moderate_all",
		"library.read", "library.publish",
		"games.assign",
		"tuition.view", "tuition.manage",
		"saas.billing",
	}

	catalog := domain.PermissionCatalog()
	if len(catalog) != 19 {
		t.Fatalf("expected 19 permissions in catalog, got %d", len(catalog))
	}
	for _, code := range expectedCatalog {
		if !domain.IsValidPermission(code) {
			t.Fatalf("expected %q to be a valid catalog permission", code)
		}
	}
	if domain.IsValidPermission("unknown.perm") {
		t.Fatalf("expected unknown.perm to be rejected")
	}

	academyID := uuid.New()
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	builtIns := domain.DefaultBuiltInRoles(academyID, t0)
	if len(builtIns) != 5 {
		t.Fatalf("expected 5 built-in roles, got %d", len(builtIns))
	}

	var ownerRole, teacherRole *domain.Role
	for _, r := range builtIns {
		if r.Code == domain.RoleCodeOwner {
			ownerRole = r
		}
		if r.Code == domain.RoleCodeTeacher {
			teacherRole = r
		}
		if !r.IsBuiltIn {
			t.Fatalf("built-in role %s must have IsBuiltIn=true", r.Code)
		}
		if err := r.EnsureDeletable(); !errors.Is(err, domain.ErrBuiltInRoleProtected) {
			t.Fatalf("built-in role %s must reject deletion, got %v", r.Code, err)
		}
	}
	if ownerRole == nil || teacherRole == nil {
		t.Fatalf("missing owner or teacher built-in role")
	}
	if len(ownerRole.Permissions) != 19 {
		t.Fatalf("Academy Owner must hold all 19 permissions, got %d", len(ownerRole.Permissions))
	}

	// Academy Owner cannot have permissions stripped or modified.
	if err := ownerRole.Update("Owner", "desc", []string{"groups.view_own"}, t0); !errors.Is(err, domain.ErrOwnerRoleLocked) {
		t.Fatalf("expected ErrOwnerRoleLocked when modifying Academy Owner, got %v", err)
	}

	// Non-owner built-in role (e.g. Teacher) CAN have permissions tuned by Academy Owner.
	if err := teacherRole.Update(teacherRole.Name, teacherRole.Description, []string{"groups.view_own", "logs.recitation"}, t0); err != nil {
		t.Fatalf("expected Teacher role permissions update to succeed, got %v", err)
	}
}

func TestCustomRoleInvariantsAndMultiRoleUnion(t *testing.T) {
	academyID := uuid.New()
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)

	if _, err := domain.NewCustomRole(academyID, "   ", "", []string{"library.read"}, t0); !errors.Is(err, domain.ErrInvalidRoleName) {
		t.Fatalf("expected ErrInvalidRoleName for blank name, got %v", err)
	}
	if _, err := domain.NewCustomRole(academyID, "Supervisor", "", []string{"invalid.perm"}, t0); !errors.Is(err, domain.ErrInvalidPermission) {
		t.Fatalf("expected ErrInvalidPermission for unknown permission, got %v", err)
	}

	supervisor, err := domain.NewCustomRole(academyID, "Quran Supervisor", "Reviews Hifz", []string{"groups.view_all", "logs.recitation", "groups.view_all"}, t0)
	if err != nil {
		t.Fatalf("NewCustomRole: %v", err)
	}
	if supervisor.IsBuiltIn {
		t.Fatalf("custom role must have IsBuiltIn=false")
	}
	if len(supervisor.Permissions) != 2 {
		t.Fatalf("expected deduplicated 2 permissions, got %v", supervisor.Permissions)
	}
	if err := supervisor.EnsureDeletable(); err != nil {
		t.Fatalf("custom role should be deletable: %v", err)
	}

	accountant, err := domain.NewCustomRole(academyID, "Accountant", "Tuition", []string{"tuition.view", "tuition.manage", "groups.view_all"}, t0)
	if err != nil {
		t.Fatalf("NewCustomRole accountant: %v", err)
	}

	effective := domain.EffectivePermissions([]*domain.Role{supervisor, accountant})
	want := []string{"groups.view_all", "logs.recitation", "tuition.manage", "tuition.view"}
	if !slices.Equal(effective, want) {
		t.Fatalf("EffectivePermissions union mismatch: got %v, want %v", effective, want)
	}
}

func TestRBACRoleEdgeCases(t *testing.T) {
	academyID := uuid.New()
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)

	// Built-in non-owner role keeps its canonical Name even if caller passes a different name during permission update.
	var teacher *domain.Role
	for _, r := range domain.DefaultBuiltInRoles(academyID, t0) {
		if r.Code == domain.RoleCodeTeacher {
			teacher = r
			break
		}
	}
	if err := teacher.Update("Renamed Teacher", "Updated desc", []string{"  library.read  ", "library.read"}, t0.Add(time.Minute)); err != nil {
		t.Fatalf("teacher update: %v", err)
	}
	if teacher.Name != "Teacher" {
		t.Fatalf("built-in role name must stay immutable, got %q", teacher.Name)
	}
	if !slices.Equal(teacher.Permissions, []string{"library.read"}) {
		t.Fatalf("expected trimmed deduplicated permission, got %v", teacher.Permissions)
	}

	// Custom Role rejects blank rename and unknown permission on Update, and allows zero-permission staging role.
	custom, err := domain.NewCustomRole(academyID, "Observer", "", nil, t0)
	if err != nil {
		t.Fatalf("zero-perm custom role should be valid: %v", err)
	}
	if len(custom.Permissions) != 0 {
		t.Fatalf("expected 0 permissions, got %v", custom.Permissions)
	}
	if err := custom.Update("   ", "desc", []string{"library.read"}, t0); !errors.Is(err, domain.ErrInvalidRoleName) {
		t.Fatalf("expected ErrInvalidRoleName on blank rename, got %v", err)
	}
	if err := custom.Update("Observer", "desc", []string{"library.read", "bad.code"}, t0); !errors.Is(err, domain.ErrInvalidPermission) {
		t.Fatalf("expected ErrInvalidPermission on update, got %v", err)
	}

	// EffectivePermissions handles nil slice and nil role entries safely.
	if got := domain.EffectivePermissions([]*domain.Role{nil, custom}); len(got) != 0 {
		t.Fatalf("expected empty effective permissions, got %v", got)
	}
}
