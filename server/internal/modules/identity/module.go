// Package identity is the composition entrypoint for the Identity Bounded Context.
package identity

import (
	identityhttp "github.com/etkan/server/internal/modules/identity/adapters/http"
	"github.com/etkan/server/internal/modules/identity/app"
	"github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/modules/identity/domain"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

// Module encapsulates the Identity Bounded Context.
type Module struct {
	service *app.Service
	handler *identityhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	passwordHash security.PasswordHasher,
	tokenHash security.SecureTokenHasher,
	tokenMgr security.TokenManager,
	roleAssigner app.RoleAssigner,
	clk clock.Clock,
	subdomainMW, requireAuthMW gin.HandlerFunc,
) *Module {
	svc := app.NewService(repo, txManager, passwordHash, tokenHash, tokenMgr, roleAssigner, clk)
	return &Module{
		service: svc,
		handler: identityhttp.NewHandler(svc, subdomainMW, requireAuthMW),
	}
}

// Facade returns the narrow read-only cross-context contract.
func (m *Module) Facade() contracts.Facade {
	return m.service
}

// SetAcademyCreator wires Academy creation for atomic Owner signup.
func (m *Module) SetAcademyCreator(ac app.AcademyCreator) {
	m.service.SetAcademyCreator(ac)
}

// SetCookieDomain configures the optional parent cookie domain for cross-subdomain sessions.
func (m *Module) SetCookieDomain(domain string) {
	m.handler.SetCookieDomain(domain)
}

// MountRoutes attaches Identity HTTP endpoints onto /api/v1.
func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}
