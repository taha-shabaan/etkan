package library

import (
	libhttp "github.com/etkan/server/internal/modules/library/adapters/http"
	libapp "github.com/etkan/server/internal/modules/library/app"
	"github.com/etkan/server/internal/modules/library/domain"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

type Module struct {
	svc     *libapp.Service
	handler *libhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	storageClient storage.Client,
	clk clock.Clock,
	storageQuotaOverride int64,
	subdomainMW gin.HandlerFunc,
	requireAuthMW gin.HandlerFunc,
) *Module {
	svc := libapp.NewService(repo, txManager, storageClient, clk, storageQuotaOverride)
	h := libhttp.NewHandler(svc, subdomainMW, requireAuthMW)
	return &Module{svc: svc, handler: h}
}

func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}
