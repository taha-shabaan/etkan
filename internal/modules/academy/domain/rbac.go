package domain

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	RoleCodeOwner    = "owner"
	RoleCodeManager  = "manager"
	RoleCodeTeacher  = "teacher"
	RoleCodeGuardian = "guardian"
	RoleCodeStudent  = "student"
)

var (
	ErrRoleNotFound         = errors.New("academy role not found")
	ErrMemberNotFound       = errors.New("academy member not found")
	ErrRoleCodeTaken        = errors.New("academy role code already exists")
	ErrInvalidRoleName      = errors.New("role name is required")
	ErrInvalidPermission    = errors.New("unknown permission code")
	ErrBuiltInRoleProtected = errors.New("built-in academy role cannot be deleted")
	ErrOwnerRoleLocked      = errors.New("academy owner role permissions cannot be modified")
	ErrLastOwnerProtected   = errors.New("academy must retain at least one active owner")
	ErrOwnerGrantForbidden  = errors.New("only an academy owner can grant or revoke the owner role")
	ErrEmptyMemberRoles     = errors.New("member must have at least one role")
)

// PermissionDef describes one capability in Etkan's fixed 19-permission catalog.
type PermissionDef struct {
	Code    string `json:"code"`
	Group   string `json:"group"`
	LabelAR string `json:"label_ar"`
	LabelEN string `json:"label_en"`
}

var permissionCatalog = []PermissionDef{
	{Code: "groups.view_own", Group: "groups", LabelAR: "عرض حلقاته فقط", LabelEN: "View own ClassGroups"},
	{Code: "groups.view_all", Group: "groups", LabelAR: "عرض جميع الحلقات", LabelEN: "View all ClassGroups"},
	{Code: "groups.manage", Group: "groups", LabelAR: "إنشاء وتعديل الحلقات", LabelEN: "Manage ClassGroups"},
	{Code: "sessions.conduct", Group: "groups", LabelAR: "إدارة الحصص المباشرة", LabelEN: "Conduct live Sessions"},
	{Code: "sessions.attendance", Group: "groups", LabelAR: "تسجيل الحضور والغياب", LabelEN: "Mark Session attendance"},
	{Code: "logs.recitation", Group: "groups", LabelAR: "تسجيل التسميع والملاحظات", LabelEN: "Log Quran recitation"},
	{Code: "students.view_own", Group: "students", LabelAR: "عرض طلبته فقط", LabelEN: "View own Students"},
	{Code: "students.view_all", Group: "students", LabelAR: "عرض جميع الطلبة", LabelEN: "View all Students"},
	{Code: "students.invite", Group: "students", LabelAR: "دعوة الطلبة وأولياء الأمور", LabelEN: "Invite Students & Guardians"},
	{Code: "teachers.manage", Group: "team", LabelAR: "إدارة المدرسين", LabelEN: "Manage Teachers"},
	{Code: "roles.manage", Group: "team", LabelAR: "إدارة الأدوار والصلاحيات", LabelEN: "Manage Roles & permissions"},
	{Code: "chat.own", Group: "communication", LabelAR: "المحادثة مع طلابه وأوليائهم", LabelEN: "Chat with own Students/Guardians"},
	{Code: "chat.moderate_all", Group: "communication", LabelAR: "الإشراف على جميع المحادثات", LabelEN: "Moderate all Academy chats"},
	{Code: "library.read", Group: "library", LabelAR: "قراءة المكتبة", LabelEN: "Read Library"},
	{Code: "library.publish", Group: "library", LabelAR: "نشر في مكتبة الأكاديمية", LabelEN: "Publish to Academy Library"},
	{Code: "games.assign", Group: "gamification", LabelAR: "تعيين الألعاب التعليمية", LabelEN: "Assign Mini-Games"},
	{Code: "tuition.view", Group: "tuition", LabelAR: "عرض سجل المصاريف", LabelEN: "View Tuition Ledger"},
	{Code: "tuition.manage", Group: "tuition", LabelAR: "إدارة وتحصيل المصاريف", LabelEN: "Manage Tuition Ledger"},
	{Code: "saas.billing", Group: "team", LabelAR: "إدارة اشتراك المنصة", LabelEN: "Manage SaaS Subscription"},
}

var validPermissionSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(permissionCatalog))
	for _, p := range permissionCatalog {
		m[p.Code] = struct{}{}
	}
	return m
}()

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

// PermissionCatalog returns a copy of the fixed 19-permission system catalog.
func PermissionCatalog() []PermissionDef {
	out := make([]PermissionDef, len(permissionCatalog))
	copy(out, permissionCatalog)
	return out
}

// IsValidPermission reports whether code belongs to the fixed 19-permission catalog.
func IsValidPermission(code string) bool {
	_, ok := validPermissionSet[strings.TrimSpace(code)]
	return ok
}

