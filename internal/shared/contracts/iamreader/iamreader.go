// Package iamreader defines the cross-module read contract for IAM data.
package iamreader

import (
	"context"

	"github.com/google/uuid"
)

// UserAuth is the effective permission and role snapshot for a user in a tenant.
type UserAuth struct {
	Permissions []string
	Roles       []string
}

// Reader provides read-only access to IAM data for cross-module consumption.
type Reader interface {
	// LoadUserAuth loads permission codes and role names in a single database round-trip.
	LoadUserAuth(ctx context.Context, tenantID, userID uuid.UUID) (UserAuth, error)
}
