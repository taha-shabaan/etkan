package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/identity/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository persists Identity entities via per-module sqlcgen backed by *database.Pool.
type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) CreateInvitation(ctx context.Context, inv *domain.Invitation) error {
	return r.q.InsertInvitation(ctx, sqlcgen.InsertInvitationParams{
		ID:           inv.ID,
		OrgID:        inv.AcademyID,
		CodeHash:     inv.CodeHash,
		RoleCode:     inv.RoleCode,
		InvitedEmail: inv.InvitedEmail,
		MaxUses:      int32(inv.MaxUses),
		UsedCount:    int32(inv.UsedCount),
		ExpiresAt:    inv.ExpiresAt,
		CreatedBy:    inv.CreatedBy,
		CreatedAt:    inv.CreatedAt,
	})
}

func (r *Repository) GetInvitationByCodeHash(ctx context.Context, academyID uuid.UUID, codeHash string) (*domain.Invitation, error) {
	row, err := r.q.GetInvitationByCodeHash(ctx, sqlcgen.GetInvitationByCodeHashParams{
		OrgID:    academyID,
		CodeHash: codeHash,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvitationNotFound
		}
		return nil, err
	}
	return &domain.Invitation{
		ID:           row.ID,
		AcademyID:    row.OrgID,
		CodeHash:     row.CodeHash,
		RoleCode:     row.RoleCode,
		InvitedEmail: row.InvitedEmail,
		MaxUses:      int(row.MaxUses),
		UsedCount:    int(row.UsedCount),
		ExpiresAt:    row.ExpiresAt.UTC(),
		RevokedAt:    row.RevokedAt,
		CreatedBy:    row.CreatedBy,
		CreatedAt:    row.CreatedAt.UTC(),
	}, nil
}