func normalizePermissions(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		code := strings.TrimSpace(p)
		if !IsValidPermission(code) {
			return nil, ErrInvalidPermission
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	slices.Sort(out)
	return out, nil
}

// Role represents a built-in or Custom Role scoped to a single Academy (ADR-0006).
type Role struct {
	ID          uuid.UUID
	AcademyID   uuid.UUID
	Code        string
	Name        string
	Description string
	IsBuiltIn   bool
	Permissions []string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewCustomRole constructs a validated Custom Role for an Academy.
func NewCustomRole(academyID uuid.UUID, name, description string, permissions []string, now time.Time) (*Role, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, ErrInvalidRoleName
	}
	perms, err := normalizePermissions(permissions)
	if err != nil {
		return nil, err
	}

	ts := now.UTC()
	id := uuid.Must(uuid.NewV7())
	return &Role{
		ID:          id,
		AcademyID:   academyID,
		Code:        customRoleCode(trimmedName, id),
		Name:        trimmedName,
		Description: strings.TrimSpace(description),
		IsBuiltIn:   false,
		Permissions: perms,
		CreatedAt:   ts,
		UpdatedAt:   ts,
	}, nil
}

func customRoleCode(name string, id uuid.UUID) string {
	base := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if base == "" {
		base = "custom"
	}
	if len(base) > 32 {
		base = base[:32]
	}
	return base + "_" + id.String()[:8]
}

// DefaultBuiltInRoles returns the 5 protected built-in Roles provisioned for every new Academy.
func DefaultBuiltInRoles(academyID uuid.UUID, now time.Time) []*Role {
	ts := now.UTC()
	allPerms := make([]string, len(permissionCatalog))
	for i, p := range permissionCatalog {
		allPerms[i] = p.Code
	}
	slices.Sort(allPerms)

	specs := []struct {
		code  string
		name  string
		desc  string
		perms []string
	}{
		{
			code:  RoleCodeOwner,
			name:  "Academy Owner",
			desc:  "Full administrative and SaaS billing control over the Academy",
			perms: allPerms,
		},
		{
			code: RoleCodeManager,
			name: "Academy Manager",
			desc: "Operational management over Teachers, Students, ClassGroups, and Tuition",
			perms: []string{
				"groups.view_all", "groups.manage", "students.view_all", "students.invite",
				"teachers.manage", "chat.moderate_all", "library.read", "library.publish",
				"tuition.view", "tuition.manage",
			},
		},
		{
			code: RoleCodeTeacher,
			name: "Teacher",
			desc: "Conducts live Sessions, marks attendance, logs recitation, and teaches assigned Students",
			perms: []string{
				"groups.view_own", "sessions.conduct", "sessions.attendance", "logs.recitation",
				"students.view_own", "chat.own", "library.read", "games.assign",
			},
		},
		{
			code: RoleCodeGuardian,
			name: "Guardian",
			desc: "Monitors linked Child Profiles, attendance, chats, and Tuition Ledger",
			perms: []string{
				"groups.view_own", "students.view_own", "chat.own", "library.read", "tuition.view",
			},
		},
		{
			code: RoleCodeStudent,
			name: "Student",
			desc: "Attends ClassGroups, reads Library, chats with Teachers, and plays Mini-Games",
			perms: []string{
				"groups.view_own", "chat.own", "library.read",
			},
		},
	}

	roles := make([]*Role, 0, len(specs))
	for _, s := range specs {
		perms, _ := normalizePermissions(s.perms)
		roles = append(roles, &Role{
			ID:          uuid.Must(uuid.NewV7()),
			AcademyID:   academyID,
			Code:        s.code,
			Name:        s.name,
			Description: s.desc,
			IsBuiltIn:   true,
			Permissions: perms,
			CreatedAt:   ts,
			UpdatedAt:   ts,
		})
	}
	return roles
}

// Update mutates a Role's metadata and permission set, protecting Academy Owner from modification.
func (r *Role) Update(name, description string, permissions []string, now time.Time) error {
	if r.Code == RoleCodeOwner {
		return ErrOwnerRoleLocked
	}
	if !r.IsBuiltIn {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return ErrInvalidRoleName
		}
		r.Name = trimmed
	}
	if description != "" || !r.IsBuiltIn {
		r.Description = strings.TrimSpace(description)
	}
	perms, err := normalizePermissions(permissions)
	if err != nil {
		return err
	}
	r.Permissions = perms
	r.UpdatedAt = now.UTC()
	return nil
}

// EnsureDeletable enforces ADR-0006 protection against deleting built-in Roles.
func (r *Role) EnsureDeletable() error {
	if r.IsBuiltIn {
		return ErrBuiltInRoleProtected
	}
	return nil
}

// EffectivePermissions computes the sorted deduplicated union of permissions across all assigned Roles.
func EffectivePermissions(roles []*Role) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, role := range roles {
		if role == nil {
			continue
		}
		for _, p := range role.Permissions {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// MemberRoleSummary captures a member's assigned Roles and union effective permissions in an Academy.
type MemberRoleSummary struct {
	UserID               uuid.UUID
	Status               string
	RoleIDs              []uuid.UUID
	RoleNames            []string
	EffectivePermissions []string
}

// RBACRepository is the persistence port for Academy Roles and multi-role memberships.
type RBACRepository interface {
	SeedRoles(ctx context.Context, roles []*Role) error
	CreateRole(ctx context.Context, role *Role) error
	SaveRole(ctx context.Context, role *Role) error
	DeleteRole(ctx context.Context, academyID, roleID uuid.UUID) error
	GetRoleByID(ctx context.Context, academyID, roleID uuid.UUID) (*Role, error)
	ListRoles(ctx context.Context, academyID uuid.UUID) ([]*Role, error)
	SetMemberRoles(ctx context.Context, academyID, userID uuid.UUID, roleIDs []uuid.UUID) error
	AddMemberRoleByCode(ctx context.Context, academyID, userID uuid.UUID, roleCode string) error
	ListMembersWithRoles(ctx context.Context, academyID uuid.UUID) ([]MemberRoleSummary, error)
	LoadUserAuth(ctx context.Context, academyID, userID uuid.UUID) (roles []string, permissions []string, err error)
}
