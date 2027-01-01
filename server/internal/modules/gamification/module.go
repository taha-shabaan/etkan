package gamification

import (
	gamhttp "github.com/etkan/server/internal/modules/gamification/adapters/http"
	gamapp "github.com/etkan/server/internal/modules/gamification/app"
	"github.com/etkan/server/internal/modules/gamification/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

type Module struct {
	svc     *gamapp.Service
	handler *gamhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	identityFacade identitycontracts.Facade,
	clk clock.Clock,
	subdomainMW gin.HandlerFunc,
	requireAuthMW gin.HandlerFunc,
) *Module {
	svc := gamapp.NewService(repo, txManager, identityFacade, clk)
	h := gamhttp.NewHandler(svc, subdomainMW, requireAuthMW)
	return &Module{svc: svc, handler: h}
}

func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}
