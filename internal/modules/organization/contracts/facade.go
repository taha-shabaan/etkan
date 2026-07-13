package contracts

import "context"

type Facade interface {
	GetOrg(ctx context.Context, orgID string) (OrgView, error)
	ResolveSlug(ctx context.Context, slug string) (OrgView, error)
	ListUserPermissions(ctx context.Context, orgID string, userID string) ([]string, error)
	IsActiveMember(ctx context.Context, orgID string, userID string) (bool, error)
}

type OrgView struct {
	ID   string
	Name string
	Slug string
	Plan string
}
