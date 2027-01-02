// Package app is the single Composition Root shared by cmd/etkan-api and httptest integration tests.
package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	storagenoop "github.com/etkan/server/internal/infrastructure/storage/noop"
	"github.com/etkan/server/internal/modules/academy"
	academymem "github.com/etkan/server/internal/modules/academy/adapters/memory"
	academypg "github.com/etkan/server/internal/modules/academy/adapters/postgres"
	academydomain "github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/modules/communication"
	commpg "github.com/etkan/server/internal/modules/communication/adapters/postgres"
	"github.com/etkan/server/internal/modules/curriculum"
	currpg "github.com/etkan/server/internal/modules/curriculum/adapters/postgres"
	currdomain "github.com/etkan/server/internal/modules/curriculum/domain"
	"github.com/etkan/server/internal/modules/gamification"
	gampg "github.com/etkan/server/internal/modules/gamification/adapters/postgres"
	"github.com/etkan/server/internal/modules/identity"
	identitypg "github.com/etkan/server/internal/modules/identity/adapters/postgres"
	"github.com/etkan/server/internal/modules/library"
	libpg "github.com/etkan/server/internal/modules/library/adapters/postgres"
	"github.com/etkan/server/internal/modules/teaching"
	teachingpg "github.com/etkan/server/internal/modules/teaching/adapters/postgres"
	teachingapp "github.com/etkan/server/internal/modules/teaching/app"
	"github.com/etkan/server/internal/platform/clock"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/events/internalbus"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/platform/http/middleware"
	"github.com/etkan/server/internal/platform/http/routing"
	"github.com/etkan/server/internal/platform/idgen"
	"github.com/etkan/server/internal/platform/security/jwt"
	"github.com/etkan/server/internal/platform/security/oauthstate"
	"github.com/etkan/server/internal/platform/security/password"
	"github.com/etkan/server/internal/platform/security/securetoken"
	contractbus "github.com/etkan/server/internal/shared/contracts/bus"
	contractclock "github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/meeting"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type lazyIAMReader struct {
	fn func() *academy.Module
}

func (l *lazyIAMReader) LoadUserAuth(ctx context.Context, tenantID, userID uuid.UUID) (iamreader.UserAuth, error) {
	return l.fn().IAMReader().LoadUserAuth(ctx, tenantID, userID)
}

// Options holds the minimal runtime settings needed to construct the application.
type Options struct {
	BaseDomain           string
	CookieDomain         string
	TrustedProxySecret   string
	CORSOrigins          []string
	JWTSecret            string
	OAuthCallbackBaseURL string
	OAuthStateSecret     string
	OAuthTokenEncryptKey string
	OAuthFrontendScheme  string
	ChatChannelPrefix    string
	LibraryQuotaBytes    int64
}

// ExternalPorts holds swappable infrastructure and third-party adapters.
// Production wires real Postgres, Resend/SES, S3/R2, Zoom, Google Meet, Paymob;
// Tests wire TestDB, FakeClock, EmailSpy, StorageSpy, FakeMeetingProvider.
type ExternalPorts struct {
	Logger           *slog.Logger
	DB               *database.Pool
	Redis            *redis.Client
	Clock            contractclock.Clock
	Email            email.Sender
	Storage          storage.Client
	Outbox           outbox.Store
	MeetingProviders map[meeting.Provider]meeting.MeetingProvider
}

// Application exposes the wired Gin router, EventBus, TokenManager, and Outbox dispatcher.
type Application struct {
	Router        *gin.Engine
	EventBus      contractbus.EventBus
	Outbox        outbox.Store
	Dispatcher    *outbox.Dispatcher
	Academy       *academy.Module
	Identity      *identity.Module
	Teaching      *teaching.Module
	Communication *communication.Module
	Curriculum    *curriculum.Module
	Gamification  *gamification.Module
	Library       *library.Module
	TokenManager  security.TokenManager
}

