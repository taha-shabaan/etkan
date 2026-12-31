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

func (r *Repository) Create(_ context.Context, a *domain.Academy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.bySlug[a.Slug]; exists {
		return domain.ErrSlugTaken
	}
	cp := *a
	r.byID[a.ID] = &cp
	r.bySlug[a.Slug] = a.ID
	return nil
}

func (r *Repository) Save(_ context.Context, a *domain.Academy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[a.ID]; !exists {
		return domain.ErrNotFound
	}
	cp := *a
	r.byID[a.ID] = &cp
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
	cp := *a
	return &cp, nil
}

func (r *Repository) GetBySlug(_ context.Context, slug domain.Slug) (*domain.Academy, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.bySlug[slug]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *r.byID[id]
	return &cp, nil
}
