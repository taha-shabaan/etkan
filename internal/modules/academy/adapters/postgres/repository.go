package postgres

import (
	"context"
	"errors"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository persists Academy Aggregates in the organizations table.
type Repository struct {
	pool *pgxpool.Pool
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, a *domain.Academy) error {
	const q = `
		INSERT INTO organizations (id, name, slug, status, plan, default_locale, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.pool.Exec(ctx, q,
		a.ID, a.Name, a.Slug.String(), string(a.Status), a.Plan, a.DefaultLocale.String(), a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrSlugTaken
		}
		return err
	}
	return nil
}

func (r *Repository) Save(ctx context.Context, a *domain.Academy) error {
	const q = `
		UPDATE organizations
		SET name = $2, status = $3, plan = $4, default_locale = $5, updated_at = $6
		WHERE id = $1
	`
	tag, err := r.pool.Exec(ctx, q,
		a.ID, a.Name, string(a.Status), a.Plan, a.DefaultLocale.String(), a.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Academy, error) {
	const q = `
		SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
		FROM organizations
		WHERE id = $1
	`
	return r.scanOne(r.pool.QueryRow(ctx, q, id))
}

func (r *Repository) GetBySlug(ctx context.Context, slug domain.Slug) (*domain.Academy, error) {
	const q = `
		SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
		FROM organizations
		WHERE slug = $1
	`
	return r.scanOne(r.pool.QueryRow(ctx, q, slug.String()))
}

func (r *Repository) scanOne(row pgx.Row) (*domain.Academy, error) {
	var (
		a          domain.Academy
		rawSlug    string
		rawStatus  string
		rawLocale  string
	)
	err := row.Scan(&a.ID, &a.Name, &rawSlug, &rawStatus, &a.Plan, &rawLocale, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	a.Slug = domain.Slug(rawSlug)
	a.Status = domain.Status(rawStatus)
	a.DefaultLocale = domain.Locale(rawLocale)
	return &a, nil
}
