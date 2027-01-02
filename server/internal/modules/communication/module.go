package communication

import (
	"context"
	"log/slog"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	commhttp "github.com/etkan/server/internal/modules/communication/adapters/http"
	"github.com/etkan/server/internal/modules/communication/adapters/ws"
	"github.com/etkan/server/internal/modules/communication/app"
	"github.com/etkan/server/internal/modules/communication/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type hubBroadcaster struct {
	hub *ws.Hub
}

func (b *hubBroadcaster) Broadcast(ctx context.Context, msg app.BroadcastMessage) error {
	return b.hub.Publish(ctx, ws.Envelope{
		Type:             msg.Type,
		AcademyID:        msg.AcademyID,
		ConversationID:   msg.ConversationID,
		BroadcastAcademy: msg.BroadcastAcademy,
		RecipientUserIDs: msg.RecipientUserIDs,
		Payload:          msg.Payload,
	})
}

type Module struct {
	service *app.Service
	hub     *ws.Hub
	handler *commhttp.Handler
}

func NewModule(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	academyFacade academycontracts.Facade,
	identityFacade identitycontracts.Facade,
	iamReader iamreader.Reader,
	storageClient storage.Client,
	redisClient *redis.Client,
	tokenMgr security.TokenManager,
	baseDomain string,
	channelPrefix string,
	allowedOrigins []string,
	logger *slog.Logger,
	clk clock.Clock,
	subdomainMW gin.HandlerFunc,
	requireAuthMW gin.HandlerFunc,
) *Module {
	hub := ws.NewHub(redisClient, channelPrefix, logger)
	svc := app.NewService(
		repo,
		txManager,
		academyFacade,
		identityFacade,
		iamReader,
		storageClient,
		&hubBroadcaster{hub: hub},
		clk,
	)
	return &Module{
		service: svc,
		hub:     hub,
		handler: commhttp.NewHandler(svc, hub, academyFacade, iamReader, tokenMgr, baseDomain, allowedOrigins, subdomainMW, requireAuthMW),
	}
}

func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}

func (m *Module) Close() {
	if m.hub != nil {
		m.hub.Close()
	}
}
