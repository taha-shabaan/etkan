package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/library/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/library/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) CreateItem(ctx context.Context, item *domain.Item) error {
	return r.q.CreateLibraryItem(ctx, sqlcgen.CreateLibraryItemParams{
		ID:              item.ID,
		OrgID:           item.AcademyID,
		Scope:           item.Scope,
		SubjectCode:     item.SubjectCode,
		ContentType:     item.ContentType,
		Audience:        item.Audience,
		Title:           item.Title,
		Description:     item.Description,
		ArticleBody:     item.ArticleBody,
		FileKey:         item.FileKey,
		FileUrl:         item.FileURL,
		FileContentType: item.FileContentType,
		FileSizeBytes:   item.FileSizeBytes,
		CreatedBy:       item.CreatedBy,
		CreatedAt:       item.CreatedAt.UTC(),
		UpdatedAt:       item.UpdatedAt.UTC(),
	})
}

func (r *Repository) GetItemByID(ctx context.Context, academyID, itemID uuid.UUID) (*domain.Item, error) {
	row, err := r.q.GetLibraryItemByID(ctx, sqlcgen.GetLibraryItemByIDParams{
		OrgID: &academyID,
		ID:    itemID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrItemNotFound
		}
		return nil, err
	}
	it := toDomainItem(row)
	return &it, nil
}

func (r *Repository) ListItems(ctx context.Context, filter domain.ListFilter) ([]domain.Item, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.q.ListLibraryItems(ctx, sqlcgen.ListLibraryItemsParams{
		OrgID:               &filter.AcademyID,
		Limit:               limit,
		ScopeFilter:         filter.Scope,
		SubjectCode:         filter.SubjectCode,
		ContentType:         filter.ContentType,
		IncludeTeachersOnly: filter.IncludeTeachersOnly,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Item, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainItem(row))
	}
	return out, nil
}

func (r *Repository) UpdateAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, title, description, articleBody, subjectCode, audience string, updatedAt time.Time) (*domain.Item, error) {
	row, err := r.q.UpdateAcademyLibraryItem(ctx, sqlcgen.UpdateAcademyLibraryItemParams{
		OrgID:       &academyID,
		ID:          itemID,
		Title:       title,
		Description: description,
		ArticleBody: articleBody,
		SubjectCode: subjectCode,
		Audience:    audience,
		UpdatedAt:   updatedAt.UTC(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrItemNotFound
		}
		return nil, err
	}
	it := toDomainItem(row)
	return &it, nil
}

func (r *Repository) DeleteAcademyItem(ctx context.Context, academyID, itemID uuid.UUID) (*domain.Item, error) {
	row, err := r.q.DeleteAcademyLibraryItem(ctx, sqlcgen.DeleteAcademyLibraryItemParams{
		OrgID: &academyID,
		ID:    itemID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrItemNotFound
		}
		return nil, err
	}
	it := toDomainItem(row)
	return &it, nil
}

func (r *Repository) LockAcademyStorage(ctx context.Context, academyID uuid.UUID) error {
	return r.q.LockAcademyStorage(ctx, academyID.String())
}

func (r *Repository) SumAcademyStorageBytes(ctx context.Context, academyID uuid.UUID) (int64, error) {
	return r.q.SumAcademyStorageBytes(ctx, &academyID)
}

func toDomainItem(row sqlcgen.LibraryItem) domain.Item {
	return domain.Item{
		ID:              row.ID,
		AcademyID:       row.OrgID,
		Scope:           row.Scope,
		SubjectCode:     row.SubjectCode,
		ContentType:     row.ContentType,
		Audience:        row.Audience,
		Title:           row.Title,
		Description:     row.Description,
		ArticleBody:     row.ArticleBody,
		FileKey:         row.FileKey,
		FileURL:         row.FileUrl,
		FileContentType: row.FileContentType,
		FileSizeBytes:   row.FileSizeBytes,
		CreatedBy:       row.CreatedBy,
		CreatedAt:       row.CreatedAt.UTC(),
		UpdatedAt:       row.UpdatedAt.UTC(),
	}
}
