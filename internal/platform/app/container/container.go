package container

import (
	"log/slog"

	"github.com/redis/go-redis/v9"

	"github.com/etkan/server/internal/platform/app/config"
	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/platform/security/ratelimit"
	"github.com/etkan/server/internal/shared/contracts/bus"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/email"
	"github.com/etkan/server/internal/shared/contracts/idgen"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/contracts/sequences"
	contractsstorage "github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/taxreader"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/etkan/server/internal/shared/i18n"
)

// Container holds infrastructure dependencies injected into modules.
// Manual constructor injection -- no DI framework.
type Container struct {
	cfg              *config.Config
	db               *database.Pool
	txManager        unitofwork.TxManager
	redis            *redis.Client
	logger           *slog.Logger
	idGen            idgen.Generator
	clock            clock.Clock
	tokenManager     security.TokenManager
	passwordHasher   security.PasswordHasher
	rateLimiter      *ratelimit.Limiter
	// tenancyReader    tenancyreader.Reader
	// tenancyWriter    tenancywriter.Writer
	// iamReader        iamreader.Reader
	// accountingReader accountingreader.Reader
	// accountingWriter accountingwriter.Writer
	sequenceAlloc    sequences.Allocator
	// catalogReader    catalogreader.Reader
	// crmReader        crmreader.Reader
	taxReader        taxreader.Reader
	// inventoryReader  inventoryreader.Reader
	// inventoryWriter  inventorywriter.Writer
	// salesReader      salesreader.Reader
	// salesWriter      saleswriter.Writer
	// purchasingReader purchasingreader.Reader
	// purchasingWriter purchasingwriter.Writer
	eventBus         bus.EventBus
	secureTokens     security.SecureTokenHasher
	emailSender      email.Sender
	storageClient    contractsstorage.Client
	translator       i18n.Translator
}

// New creates a new Container with the provided dependencies.
func New(
	cfg *config.Config,
	db *database.Pool,
	txMgr unitofwork.TxManager,
	redisClient *redis.Client,
	logger *slog.Logger,
	idGen idgen.Generator,
	clk clock.Clock,
	tokenMgr security.TokenManager,
	pwHasher security.PasswordHasher,
	rl *ratelimit.Limiter,
	eventBus bus.EventBus,
	secureTokens security.SecureTokenHasher,
	emailSender email.Sender,
	storageClient contractsstorage.Client,
	translator i18n.Translator,
) *Container {
	return &Container{
		cfg:            cfg,
		db:             db,
		txManager:      txMgr,
		redis:          redisClient,
		logger:         logger,
		idGen:          idGen,
		clock:          clk,
		tokenManager:   tokenMgr,
		passwordHasher: pwHasher,
		rateLimiter:    rl,
		eventBus:       eventBus,
		secureTokens:   secureTokens,
		emailSender:    emailSender,
		storageClient:  storageClient,
		translator:     translator,
	}
}

func (c *Container) Config() *config.Config                    { return c.cfg }
func (c *Container) DB() *database.Pool                        { return c.db }
func (c *Container) TxManager() unitofwork.TxManager           { return c.txManager }
func (c *Container) Redis() *redis.Client                      { return c.redis }
func (c *Container) Logger() *slog.Logger                      { return c.logger }
func (c *Container) IDGenerator() idgen.Generator              { return c.idGen }
func (c *Container) Clock() clock.Clock                        { return c.clock }
func (c *Container) TokenManager() security.TokenManager       { return c.tokenManager }
func (c *Container) PasswordHasher() security.PasswordHasher   { return c.passwordHasher }
func (c *Container) RateLimiter() *ratelimit.Limiter           { return c.rateLimiter }
// func (c *Container) TenancyReader() tenancyreader.Reader       { return c.tenancyReader }
// func (c *Container) TenancyWriter() tenancywriter.Writer       { return c.tenancyWriter }
// func (c *Container) IAMReader() iamreader.Reader               { return c.iamReader }
// func (c *Container) AccountingReader() accountingreader.Reader { return c.accountingReader }

// AccountingWriter returns the cross-module accounting writer (posting in shared tx).
// func (c *Container) AccountingWriter() accountingwriter.Writer { return c.accountingWriter }

// SequenceAllocator returns tenant document number allocation.
func (c *Container) SequenceAllocator() sequences.Allocator { return c.sequenceAlloc }
func (c *Container) EventBus() bus.EventBus                 { return c.eventBus }
func (c *Container) SecureTokenHasher() security.SecureTokenHasher {
	return c.secureTokens
}

// EmailSender returns the configured outbound email sender.
func (c *Container) EmailSender() email.Sender { return c.emailSender }

// StorageClient returns the configured object storage client.
func (c *Container) StorageClient() contractsstorage.Client { return c.storageClient }

// Translator returns the API message translator.
func (c *Container) Translator() i18n.Translator { return c.translator }

// SetTenancyReader registers the tenancy reader contract implementation.
// // Called during module init after the tenancy module builds its reader.
// func (c *Container) SetTenancyReader(r tenancyreader.Reader) { c.tenancyReader = r }

// // SetTenancyWriter registers the tenancy writer contract implementation.
// // Called during module init after the tenancy module builds its writer.
// func (c *Container) SetTenancyWriter(w tenancywriter.Writer) { c.tenancyWriter = w }

// // SetIAMReader registers the IAM reader contract implementation.
// // Called during module init after the IAM module builds its reader.
// func (c *Container) SetIAMReader(r iamreader.Reader) { c.iamReader = r }

// // SetAccountingReader registers the accounting reader contract implementation.
// func (c *Container) SetAccountingReader(r accountingreader.Reader) { c.accountingReader = r }

// // SetAccountingWriter registers implementations used by purchasing and other modules.
// func (c *Container) SetAccountingWriter(w accountingwriter.Writer) { c.accountingWriter = w }

// SetSequenceAllocator registers the tenant sequence allocator.
func (c *Container) SetSequenceAllocator(a sequences.Allocator) { c.sequenceAlloc = a }

// CatalogReader returns the catalog reader contract implementation.

// InventoryWriter returns the inventory writer contract implementation.
