package postgres

import (
	"context"
	"errors"

	"github.com/etkan/server/internal/modules/organization/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository persists Academy tenants in the organizations table.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, org domain.Organization) (domain.Organization, error) {
	const q = `
		INSERT INTO organizations (id, name, slug, status, plan, default_locale, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, name, slug, status, plan, default_locale, created_at, updated_at
	`
	var out domain.Organization
	err := r.pool.QueryRow(ctx, q,
		org.ID, org.Name, org.Slug, org.Status, org.Plan, org.DefaultLocale, org.CreatedAt, org.UpdatedAt,
	).Scan(&out.ID, &out.Name, &out.Slug, &out.Status, &out.Plan, &out.DefaultLocale, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.Organization{}, domain.ErrSlugTaken
		}
		return domain.Organization{}, err
	}
	return out, nil
}

func (r *Repository) GetByID(ctx context.Context, orgID string) (domain.Organization, error) {
	const q = `
		SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
		FROM organizations
		WHERE id = $1
	`
	var out domain.Organization
	err := r.pool.QueryRow(ctx, q, orgID).
		Scan(&out.ID, &out.Name, &out.Slug, &out.Status, &out.Plan, &out.DefaultLocale, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Organization{}, domain.ErrNotFound
		}
		return domain.Organization{}, err
	}
	return out, nil
}

func (r *Repository) GetBySlug(ctx context.Context, slug string) (domain.Organization, error) {
	const q = `
		SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
		FROM organizations
		WHERE slug = $1
	`
	var out domain.Organization
	err := r.pool.QueryRow(ctx, q, slug).
		Scan(&out.ID, &out.Name, &out.Slug, &out.Status, &out.Plan, &out.DefaultLocale, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Organization{}, domain.ErrNotFound
		}
		return domain.Organization{}, err
	}
	return out, nil
}

func (r *Repository) ListUserPermissions(_ context.Context, _, _ string) ([]string, error) {
	// Normalized RBAC tables land in ticket #3.
	return nil, nil
}

func (r *Repository) IsActiveMember(ctx context.Context, orgID, userID string) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM organization_memberships
			WHERE org_id = $1 AND user_id = $2 AND status = 'active'
		)
	`
	var exists bool
	if err := r.pool.QueryRow(ctx, q, orgID, userID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}
