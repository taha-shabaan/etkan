package contracts

import "context"

// Facade is the public contract for the Academy (organization) module.
type Facade interface {
	CreateAcademy(ctx context.Context, input CreateAcademyInput) (OrgView, error)
	GetOrg(ctx context.Context, orgID string) (OrgView, error)
	ResolveSlug(ctx context.Context, slug string) (OrgView, error)
	ListUserPermissions(ctx context.Context, orgID string, userID string) ([]string, error)
	IsActiveMember(ctx context.Context, orgID string, userID string) (bool, error)
}

type CreateAcademyInput struct {
	Name          string
	Slug          string
	DefaultLocale string
}

type OrgView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Subdomain     string `json:"subdomain"`
	Plan          string `json:"plan"`
	Status        string `json:"status"`
	DefaultLocale string `json:"default_locale"`
	Direction     string `json:"direction"`
}
