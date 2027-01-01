package memory

import (
	"context"
	"sync"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
)

// Repository is a thread-safe in-memory adapter for the Academy domain.
type Repository struct {
	mu     sync.RWMutex
	byID   map[uuid.UUID]*domain.Academy
	bySlug map[domain.Slug]uuid.UUID
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository() *Repository {
	return &Repository{
		byID:   make(map[uuid.UUID]*domain.Academy),
		bySlug: make(map[domain.Slug]uuid.UUID),
	}
}

func cloneAcademy(a *domain.Academy) *domain.Academy {
	cp := *a
	if a.GraceEndsAt != nil {
		ts := a.GraceEndsAt.UTC()
		cp.GraceEndsAt = &ts
	}
	return &cp
}

func (r *Repository) Create(_ context.Context, a *domain.Academy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.bySlug[a.Slug]; exists {
		return domain.ErrSlugTaken
	}
	r.byID[a.ID] = cloneAcademy(a)
	r.bySlug[a.Slug] = a.ID
	return nil
}

func (r *Repository) Save(_ context.Context, a *domain.Academy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[a.ID]; !exists {
		return domain.ErrNotFound
	}
	r.byID[a.ID] = cloneAcademy(a)
	r.bySlug[a.Slug] = a.ID
	return nil
}

func (r *Repository) GetByID(_ context.Context, id uuid.UUID) (*domain.Academy, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneAcademy(a), nil
}

func (r *Repository) GetBySlug(_ context.Context, slug domain.Slug) (*domain.Academy, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.bySlug[slug]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneAcademy(r.byID[id]), nil
}
