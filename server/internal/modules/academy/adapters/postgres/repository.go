package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/academy/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository persists Academy Aggregates via per-module sqlcgen backed by *database.Pool.
// Because *database.Pool honors TxFromContext(ctx), every query automatically joins
// TxManager.WithinTx transactions alongside outbox.PostgresStore and RLS.
type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) Create(ctx context.Context, a *domain.Academy) error {
	err := r.q.CreateAcademy(ctx, sqlcgen.CreateAcademyParams{
		ID:                    a.ID,
		Name:                  a.Name,
		Slug:                  a.Slug.String(),
		Status:                string(a.Status),
		Plan:                  a.Plan,
		DefaultLocale:         a.DefaultLocale.String(),
		AllowSelfRegistration: a.AllowSelfRegistration,
		GraceEndsAt:           normalizeTimePtr(a.GraceEndsAt),
		CreatedAt:             a.CreatedAt,
		UpdatedAt:             a.UpdatedAt,
	})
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
	rows, err := r.q.SaveAcademy(ctx, sqlcgen.SaveAcademyParams{
		ID:                    a.ID,
		Name:                  a.Name,
		Status:                string(a.Status),
		Plan:                  a.Plan,
		DefaultLocale:         a.DefaultLocale.String(),
		AllowSelfRegistration: a.AllowSelfRegistration,
		GraceEndsAt:           normalizeTimePtr(a.GraceEndsAt),
		UpdatedAt:             a.UpdatedAt,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Academy, error) {
	row, err := r.q.GetAcademyByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomain(row.ID, row.Name, row.Slug, row.Status, row.Plan, row.DefaultLocale, row.AllowSelfRegistration, row.GraceEndsAt, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) GetBySlug(ctx context.Context, slug domain.Slug) (*domain.Academy, error) {
	row, err := r.q.GetAcademyBySlug(ctx, slug.String())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomain(row.ID, row.Name, row.Slug, row.Status, row.Plan, row.DefaultLocale, row.AllowSelfRegistration, row.GraceEndsAt, row.CreatedAt, row.UpdatedAt), nil
}

func normalizeTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}

func toDomain(
	id uuid.UUID,
	name, slug, status, plan, defaultLocale string,
	allowSelfRegistration bool,
	graceEndsAt *time.Time,
	createdAt, updatedAt time.Time,
) *domain.Academy {
	return &domain.Academy{
		ID:                    id,
		Name:                  name,
		Slug:                  domain.Slug(slug),
		Status:                domain.Status(status),
		Plan:                  plan,
		DefaultLocale:         domain.Locale(defaultLocale),
		AllowSelfRegistration: allowSelfRegistration,
		GraceEndsAt:           normalizeTimePtr(graceEndsAt),
		CreatedAt:             createdAt.UTC(),
		UpdatedAt:             updatedAt.UTC(),
	}
}
