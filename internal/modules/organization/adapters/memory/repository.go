package memory

import (
	"context"
	"sync"

	"github.com/etkan/server/internal/modules/organization/domain"
)

// Repository is a thread-safe in-memory implementation for fast tests and local runs without Postgres.
type Repository struct {
	mu     sync.RWMutex
	byID   map[string]domain.Organization
	bySlug map[string]string
}

func NewRepository() *Repository {
	return &Repository{
		byID:   make(map[string]domain.Organization),
		bySlug: make(map[string]string),
	}
}

func (r *Repository) Create(_ context.Context, org domain.Organization) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.bySlug[org.Slug]; exists {
		return domain.Organization{}, domain.ErrSlugTaken
	}
	r.byID[org.ID] = org
	r.bySlug[org.Slug] = org.ID
	return org, nil
}

func (r *Repository) GetByID(_ context.Context, orgID string) (domain.Organization, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	org, ok := r.byID[orgID]
	if !ok {
		return domain.Organization{}, domain.ErrNotFound
	}
	return org, nil
}

func (r *Repository) GetBySlug(_ context.Context, slug string) (domain.Organization, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.bySlug[slug]
	if !ok {
		return domain.Organization{}, domain.ErrNotFound
	}
	return r.byID[id], nil
}

func (r *Repository) ListUserPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (r *Repository) IsActiveMember(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
