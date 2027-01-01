package postgres

import (
	"context"
	"errors"
	"slices"

	"github.com/etkan/server/internal/modules/academy/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// RBACRepository persists Academy Roles and multi-role memberships via sqlcgen.
type RBACRepository struct {
	q *sqlcgen.Queries
}

var _ domain.RBACRepository = (*RBACRepository)(nil)

func NewRBACRepository(pool *database.Pool) *RBACRepository {
	return &RBACRepository{q: sqlcgen.New(pool)}
}

func (r *RBACRepository) SeedRoles(ctx context.Context, roles []*domain.Role) error {
	for _, role := range roles {
		if err := r.CreateRole(ctx, role); err != nil {
			return err
		}
	}
	return nil
}

func (r *RBACRepository) CreateRole(ctx context.Context, role *domain.Role) error {
	err := r.q.InsertAcademyRole(ctx, sqlcgen.InsertAcademyRoleParams{
		ID:          role.ID,
		OrgID:       role.AcademyID,
		Code:        role.Code,
		Name:        role.Name,
		Description: role.Description,
		IsBuiltIn:   role.IsBuiltIn,
		CreatedAt:   role.CreatedAt,
		UpdatedAt:   role.UpdatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrRoleCodeTaken
		}
		return err
	}
	return r.insertRolePermissions(ctx, role.ID, role.AcademyID, role.Permissions)
}

func (r *RBACRepository) insertRolePermissions(ctx context.Context, roleID, academyID uuid.UUID, permissions []string) error {
	for _, perm := range permissions {
		if err := r.q.InsertAcademyRolePermission(ctx, sqlcgen.InsertAcademyRolePermissionParams{
			RoleID:         roleID,
			OrgID:          academyID,
			PermissionCode: perm,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *RBACRepository) SaveRole(ctx context.Context, role *domain.Role) error {
	rows, err := r.q.UpdateAcademyRole(ctx, sqlcgen.UpdateAcademyRoleParams{
		OrgID:       role.AcademyID,
		ID:          role.ID,
		Name:        role.Name,
		Description: role.Description,
		UpdatedAt:   role.UpdatedAt,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrRoleNotFound
	}
	if err := r.q.DeleteAcademyRolePermissions(ctx, sqlcgen.DeleteAcademyRolePermissionsParams{
		OrgID:  role.AcademyID,
		RoleID: role.ID,
	}); err != nil {
		return err
	}
	return r.insertRolePermissions(ctx, role.ID, role.AcademyID, role.Permissions)
}

func (r *RBACRepository) DeleteRole(ctx context.Context, academyID, roleID uuid.UUID) error {
	rows, err := r.q.DeleteAcademyRole(ctx, sqlcgen.DeleteAcademyRoleParams{
		OrgID: academyID,
		ID:    roleID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		if _, lookupErr := r.q.GetAcademyRoleByID(ctx, sqlcgen.GetAcademyRoleByIDParams{
			OrgID: academyID,
			ID:    roleID,
		}); lookupErr == nil {
			return domain.ErrBuiltInRoleProtected
		}
		return domain.ErrRoleNotFound
	}
	return nil
}

func (r *RBACRepository) GetRoleByID(ctx context.Context, academyID, roleID uuid.UUID) (*domain.Role, error) {
	row, err := r.q.GetAcademyRoleByID(ctx, sqlcgen.GetAcademyRoleByIDParams{
		OrgID: academyID,
		ID:    roleID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrRoleNotFound
		}
		return nil, err
	}
	permRows, err := r.q.ListAcademyRolePermissions(ctx, academyID)
	if err != nil {
		return nil, err
	}
	var perms []string
	for _, pr := range permRows {
		if pr.RoleID == row.ID {
			perms = append(perms, pr.PermissionCode)
		}
	}
	return &domain.Role{
		ID:          row.ID,
		AcademyID:   row.OrgID,
		Code:        row.Code,
		Name:        row.Name,
		Description: row.Description,
		IsBuiltIn:   row.IsBuiltIn,
		Permissions: perms,
		CreatedAt:   row.CreatedAt.UTC(),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}, nil
}

func (r *RBACRepository) ListRoles(ctx context.Context, academyID uuid.UUID) ([]*domain.Role, error) {
	rows, err := r.q.ListAcademyRoles(ctx, academyID)
	if err != nil {
		return nil, err
	}
	permRows, err := r.q.ListAcademyRolePermissions(ctx, academyID)
	if err != nil {
		return nil, err
	}
	permsByRole := make(map[uuid.UUID][]string)
	for _, pr := range permRows {
		permsByRole[pr.RoleID] = append(permsByRole[pr.RoleID], pr.PermissionCode)
	}
	out := make([]*domain.Role, 0, len(rows))
	for _, row := range rows {
		out = append(out, &domain.Role{
			ID:          row.ID,
			AcademyID:   row.OrgID,
			Code:        row.Code,
			Name:        row.Name,
			Description: row.Description,
			IsBuiltIn:   row.IsBuiltIn,
			Permissions: permsByRole[row.ID],
			CreatedAt:   row.CreatedAt.UTC(),
			UpdatedAt:   row.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *RBACRepository) SetMemberRoles(ctx context.Context, academyID, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if len(roleIDs) == 0 {
		return domain.ErrEmptyMemberRoles
	}
	if err := r.q.DeleteAcademyMemberRoles(ctx, sqlcgen.DeleteAcademyMemberRolesParams{
		OrgID:  academyID,
		UserID: userID,
	}); err != nil {
		return err
	}
	seen := make(map[uuid.UUID]struct{}, len(roleIDs))
	for _, rid := range roleIDs {
		if _, dup := seen[rid]; dup {
			continue
		}
		seen[rid] = struct{}{}
		if _, err := r.q.GetAcademyRoleByID(ctx, sqlcgen.GetAcademyRoleByIDParams{
			OrgID: academyID,
			ID:    rid,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrRoleNotFound
			}
			return err
		}
		if err := r.q.InsertAcademyMemberRole(ctx, sqlcgen.InsertAcademyMemberRoleParams{
			OrgID:  academyID,
			UserID: userID,
			RoleID: rid,
		}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				if pgErr.ConstraintName == "academy_member_roles_org_id_user_id_fkey" {
					return domain.ErrMemberNotFound
				}
				return domain.ErrRoleNotFound
			}
			return err
		}
	}
	return nil
}

func (r *RBACRepository) AddMemberRoleByCode(ctx context.Context, academyID, userID uuid.UUID, roleCode string) error {
	roles, err := r.q.ListAcademyRoles(ctx, academyID)
	if err != nil {
		return err
	}
	for _, role := range roles {
		if role.Code == roleCode {
			return r.q.InsertAcademyMemberRole(ctx, sqlcgen.InsertAcademyMemberRoleParams{
				OrgID:  academyID,
				UserID: userID,
				RoleID: role.ID,
			})
		}
	}
	return domain.ErrRoleNotFound
}

func (r *RBACRepository) ListMembersWithRoles(ctx context.Context, academyID uuid.UUID) ([]domain.MemberRoleSummary, error) {
	memberships, err := r.q.ListAcademyMemberships(ctx, academyID)
	if err != nil {
		return nil, err
	}
	roleRows, err := r.q.ListAcademyMemberRoleRows(ctx, academyID)
	if err != nil {
		return nil, err
	}

	type acc struct {
		roleSet map[uuid.UUID]string
		permSet map[string]struct{}
	}
	byUser := make(map[uuid.UUID]*acc, len(memberships))
	for _, row := range roleRows {
		a, ok := byUser[row.UserID]
		if !ok {
			a = &acc{roleSet: make(map[uuid.UUID]string), permSet: make(map[string]struct{})}
			byUser[row.UserID] = a
		}
		a.roleSet[row.RoleID] = row.RoleName
		if row.PermissionCode != nil && *row.PermissionCode != "" {
			a.permSet[*row.PermissionCode] = struct{}{}
		}
	}

	out := make([]domain.MemberRoleSummary, 0, len(memberships))
	for _, m := range memberships {
		summary := domain.MemberRoleSummary{
			UserID: m.UserID,
			Status: m.Status,
		}
		if a, ok := byUser[m.UserID]; ok {
			for rid, rname := range a.roleSet {
				summary.RoleIDs = append(summary.RoleIDs, rid)
				summary.RoleNames = append(summary.RoleNames, rname)
			}
			for perm := range a.permSet {
				summary.EffectivePermissions = append(summary.EffectivePermissions, perm)
			}
			slices.Sort(summary.RoleNames)
			slices.Sort(summary.EffectivePermissions)
		}
		out = append(out, summary)
	}
	return out, nil
}

func (r *RBACRepository) LoadUserAuth(ctx context.Context, academyID, userID uuid.UUID) ([]string, []string, error) {
	rows, err := r.q.LoadUserAuthRows(ctx, sqlcgen.LoadUserAuthRowsParams{
		OrgID:  academyID,
		UserID: userID,
	})
	if err != nil {
		return nil, nil, err
	}
	roleSet := make(map[string]struct{})
	permSet := make(map[string]struct{})
	for _, row := range rows {
		roleSet[row.RoleCode] = struct{}{}
		if row.PermissionCode != nil && *row.PermissionCode != "" {
			permSet[*row.PermissionCode] = struct{}{}
		}
	}
	roles := make([]string, 0, len(roleSet))
	for rc := range roleSet {
		roles = append(roles, rc)
	}
	perms := make([]string, 0, len(permSet))
	for p := range permSet {
		perms = append(perms, p)
	}
	slices.Sort(roles)
	slices.Sort(perms)
	return roles, perms, nil
}
