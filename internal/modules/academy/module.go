// Package academy is the composition entrypoint for the Academy Bounded Context.
package academy

import (
	academyhttp "github.com/etkan/server/internal/modules/academy/adapters/http"
	"github.com/etkan/server/internal/modules/academy/app"
	"github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

// Module encapsulates the Academy Bounded Context behind a small interface.
type Module struct {
	service *app.Service
	handler *academyhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	outboxWriter outbox.Writer,
	clk clock.Clock,
	baseDomain string,
) *Module {
	svc := app.NewService(repo, txManager, outboxWriter, clk, baseDomain)
	return &Module{
		service: svc,
		handler: academyhttp.NewHandler(svc, baseDomain),
	}
}

// Facade returns the narrow cross-context read/write contract.
func (m *Module) Facade() contracts.Facade {
	return m.service
}

// MountRoutes attaches Academy HTTP endpoints onto the /api/v1 router group.
func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}

// SubdomainMiddleware exposes the Academy subdomain guard for other tenant-scoped routes.
func (m *Module) SubdomainMiddleware() gin.HandlerFunc {
	return m.handler.ResolveSubdomain()
}
