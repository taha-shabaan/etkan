package contracts

import "context"

type Facade interface {
	GetUser(ctx context.Context, orgID string, userID string) (UserView, error)
	FindByEmail(ctx context.Context, email string) (UserView, error)
	EnsureTeacher(ctx context.Context, orgID string, userID string) error
}

type UserView struct {
	ID        string
	OrgID     string
	Email     string
	FirstName string
	LastName  string
	Status    string
}
