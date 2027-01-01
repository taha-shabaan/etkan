package app

import (
	"context"
	"slices"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/google/uuid"
)

// RoleView is the HTTP/application projection of an Academy Role.
type RoleView struct {
	ID          string   `json:"id"`
	AcademyID   string   `json:"academy_id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsBuiltIn   bool     `json:"is_built_in"`
	IsLocked    bool     `json:"is_locked"`
	Permissions []string `json:"permissions"`
}

// MemberRoleView is the HTTP/application projection of a member's assigned Roles and effective permissions.
type MemberRoleView struct {
	UserID               string   `json:"user_id"`
	Status               string   `json:"status"`
	RoleIDs              []string `json:"role_ids"`
	RoleNames            []string `json:"role_names"`
	EffectivePermissions []string `json:"effective_permissions"`
}

type CreateRoleInput struct {
	Name        string
	Description string
	Permissions []string
}

type UpdateRoleInput struct {
	Name        string
	Description string
	Permissions []string
}

func (s *Service) PermissionCatalog() []domain.PermissionDef {
	return domain.PermissionCatalog()
}

func (s *Service) ListRoles(ctx context.Context, academyID uuid.UUID) ([]RoleView, error) {
	var roles []*domain.Role
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		roles, err = s.rbacRepo.ListRoles(txCtx, academyID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]RoleView, 0, len(roles))
	for _, r := range roles {
		out = append(out, toRoleView(r))
	}
	return out, nil
}

func (s *Service) CreateCustomRole(ctx context.Context, academyID uuid.UUID, input CreateRoleInput) (RoleView, error) {
	role, err := domain.NewCustomRole(academyID, input.Name, input.Description, input.Permissions, s.clock.Now())
	if err != nil {
		return RoleView{}, err
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.rbacRepo.CreateRole(txCtx, role)
	}); err != nil {
		return RoleView{}, err
	}
	return toRoleView(role), nil
}

func (s *Service) UpdateRole(ctx context.Context, academyID, roleID uuid.UUID, input UpdateRoleInput) (RoleView, error) {
	var updated *domain.Role
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		role, err := s.rbacRepo.GetRoleByID(txCtx, academyID, roleID)
		if err != nil {
			return err
		}
		if err := role.Update(input.Name, input.Description, input.Permissions, s.clock.Now()); err != nil {
			return err
		}
		if err := s.rbacRepo.SaveRole(txCtx, role); err != nil {
			return err
		}
		updated = role
		return nil
	}); err != nil {
		return RoleView{}, err
	}
	return toRoleView(updated), nil
}

func (s *Service) DeleteCustomRole(ctx context.Context, academyID, roleID uuid.UUID) error {
	return s.withinTx(ctx, func(txCtx context.Context) error {
		role, err := s.rbacRepo.GetRoleByID(txCtx, academyID, roleID)
		if err != nil {
			return err
		}
		if err := role.EnsureDeletable(); err != nil {
			return err
		}
		return s.rbacRepo.DeleteRole(txCtx, academyID, roleID)
	})
}

func (s *Service) SetMemberRoles(ctx context.Context, academyID, userID uuid.UUID, roleIDs []uuid.UUID, callerIsOwner bool) error {
	if len(roleIDs) == 0 {
		return domain.ErrEmptyMemberRoles
	}
	return s.withinTx(ctx, func(txCtx context.Context) error {
		roles, err := s.rbacRepo.ListRoles(txCtx, academyID)
		if err != nil {
			return err
		}
		var ownerRoleID uuid.UUID
		for _, r := range roles {
			if r.Code == domain.RoleCodeOwner {
				ownerRoleID = r.ID
				break
			}
		}

		members, err := s.rbacRepo.ListMembersWithRoles(txCtx, academyID)
		if err != nil {
			return err
		}
		targetHadOwner := false
		otherActiveOwners := 0
		for _, m := range members {
			hasOwner := ownerRoleID != uuid.Nil && slices.Contains(m.RoleIDs, ownerRoleID)
			if m.UserID == userID {
				targetHadOwner = hasOwner
			} else if hasOwner && m.Status == "active" {
				otherActiveOwners++
			}
		}
		targetWillHaveOwner := ownerRoleID != uuid.Nil && slices.Contains(roleIDs, ownerRoleID)

		if (targetWillHaveOwner != targetHadOwner) && !callerIsOwner {
			return domain.ErrOwnerGrantForbidden
		}
		if targetHadOwner && !targetWillHaveOwner && otherActiveOwners == 0 {
			return domain.ErrLastOwnerProtected
		}

		return s.rbacRepo.SetMemberRoles(txCtx, academyID, userID, roleIDs)
	})
}

func (s *Service) AssignRoleByCode(ctx context.Context, academyID, userID uuid.UUID, roleCode string) error {
	return s.withinTx(ctx, func(txCtx context.Context) error {
		return s.rbacRepo.AddMemberRoleByCode(txCtx, academyID, userID, roleCode)
	})
}

func (s *Service) ListMembersWithRoles(ctx context.Context, academyID uuid.UUID) ([]MemberRoleView, error) {
	var rows []domain.MemberRoleSummary
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		rows, err = s.rbacRepo.ListMembersWithRoles(txCtx, academyID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]MemberRoleView, 0, len(rows))
	for _, r := range rows {
		rids := make([]string, 0, len(r.RoleIDs))
		for _, id := range r.RoleIDs {
			rids = append(rids, id.String())
		}
		out = append(out, MemberRoleView{
			UserID:               r.UserID.String(),
			Status:               r.Status,
			RoleIDs:              rids,
			RoleNames:            r.RoleNames,
			EffectivePermissions: r.EffectivePermissions,
		})
	}
	return out, nil
}

// LoadUserAuth implements iamreader.Reader for RequireAuth middleware inside a tenant-scoped RLS transaction.
func (s *Service) LoadUserAuth(ctx context.Context, tenantID, userID uuid.UUID) (iamreader.UserAuth, error) {
	scopedCtx := tenant.WithTenantID(ctx, tenantID.String())
	var roles, perms []string
	if err := s.withinTx(scopedCtx, func(txCtx context.Context) error {
		var err error
		roles, perms, err = s.rbacRepo.LoadUserAuth(txCtx, tenantID, userID)
		return err
	}); err != nil {
		return iamreader.UserAuth{}, err
	}
	return iamreader.UserAuth{
		Roles:       roles,
		Permissions: perms,
	}, nil
}

func toRoleView(r *domain.Role) RoleView {
	perms := r.Permissions
	if perms == nil {
		perms = []string{}
	}
	return RoleView{
		ID:          r.ID.String(),
		AcademyID:   r.AcademyID.String(),
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		IsBuiltIn:   r.IsBuiltIn,
		IsLocked:    r.Code == domain.RoleCodeOwner,
		Permissions: perms,
	}
}
