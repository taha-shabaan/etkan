package curriculum

import (
	currhttp "github.com/etkan/server/internal/modules/curriculum/adapters/http"
	currapp "github.com/etkan/server/internal/modules/curriculum/app"
	"github.com/etkan/server/internal/modules/curriculum/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

type Module struct {
	svc     *currapp.Service
	handler *currhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	identityFacade identitycontracts.Facade,
	iamReader iamreader.Reader,
	registry *domain.ExtensionRegistry,
	clk clock.Clock,
	subdomainMW gin.HandlerFunc,
	requireAuthMW gin.HandlerFunc,
) *Module {
	svc := currapp.NewService(repo, txManager, identityFacade, iamReader, registry, clk)
	h := currhttp.NewHandler(svc, subdomainMW, requireAuthMW)
	return &Module{svc: svc, handler: h}
}

func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}
