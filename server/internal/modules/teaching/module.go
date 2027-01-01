package teaching

import (
	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	teachinghttp "github.com/etkan/server/internal/modules/teaching/adapters/http"
	"github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
)

type Module struct {
	service *app.Service
	handler *teachinghttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	academyFacade academycontracts.Facade,
	outboxWriter outbox.Writer,
	clk clock.Clock,
	meetingDeps app.MeetingDeps,
	subdomainMW gin.HandlerFunc,
	requireAuthMW gin.HandlerFunc,
) *Module {
	svc := app.NewService(repo, txManager, academyFacade, outboxWriter, clk, meetingDeps)
	return &Module{
		service: svc,
		handler: teachinghttp.NewHandler(svc, subdomainMW, requireAuthMW, meetingDeps.CallbackBaseURL),
	}
}

func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}