// Close releases background resources (such as Redis Pub/Sub subscriptions).
func (a *Application) Close() {
	if a.Communication != nil {
		a.Communication.Close()
	}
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
	jwtSecret := opts.JWTSecret
	if jwtSecret == "" {
		jwtSecret = "etkan-dev-only-jwt-secret-change-me"
	}

	translator, err := i18n.NewEmbeddedTranslator()
	if err != nil {
		return nil, fmt.Errorf("init translator: %w", err)
	}

	tokenMgr := jwt.NewManager(jwtSecret, 15*time.Minute, 168*time.Hour)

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
		rbacRepo    academydomain.RBACRepository
		txManager   unitofwork.TxManager
	)
	if ports.DB != nil {
		academyRepo = academypg.NewRepository(ports.DB)
		rbacRepo = academypg.NewRBACRepository(ports.DB)
		txManager = database.NewTxManager(ports.DB)
	} else {
		academyRepo = academymem.NewRepository()
		rbacRepo = academymem.NewRBACRepository()
	}

	// Build Academy module with RequireAuth + RequirePermission("roles.manage") protecting RBAC routes.
	var academyMod *academy.Module
	// We construct the service first via NewModule with lazy IAMReader closure or two-step:
	// pass a wrapper that delegates to academyMod.IAMReader().
	lazyIAM := &lazyIAMReader{fn: func() *academy.Module { return academyMod }}
	requireAuthMW := middleware.RequireAuth(tokenMgr, lazyIAM, translator, logger)
	academyMod = academy.NewModule(
		academyRepo,
		rbacRepo,
		txManager,
		outboxStore,
		clk,
		baseDomain,
		requireAuthMW,
		middleware.RequirePermission("roles.manage", translator),
	)
	if ports.DB != nil {
		academyMod.ConfigureRoster(academypg.NewRosterRepository(ports.DB), requireAuthMW)
	}
	academyMod.SetTrustedProxySecret(opts.TrustedProxySecret)

	var (
		identityMod *identity.Module
		teachingMod *teaching.Module
		commMod     *communication.Module
		currMod     *curriculum.Module
		gamMod      *gamification.Module
		libMod      *library.Module
	)
	storageClient := ports.Storage
	if storageClient == nil {
		storageClient = storagenoop.New(logger)
	}
	if ports.DB != nil {
		identityMod = identity.NewModule(
			identitypg.NewRepository(ports.DB),
			txManager,
			password.NewHasher(),
			securetoken.New(),
			tokenMgr,
			academyMod,
			clk,
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
		identityMod.SetAcademyCreator(academyMod)
		identityMod.SetCookieDomain(opts.CookieDomain)
		stateSecret := opts.OAuthStateSecret
		if stateSecret == "" {
			stateSecret = jwtSecret + ":oauth-state"
		}
		encKey := opts.OAuthTokenEncryptKey
		if encKey == "" {
			encKey = jwtSecret + ":oauth-tokens"
		}
		tokenCipher, err := oauthstate.NewCipher(encKey)
		if err != nil {
			return nil, fmt.Errorf("init oauth token cipher: %w", err)
		}
		teachingRepo := teachingpg.NewRepository(ports.DB)
		teachingMod = teaching.NewModule(
			teachingRepo,
			txManager,
			academyMod.Facade(),
			outboxStore,
			clk,
			teachingapp.MeetingDeps{
				Repo:            teachingRepo,
				Providers:       ports.MeetingProviders,
				StateCodec:      oauthstate.NewStateCodec(stateSecret),
				Cipher:          tokenCipher,
				CallbackBaseURL: opts.OAuthCallbackBaseURL,
				BaseDomain:      baseDomain,
				FrontendScheme:  opts.OAuthFrontendScheme,
			},
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
		commMod = communication.NewModule(
			commpg.NewRepository(ports.DB),
			txManager,
			academyMod.Facade(),
			identityMod.Facade(),
			lazyIAM,
			storageClient,
			ports.Redis,
			tokenMgr,
			baseDomain,
			opts.ChatChannelPrefix,
			corsOrigins,
			logger,
			clk,
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
		currMod = curriculum.NewModule(
			currpg.NewRepository(ports.DB),
			txManager,
			identityMod.Facade(),
			lazyIAM,
			currdomain.NewDefaultExtensionRegistry(),
			clk,
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
		gamMod = gamification.NewModule(
			gampg.NewRepository(ports.DB),
			txManager,
			identityMod.Facade(),
			clk,
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
		libMod = library.NewModule(
			libpg.NewRepository(ports.DB),
			txManager,
			storageClient,
			clk,
			opts.LibraryQuotaBytes,
			academyMod.SubdomainMiddleware(),
			requireAuthMW,
		)
	}

	router := routing.NewRouter(logger, idgen.NewUUIDGenerator(logger), corsOrigins, translator)
	routing.MountHealth(router, ports.DB)
	v1 := routing.APIv1(router)
	academyMod.MountRoutes(v1)
	if identityMod != nil {
		identityMod.MountRoutes(v1)
	}
	if teachingMod != nil {
		teachingMod.MountRoutes(v1)
	}
	if commMod != nil {
		commMod.MountRoutes(v1)
	}
	if currMod != nil {
		currMod.MountRoutes(v1)
	}
	if gamMod != nil {
		gamMod.MountRoutes(v1)
	}
	if libMod != nil {
		libMod.MountRoutes(v1)
	}

	return &Application{
		Router:        router,
		EventBus:      eventBus,
		Outbox:        outboxStore,
		Dispatcher:    dispatcher,
		Academy:       academyMod,
		Identity:      identityMod,
		Teaching:      teachingMod,
		Communication: commMod,
		Curriculum:    currMod,
		Gamification:  gamMod,
		Library:       libMod,
		TokenManager:  tokenMgr,
	}, nil
}
