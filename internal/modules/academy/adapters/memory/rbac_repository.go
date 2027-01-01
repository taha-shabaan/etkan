package memory

import (
	"context"
	"slices"
	"sync"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
)

// RBACRepository is a thread-safe in-memory adapter for Academy Roles and multi-role memberships.
type RBACRepository struct {
	mu          sync.RWMutex
	roles       map[uuid.UUID]map[uuid.UUID]*domain.Role
	memberRoles map[uuid.UUID]map[uuid.UUID][]uuid.UUID
}

var _ domain.RBACRepository = (*RBACRepository)(nil)

func NewRBACRepository() *RBACRepository {
	return &RBACRepository{
		roles:       make(map[uuid.UUID]map[uuid.UUID]*domain.Role),
		memberRoles: make(map[uuid.UUID]map[uuid.UUID][]uuid.UUID),
	}
}

func cloneRole(r *domain.Role) *domain.Role {
	cp := *r
	cp.Permissions = slices.Clone(r.Permissions)
	return &cp
}

func (r *RBACRepository) SeedRoles(ctx context.Context, roles []*domain.Role) error {
	for _, role := range roles {
		if err := r.CreateRole(ctx, role); err != nil {
			return err
		}
	}
	return nil
}

func (r *RBACRepository) CreateRole(_ context.Context, role *domain.Role) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	byID, ok := r.roles[role.AcademyID]
	if !ok {
		byID = make(map[uuid.UUID]*domain.Role)
		r.roles[role.AcademyID] = byID
	}
	for _, existing := range byID {
		if existing.Code == role.Code {
			return domain.ErrRoleCodeTaken
		}
	}
	byID[role.ID] = cloneRole(role)
	return nil
}

func (r *RBACRepository) SaveRole(_ context.Context, role *domain.Role) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	byID, ok := r.roles[role.AcademyID]
	if !ok || byID[role.ID] == nil {
		return domain.ErrRoleNotFound
	}
	byID[role.ID] = cloneRole(role)
	return nil
}

func (r *RBACRepository) DeleteRole(_ context.Context, academyID, roleID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	byID := r.roles[academyID]
	role, ok := byID[roleID]
	if !ok {
		return domain.ErrRoleNotFound
	}
	if role.IsBuiltIn {
		return domain.ErrBuiltInRoleProtected
	}
	delete(byID, roleID)
	for uid, rids := range r.memberRoles[academyID] {
		filtered := make([]uuid.UUID, 0, len(rids))
		for _, id := range rids {
			if id != roleID {
				filtered = append(filtered, id)
			}
		}
		r.memberRoles[academyID][uid] = filtered
	}
	return nil
}

func (r *RBACRepository) GetRoleByID(_ context.Context, academyID, roleID uuid.UUID) (*domain.Role, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	role, ok := r.roles[academyID][roleID]
	if !ok {
		return nil, domain.ErrRoleNotFound
	}
	return cloneRole(role), nil
}

func (r *RBACRepository) ListRoles(_ context.Context, academyID uuid.UUID) ([]*domain.Role, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	byID := r.roles[academyID]
	out := make([]*domain.Role, 0, len(byID))
	for _, role := range byID {
		out = append(out, cloneRole(role))
	}
	slices.SortFunc(out, func(a, b *domain.Role) int {
		if a.IsBuiltIn != b.IsBuiltIn {
			if a.IsBuiltIn {
				return -1
			}
			return 1
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	return out, nil
}

func (r *RBACRepository) SetMemberRoles(_ context.Context, academyID, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if len(roleIDs) == 0 {
		return domain.ErrEmptyMemberRoles
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	byID := r.roles[academyID]
	for _, rid := range roleIDs {
		if byID[rid] == nil {
			return domain.ErrRoleNotFound
		}
	}
	if r.memberRoles[academyID] == nil {
		r.memberRoles[academyID] = make(map[uuid.UUID][]uuid.UUID)
	}
	r.memberRoles[academyID][userID] = slices.Clone(roleIDs)
	return nil
}

func (r *RBACRepository) AddMemberRoleByCode(_ context.Context, academyID, userID uuid.UUID, roleCode string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, role := range r.roles[academyID] {
		if role.Code == roleCode {
			if r.memberRoles[academyID] == nil {
				r.memberRoles[academyID] = make(map[uuid.UUID][]uuid.UUID)
			}
			if !slices.Contains(r.memberRoles[academyID][userID], role.ID) {
				r.memberRoles[academyID][userID] = append(r.memberRoles[academyID][userID], role.ID)
			}
			return nil
		}
	}
	return domain.ErrRoleNotFound
}

func (r *RBACRepository) ListMembersWithRoles(_ context.Context, academyID uuid.UUID) ([]domain.MemberRoleSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	byID := r.roles[academyID]
	members := r.memberRoles[academyID]
	out := make([]domain.MemberRoleSummary, 0, len(members))
	for uid, rids := range members {
		var assigned []*domain.Role
		var names []string
		for _, rid := range rids {
			if role := byID[rid]; role != nil {
				assigned = append(assigned, role)
				names = append(names, role.Name)
			}
		}
		slices.Sort(names)
		out = append(out, domain.MemberRoleSummary{
			UserID:               uid,
			Status:               "active",
			RoleIDs:              slices.Clone(rids),
			RoleNames:            names,
			EffectivePermissions: domain.EffectivePermissions(assigned),
		})
	}
	return out, nil
}

func (r *RBACRepository) LoadUserAuth(_ context.Context, academyID, userID uuid.UUID) ([]string, []string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	byID := r.roles[academyID]
	rids := r.memberRoles[academyID][userID]
	var assigned []*domain.Role
	var codes []string
	for _, rid := range rids {
		if role := byID[rid]; role != nil {
			assigned = append(assigned, role)
			codes = append(codes, role.Code)
		}
	}
	slices.Sort(codes)
	return codes, domain.EffectivePermissions(assigned), nil
}