func (r *Repository) IncrementInvitationUse(ctx context.Context, academyID, invitationID uuid.UUID) error {
	rows, err := r.q.IncrementInvitationUse(ctx, sqlcgen.IncrementInvitationUseParams{
		OrgID: academyID,
		ID:    invitationID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrInvitationExhausted
	}
	return nil
}

func (r *Repository) ListInvitations(ctx context.Context, academyID uuid.UUID) ([]*domain.Invitation, error) {
	rows, err := r.q.ListInvitations(ctx, academyID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Invitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, &domain.Invitation{
			ID:           row.ID,
			AcademyID:    row.OrgID,
			CodeHash:     row.CodeHash,
			RoleCode:     row.RoleCode,
			InvitedEmail: row.InvitedEmail,
			MaxUses:      int(row.MaxUses),
			UsedCount:    int(row.UsedCount),
			ExpiresAt:    row.ExpiresAt.UTC(),
			RevokedAt:    row.RevokedAt,
			CreatedBy:    row.CreatedBy,
			CreatedAt:    row.CreatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) RevokeInvitation(ctx context.Context, academyID, invitationID uuid.UUID, now time.Time) error {
	ts := now.UTC()
	rows, err := r.q.RevokeInvitation(ctx, sqlcgen.RevokeInvitationParams{
		OrgID:     academyID,
		ID:        invitationID,
		RevokedAt: &ts,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrInvitationNotFound
	}
	return nil
}

func (r *Repository) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	row, err := r.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return toDomainUser(row.ID, row.Email, row.PasswordHash, row.FirstName, row.LastName, row.Status, row.IsChild, row.ChildOrgID, row.Username, row.PinHash, row.PrimaryGuardianID, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	row, err := r.q.GetUserByEmail(ctx, &email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return toDomainUser(row.ID, row.Email, row.PasswordHash, row.FirstName, row.LastName, row.Status, row.IsChild, row.ChildOrgID, row.Username, row.PinHash, row.PrimaryGuardianID, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) CreateAdultUser(ctx context.Context, u *domain.User) error {
	return r.q.InsertAdultUser(ctx, sqlcgen.InsertAdultUserParams{
		ID:           u.ID,
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
		FirstName:    u.FirstName,
		LastName:     u.LastName,
		Status:       u.Status,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	})
}

func (r *Repository) CreateChildProfile(ctx context.Context, u *domain.User) error {
	err := r.q.InsertChildProfile(ctx, sqlcgen.InsertChildProfileParams{
		ID:                u.ID,
		FirstName:         u.FirstName,
		LastName:          u.LastName,
		Status:            u.Status,
		ChildOrgID:        u.ChildAcademyID,
		Username:          u.Username,
		PinHash:           u.PINHash,
		PrimaryGuardianID: u.PrimaryGuardianID,
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrChildUsernameTaken
		}
		return err
	}
	return nil
}

func (r *Repository) GetChildByUsername(ctx context.Context, academyID uuid.UUID, username string) (*domain.User, error) {
	row, err := r.q.GetChildByUsername(ctx, sqlcgen.GetChildByUsernameParams{
		ChildOrgID: &academyID,
		Username:   &username,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	return toDomainUser(row.ID, row.Email, row.PasswordHash, row.FirstName, row.LastName, row.Status, row.IsChild, row.ChildOrgID, row.Username, row.PinHash, row.PrimaryGuardianID, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) EnsureMembership(ctx context.Context, academyID, userID uuid.UUID) error {
	return r.q.EnsureMembership(ctx, sqlcgen.EnsureMembershipParams{
		OrgID:  academyID,
		UserID: userID,
	})
}

func (r *Repository) HasActiveMembership(ctx context.Context, academyID, userID uuid.UUID) (bool, error) {
	return r.q.HasActiveMembership(ctx, sqlcgen.HasActiveMembershipParams{
		OrgID:  academyID,
		UserID: userID,
	})
}

func (r *Repository) LinkGuardianChild(ctx context.Context, academyID, guardianID, childID uuid.UUID, relationship string) error {
	if relationship == "" {
		relationship = "parent"
	}
	return r.q.LinkGuardianChild(ctx, sqlcgen.LinkGuardianChildParams{
		OrgID:          academyID,
		GuardianUserID: guardianID,
		ChildUserID:    childID,
		Relationship:   relationship,
	})
}

func (r *Repository) IsGuardianOf(ctx context.Context, academyID, guardianID, childID uuid.UUID) (bool, error) {
	return r.q.CheckGuardianChildLink(ctx, sqlcgen.CheckGuardianChildLinkParams{
		OrgID:          academyID,
		GuardianUserID: guardianID,
		ChildUserID:    childID,
	})
}

func (r *Repository) ListGuardianChildren(ctx context.Context, academyID, guardianID uuid.UUID) ([]*domain.User, error) {
	rows, err := r.q.ListGuardianChildren(ctx, sqlcgen.ListGuardianChildrenParams{
		OrgID:          academyID,
		GuardianUserID: guardianID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainUser(row.ID, row.Email, row.PasswordHash, row.FirstName, row.LastName, row.Status, row.IsChild, row.ChildOrgID, row.Username, row.PinHash, row.PrimaryGuardianID, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *Repository) ListChildGuardianIDs(ctx context.Context, academyID, childID uuid.UUID) ([]uuid.UUID, error) {
	return r.q.ListChildGuardianIDs(ctx, sqlcgen.ListChildGuardianIDsParams{
		OrgID:       academyID,
		ChildUserID: childID,
	})
}

func (r *Repository) UpdateAccountProfile(ctx context.Context, userID uuid.UUID, firstName, lastName string, now time.Time) error {
	rows, err := r.q.UpdateAccountProfile(ctx, sqlcgen.UpdateAccountProfileParams{
		ID:        userID,
		FirstName: firstName,
		LastName:  lastName,
		UpdatedAt: now.UTC(),
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (r *Repository) CreateAuthSession(ctx context.Context, s *domain.AuthSession) error {
	return r.q.InsertAuthSession(ctx, sqlcgen.InsertAuthSessionParams{
		ID:          s.ID,
		OrgID:       s.AcademyID,
		UserID:      s.UserID,
		RefreshHash: s.RefreshHash,
		ExpiresAt:   s.ExpiresAt,
		CreatedAt:   s.CreatedAt,
	})
}

func (r *Repository) GetAuthSessionByRefreshHash(ctx context.Context, academyID uuid.UUID, refreshHash string) (*domain.AuthSession, error) {
	row, err := r.q.GetAuthSessionByRefreshHash(ctx, sqlcgen.GetAuthSessionByRefreshHashParams{
		OrgID:       academyID,
		RefreshHash: refreshHash,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	return &domain.AuthSession{
		ID:          row.ID,
		AcademyID:   row.OrgID,
		UserID:      row.UserID,
		RefreshHash: row.RefreshHash,
		ExpiresAt:   row.ExpiresAt.UTC(),
		RevokedAt:   row.RevokedAt,
		CreatedAt:   row.CreatedAt.UTC(),
	}, nil
}

func (r *Repository) RevokeAuthSessionByRefreshHash(ctx context.Context, academyID uuid.UUID, refreshHash string, now time.Time) error {
	rows, err := r.q.RevokeAuthSessionByRefreshHash(ctx, sqlcgen.RevokeAuthSessionByRefreshHashParams{
		OrgID:       academyID,
		RefreshHash: refreshHash,
		RevokedAt:   &now,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrInvalidCredentials
	}
	return nil
}

func toDomainUser(
	id uuid.UUID,
	email, passwordHash *string,
	firstName, lastName, status string,
	isChild bool,
	childOrgID *uuid.UUID,
	username, pinHash *string,
	primaryGuardianID *uuid.UUID,
	createdAt, updatedAt time.Time,
) *domain.User {
	return &domain.User{
		ID:                id,
		Email:             email,
		PasswordHash:      passwordHash,
		FirstName:         firstName,
		LastName:          lastName,
		Status:            status,
		IsChild:           isChild,
		ChildAcademyID:    childOrgID,
		Username:          username,
		PINHash:           pinHash,
		PrimaryGuardianID: primaryGuardianID,
		CreatedAt:         createdAt.UTC(),
		UpdatedAt:         updatedAt.UTC(),
	}
}
