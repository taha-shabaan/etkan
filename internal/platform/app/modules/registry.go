// Package modules provides default module wiring for the application container.
package modules

import (
	"log/slog"
	"github.com/etkan/server/internal/platform/app/container"
	"github.com/etkan/server/internal/platform/module"
)

// DefaultRegistry returns all HTTP modules in initialization order.
// Tenancy and IAM must run before catalog; inventory must run after catalog.
// CRM runs after inventory and purchasing so address owner validation can use their readers.
// Sales consumes CrmReader — initialize CRM before sales.
func DefaultRegistry(logger *slog.Logger, ctr *container.Container) *module.Registry {
	return module.NewRegistry(logger,
		// tenancy.New(ctr),
		// iam.New(ctr),
		// taxation.New(ctr),
		// accounting.New(ctr),
		// catalog.New(ctr),
		// inventory.New(ctr),
		// purchasing.New(ctr),
		// crm.New(ctr),
		// sales.New(ctr),
		// payments.New(ctr),
	)
}
