// Package contracts exposes the narrow read-only Facade and event constants for the Identity Bounded Context.
package contracts

import (
	"context"

	"github.com/google/uuid"
)

const (
	EventMemberJoined        = "identity.member.joined"
	EventChildProfileCreated = "identity.child_profile.created"
)

// UserView is a read-only cross-context projection of an Etkan user or Child Profile.
type UserView struct {
	ID        string  `json:"id"`
	Email     *string `json:"email,omitempty"`
	Username  *string `json:"username,omitempty"`
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	IsChild   bool    `json:"is_child"`
	Status    string  `json:"status"`
}

// Facade is the narrow read-only cross-context interface of the Identity Bounded Context.
type Facade interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (UserView, error)
	IsGuardianOf(ctx context.Context, academyID, guardianID, childID uuid.UUID) (bool, error)
	ListChildIDsByGuardian(ctx context.Context, academyID, guardianID uuid.UUID) ([]uuid.UUID, error)
	ListGuardianIDsByChild(ctx context.Context, academyID, childID uuid.UUID) ([]uuid.UUID, error)
}
