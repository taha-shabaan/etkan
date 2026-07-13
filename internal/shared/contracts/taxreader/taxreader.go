package taxreader

import (
	"context"

	"github.com/google/uuid"
)

// TaxRate is a read-model for VAT / sales tax percentages.
type TaxRate struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Name        string
	RatePercent string
	Country     *string
	IsDefault   bool
}

// TaxGroup is a bundled set of stacked tax components (additive percentages).
type TaxGroup struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	IsDefault bool
	Rates     []TaxRate
}

// Reader exposes tenant-scoped tax configuration for invoicing/order modules without embedding SQL.
type Reader interface {
	GetTaxRate(ctx context.Context, tenantID, rateID uuid.UUID) (*TaxRate, error)
	GetTaxGroup(ctx context.Context, tenantID, groupID uuid.UUID) (*TaxGroup, error)
	GetDefaultVATRateForCountry(ctx context.Context, tenantID uuid.UUID, countryISO string) (*TaxRate, error)
}
