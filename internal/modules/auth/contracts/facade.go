package contracts

import "context"

type Principal struct {
	UserID string
	OrgID  string
	Roles  []string
	Scopes []string
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresInSec int64
}

type Facade interface {
	VerifyAccessToken(ctx context.Context, rawToken string) (Principal, error)
	Can(ctx context.Context, principal Principal, permission string, resourceOrgID string) error
	IssueForUser(ctx context.Context, userID string, orgID string) (TokenPair, error)
}
