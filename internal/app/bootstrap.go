// Package app is the single Composition Root shared by cmd/etkan-api and httptest integration tests.
package app

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/etkan/server/internal/modules/academy"
	academymem "github.com/etkan/server/internal/modules/academy/adapters/memory"
	academypg "github.com/etkan/server/internal/modules/academy/adapters/postgres"
	academydomain "github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/clock"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/events/internalbus"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/platform/http/routing"
	"github.com/etkan/server/internal/platform/idgen"
	contractbus "github.com/etkan/server/internal/shared/contracts/bus"
	contractclock "github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Options holds the minimal runtime settings needed to construct the application.
type Options struct {
	BaseDomain  string
	CORSOrigins []string
}

// ExternalPorts holds swappable infrastructure and third-party adapters.
// Production wires real Postgres, Resend/SES, S3/R2, Zoom, Paymob;
// Tests wire TestDB, FakeClock, EmailSpy, StorageSpy.
type ExternalPorts struct {
	Logger  *slog.Logger
	DB      *database.Pool
	Redis   *redis.Client
	Clock   contractclock.Clock
	Email   email.Sender
	Storage storage.Client
	Outbox  outbox.Store
}

// Application exposes the wired Gin router, EventBus, and Outbox dispatcher.
type Application struct {
	Router     *gin.Engine
	EventBus   contractbus.EventBus
	Outbox     outbox.Store
	Dispatcher *outbox.Dispatcher
	Academy    *academy.Module
}

// New constructs the full Etkan Modular Monolith through one composition root.
func New(opts Options, ports ExternalPorts) (*Application, error) {
	logger := ports.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	clk := ports.Clock
	if clk == nil {
		clk = clock.NewReal()
	}
	baseDomain := opts.BaseDomain
	if baseDomain == "" {
		baseDomain = "etkan.com"
	}
	corsOrigins := opts.CORSOrigins
	if len(corsOrigins) == 0 {
		corsOrigins = []string{"*"}
	}

	translator, err := i18n.NewEmbeddedTranslator()
	if err != nil {
		return nil, fmt.Errorf("init translator: %w", err)
	}

	eventBus := internalbus.New(logger)
	outboxStore := ports.Outbox
	if outboxStore == nil {
		if ports.DB != nil {
			outboxStore = outbox.NewPostgresStore(ports.DB)
		} else {
			outboxStore = outbox.NewMemoryStore()
		}
	}
	dispatcher := outbox.NewDispatcher(outboxStore, eventBus, logger)

	var (
		academyRepo academydomain.Repository
		txManager   unitofwork.TxManager
	)
	if ports.DB != nil {
		academyRepo = academypg.NewRepository(ports.DB)
		txManager = database.NewTxManager(ports.DB)
	} else {
		academyRepo = academymem.NewRepository()
	}
	academyMod := academy.NewModule(academyRepo, txManager, outboxStore, clk, baseDomain)

	router := routing.NewRouter(logger, idgen.NewUUIDGenerator(logger), corsOrigins, translator)
	routing.MountHealth(router, ports.DB)
	v1 := routing.APIv1(router)
	academyMod.MountRoutes(v1)

	return &Application{
		Router:     router,
		EventBus:   eventBus,
		Outbox:     outboxStore,
		Dispatcher: dispatcher,
		Academy:    academyMod,
	}, nil
}
