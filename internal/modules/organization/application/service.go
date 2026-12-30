package application

import (
	"context"
	"strings"
	"time"

	"github.com/etkan/server/internal/modules/organization/contracts"
	"github.com/etkan/server/internal/modules/organization/domain"
	"github.com/google/uuid"
)

const DefaultBaseDomain = "etkan.com"

type Repository interface {
	Create(ctx context.Context, org domain.Organization) (domain.Organization, error)
	GetByID(ctx context.Context, orgID string) (domain.Organization, error)
	GetBySlug(ctx context.Context, slug string) (domain.Organization, error)
	ListUserPermissions(ctx context.Context, orgID, userID string) ([]string, error)
	IsActiveMember(ctx context.Context, orgID, userID string) (bool, error)
}

type Service struct {
	repo       Repository
	baseDomain string
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, baseDomain: DefaultBaseDomain}
}

func (s *Service) SetBaseDomain(baseDomain string) {
	if strings.TrimSpace(baseDomain) != "" {
		s.baseDomain = strings.ToLower(strings.TrimSpace(baseDomain))
	}
}

func (s *Service) CreateAcademy(ctx context.Context, input contracts.CreateAcademyInput) (contracts.OrgView, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return contracts.OrgView{}, domain.ErrInvalidName
	}

	slug, err := domain.ValidateSlug(input.Slug)
	if err != nil {
		return contracts.OrgView{}, err
	}

	defaultLocale, err := domain.ValidateLocale(input.DefaultLocale)
	if err != nil {
		return contracts.OrgView{}, err
	}

	now := time.Now().UTC()
	org := domain.Organization{
		ID:            uuid.New().String(),
		Name:          name,
		Slug:          slug,
		Plan:          "free_solo",
		Status:        "active",
		DefaultLocale: defaultLocale,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	created, err := s.repo.Create(ctx, org)
	if err != nil {
		return contracts.OrgView{}, err
	}
	return s.toView(created), nil
}

func (s *Service) GetOrg(ctx context.Context, orgID string) (contracts.OrgView, error) {
	org, err := s.repo.GetByID(ctx, orgID)
	if err != nil {
		return contracts.OrgView{}, err
	}
	return s.toView(org), nil
}

func (s *Service) ResolveSlug(ctx context.Context, slug string) (contracts.OrgView, error) {
	normalized := strings.ToLower(strings.TrimSpace(slug))
	org, err := s.repo.GetBySlug(ctx, normalized)
	if err != nil {
		return contracts.OrgView{}, err
	}
	return s.toView(org), nil
}

func (s *Service) ListUserPermissions(ctx context.Context, orgID string, userID string) ([]string, error) {
	return s.repo.ListUserPermissions(ctx, orgID, userID)
}

func (s *Service) IsActiveMember(ctx context.Context, orgID string, userID string) (bool, error) {
	return s.repo.IsActiveMember(ctx, orgID, userID)
}

func (s *Service) toView(org domain.Organization) contracts.OrgView {
	loc := org.DefaultLocale
	if loc == "" {
		loc = "ar"
	}
	return contracts.OrgView{
		ID:            org.ID,
		Name:          org.Name,
		Slug:          org.Slug,
		Subdomain:     org.Slug + "." + s.baseDomain,
		Plan:          org.Plan,
		Status:        org.Status,
		DefaultLocale: loc,
		Direction:     domain.DirectionForLocale(loc),
	}
}
