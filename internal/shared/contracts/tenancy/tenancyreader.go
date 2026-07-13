package tenancy

import (
	"context"

	"github.com/google/uuid"
)

// TenantInfo carries the minimal tenant data other modules need.
type TenantInfo struct {
	ID                           uuid.UUID
	Name                         string
	Slug                         string
	Country                      string
	BaseCurrency                 string
	BaseLanguage                 string
	Timezone                     string
	IsActive                     bool
	InventoryValuationMethod     *string // weighted_average | fifo
	InventoryReservationStrategy *string // none | on_order_confirm | on_payment (nil = caller-dependent default)
}

// Reader provides read-only access to tenant data for cross-module consumption.
type Reader interface {
	GetTenant(ctx context.Context, tenantID uuid.UUID) (TenantInfo, error)
	GetTenantBySlug(ctx context.Context, slug string) (TenantInfo, error)
}
