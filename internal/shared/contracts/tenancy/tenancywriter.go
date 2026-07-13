// Package tenancywriter defines the contract for tenant write operations.
// Used by modules that need to create tenants (e.g., IAM during registration).
package tenancy

import (
	"context"

	"github.com/google/uuid"
)

// CreateTenantInput contains the data needed to create a new tenant.
type CreateTenantInput struct {
	ID           uuid.UUID
	Name         string
	Slug         string
	Country      string
	BaseCurrency string
	Timezone     string
}

// TenantResult contains the minimal data returned after tenant creation.
type TenantResult struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// Writer provides write operations for tenants across module boundaries.
type Writer interface {
	// CreateTenant creates a new tenant. Called during registration.
	// The operation participates in the caller's transaction via context.
	CreateTenant(ctx context.Context, input CreateTenantInput) (TenantResult, error)
}
