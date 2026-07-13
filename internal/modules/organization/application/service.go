package application

import (
	"context"

	"github.com/etkan/server/internal/modules/organization/contracts"
	"github.com/etkan/server/internal/modules/organization/domain"
)

type Repository interface {
	GetByID(ctx context.Context, orgID string) (domain.Organization, error)
	GetBySlug(ctx context.Context, slug string) (domain.Organization, error)
	ListUserPermissions(ctx context.Context, orgID, userID string) ([]string, error)
	IsActiveMember(ctx context.Context, orgID, userID string) (bool, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetOrg(ctx context.Context, orgID string) (contracts.OrgView, error) {
	org, err := s.repo.GetByID(ctx, orgID)
	if err != nil {
		return contracts.OrgView{}, err
	}
	return contracts.OrgView{ID: org.ID, Name: org.Name, Slug: org.Slug, Plan: org.Plan}, nil
}

func (s *Service) ResolveSlug(ctx context.Context, slug string) (contracts.OrgView, error) {
	org, err := s.repo.GetBySlug(ctx, slug)
	if err != nil {
		return contracts.OrgView{}, err
	}
	return contracts.OrgView{ID: org.ID, Name: org.Name, Slug: org.Slug, Plan: org.Plan}, nil
}

func (s *Service) ListUserPermissions(ctx context.Context, orgID string, userID string) ([]string, error) {
	return s.repo.ListUserPermissions(ctx, orgID, userID)
}

func (s *Service) IsActiveMember(ctx context.Context, orgID string, userID string) (bool, error) {
	return s.repo.IsActiveMember(ctx, orgID, userID)
}
