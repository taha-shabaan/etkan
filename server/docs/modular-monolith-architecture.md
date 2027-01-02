# Etkan Modular Monolith Architecture

Etkan is a Quran learning SaaS. The backend should start as a modular monolith: one deployable Go binary, one operational database, clear module boundaries, and module contracts that make future service extraction practical.

## 1. Executive Summary

A modular monolith is the best starting point for Etkan because it keeps local development, transactions, deployments, and observability simple while enforcing the same boundaries that would exist in microservices.

Core decisions:

- Go 1.23+ with Gin, `pgxpool`, PostgreSQL, Redis, sqlc, and structured logging via `log/slog`.
- One binary in `cmd/etkan-api`, modules under `internal/modules/<module>`.
- Each module owns its domain model, application use cases, adapter implementations, migrations, sqlc queries, HTTP handlers, and public facade contracts.
- Cross-module calls go through facades, ports, or domain events. No module imports another module's repository or sqlc package.
- Every tenant-owned table carries `org_id`, and tenant context is derived from JWT plus request metadata.
- Synchronous flows use facades. Asynchronous side effects use an in-process event bus now and an outbox-backed broker later.
- Payment providers use a strategy interface so Stripe, Paymob, or future providers can be swapped without changing billing use cases.

## 2. Full Project Structure

```text
etkan/server/
  cmd/
    etkan-api/
      main.go
  internal/
    bootstrap/
      app.go
      container.go
      http.go
      shutdown.go
    shared/
      config/
        config.go
      database/
        pgx.go
        tx.go
      redis/
        redis.go
      errors/
        errors.go
        problem.go
      events/
        bus.go
        outbox.go
        types.go
      logger/
        logger.go
      middleware/
        auth.go
        tenant.go
        request_id.go
        recovery.go
        rate_limit.go
      security/
        jwt.go
        password.go
        idempotency.go
      httpx/
        response.go
        validator.go
      clock/
        clock.go
    modules/
      auth/
        domain/
        application/
        adapters/
        contracts/
        module.go
      user/
        domain/
        application/
        adapters/
        contracts/
        module.go
      organization/
        domain/
        application/
        adapters/
        contracts/
        module.go
      scheduling/
        domain/
        application/
        adapters/
        contracts/
        module.go
      payment/
        domain/
        application/
        adapters/
        contracts/
        module.go
      notification/
        domain/
        application/
        adapters/
        contracts/
        module.go
      qurancontent/
        domain/
        application/
        adapters/
        contracts/
        module.go
    platform/
      migrations/
      sqlc/
        sqlc.yaml
      jobs/
        outbox_dispatcher.go
      observability/
        metrics.go
        tracing.go
  api/
    openapi.yaml
  docker/
    Dockerfile
  docs/
    modular-monolith-architecture.md
  docker-compose.yml
  go.mod
```

Major folder purposes:

- `cmd/etkan-api`: Process entrypoint only. It parses config, builds the container, starts HTTP, and handles shutdown.
- `internal/bootstrap`: Composition root. This is where modules are wired together manually or through generated Wire code.
- `internal/shared`: Minimal shared kernel. Keep it limited to infrastructure primitives and cross-cutting contracts.
- `internal/modules`: Bounded contexts. Each module is internally clean/hexagonal and exposes only `contracts` and `module.go`.
- `internal/platform`: Runtime platform concerns such as migrations, sqlc config, background jobs, metrics, and tracing.
- `api`: OpenAPI contracts for public HTTP APIs.

## 3. Detailed Module Designs

Every module follows the same internal shape:

```text
internal/modules/<module>/
  domain/
    model.go
    errors.go
    events.go
  application/
    commands.go
    queries.go
    service.go
    ports.go
  adapters/
    http/
      handler.go
      routes.go
      dto.go
    postgres/
      queries.sql
      repository.go
    redis/
      cache.go
    external/
      client.go
  contracts/
    facade.go
    events.go
  module.go
```

### Auth

Responsibilities:

- Login, refresh token rotation, logout, password reset, JWT claims, RBAC policy checks.
- Auth owns credentials and sessions. User profile data stays in `user`.

Public contract:

```go
package contracts

import "context"

type Principal struct {
	UserID string
	OrgID  string
	Roles  []string
	Scopes []string
}

type Facade interface {
	VerifyAccessToken(ctx context.Context, rawToken string) (Principal, error)
	Can(ctx context.Context, principal Principal, permission string, resourceOrgID string) error
	IssueForUser(ctx context.Context, userID string, orgID string) (TokenPair, error)
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresInSec int64
}
```

Key files:

```go
package domain

import "time"

type Session struct {
	ID           string
	UserID       string
	OrgID        string
	RefreshHash  string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
	LastUsedAt    *time.Time
}
```

```go
package application

import "context"

type SessionRepository interface {
	Create(ctx context.Context, session domain.Session) error
	FindActiveByRefreshHash(ctx context.Context, hash string) (domain.Session, error)
	Revoke(ctx context.Context, sessionID string) error
}

type UserDirectory interface {
	FindLoginIdentity(ctx context.Context, email string) (LoginIdentity, error)
}

type Service struct {
	sessions SessionRepository
	users    UserDirectory
	tokens   TokenIssuer
}
```

### User

Responsibilities:

- User profile, teacher/student records, memberships visible to the user domain.
- Does not decide tenant lifecycle or billing plan.

Public contract:

```go
package contracts

import "context"

type Facade interface {
	GetUser(ctx context.Context, orgID string, userID string) (UserView, error)
	FindByEmail(ctx context.Context, email string) (UserView, error)
	EnsureTeacher(ctx context.Context, orgID string, userID string) error
}

type UserView struct {
	ID        string
	OrgID     string
	Email     string
	FirstName string
	LastName  string
	Status    string
}
```

### Organization

Responsibilities:

- Tenant lifecycle, org membership, roles, permissions, invitations, tenant settings.
- Authoritative source for `org_id` and RBAC membership.

Public contract:

```go
package contracts

import "context"

type Facade interface {
	GetOrg(ctx context.Context, orgID string) (OrgView, error)
	ResolveSlug(ctx context.Context, slug string) (OrgView, error)
	ListUserPermissions(ctx context.Context, orgID string, userID string) ([]string, error)
	IsActiveMember(ctx context.Context, orgID string, userID string) (bool, error)
}
```

### Scheduling

Responsibilities:

- Teacher availability, lesson bookings, recurring schedules, conflict detection, cancellation policy.
- Owns all booking invariants, especially no overlapping confirmed lessons for teacher or student.

Public contract:

```go
package contracts

import (
	"context"
	"time"
)

type Facade interface {
	CreateBooking(ctx context.Context, input CreateBookingInput) (BookingView, error)
	GetUpcomingForStudent(ctx context.Context, orgID string, studentID string, limit int32) ([]BookingView, error)
	CancelBooking(ctx context.Context, orgID string, bookingID string, actorID string) error
}

type CreateBookingInput struct {
	OrgID     string
	TeacherID string
	StudentID string
	StartsAt  time.Time
	EndsAt    time.Time
	IdemKey   string
}
```

Key domain invariant:

```go
package domain

import (
	"errors"
	"time"
)

var ErrInvalidLessonWindow = errors.New("invalid lesson window")

type Booking struct {
	ID        string
	OrgID     string
	TeacherID string
	StudentID string
	StartsAt  time.Time
	EndsAt    time.Time
	Status    BookingStatus
}

func NewBooking(id, orgID, teacherID, studentID string, startsAt, endsAt time.Time) (Booking, error) {
	if !endsAt.After(startsAt) {
		return Booking{}, ErrInvalidLessonWindow
	}
	return Booking{ID: id, OrgID: orgID, TeacherID: teacherID, StudentID: studentID, StartsAt: startsAt, EndsAt: endsAt, Status: BookingConfirmed}, nil
}
```

### Payment

Responsibilities:

- Plans, subscriptions, invoices, provider checkout, provider webhooks, idempotent payment state transitions.
- Provider-specific code stays in `adapters/external/<provider>`.

Public contract:

```go
package contracts

import "context"

type Facade interface {
	StartCheckout(ctx context.Context, input CheckoutInput) (CheckoutSession, error)
	GetSubscriptionStatus(ctx context.Context, orgID string) (SubscriptionView, error)
}

type CheckoutInput struct {
	OrgID      string
	PlanID     string
	Provider   string
	SuccessURL string
	CancelURL  string
	IdemKey    string
}
```

Payment strategy:

```go
package application

import "context"

type Provider interface {
	Name() string
	CreateCheckout(ctx context.Context, input ProviderCheckoutInput) (ProviderCheckoutSession, error)
	HandleWebhook(ctx context.Context, headers map[string]string, body []byte) (ProviderEvent, error)
}

type ProviderRegistry struct {
	providers map[string]Provider
}

func (r ProviderRegistry) Get(name string) (Provider, bool) {
	p, ok := r.providers[name]
	return p, ok
}
```

### Notification

Responsibilities:

- Email, SMS, WhatsApp, in-app notifications, notification templates, delivery attempts.
- Consumes events from other modules. Other modules should not call provider clients directly.

Public contract:

```go
package contracts

import "context"

type Facade interface {
	Send(ctx context.Context, input SendInput) error
}

type SendInput struct {
	OrgID      string
	UserID     string
	Channel    string
	Template   string
	Locale     string
	Parameters map[string]string
}
```

### Quran Content

Responsibilities:

- Surahs, ayahs, memorization assignments, recitation checkpoints, lesson material.
- Content can be global, while assignments and progress are tenant-owned.

Public contract:

```go
package contracts

import "context"

type Facade interface {
	GetAssignment(ctx context.Context, orgID string, assignmentID string) (AssignmentView, error)
	CreateMemorizationAssignment(ctx context.Context, input AssignmentInput) (AssignmentView, error)
	RecordProgress(ctx context.Context, input ProgressInput) error
}
```

## 4. Database Design

Use module-owned migrations with clear table prefixes. Use sqlc per module to prevent accidental cross-module query reuse.

Suggested schemas:

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE organizations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL,
  slug citext NOT NULL UNIQUE,
  status text NOT NULL CHECK (status IN ('active','suspended','deleted')),
  plan text NOT NULL DEFAULT 'free',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email citext NOT NULL UNIQUE,
  password_hash text NOT NULL,
  first_name text NOT NULL,
  last_name text NOT NULL,
  status text NOT NULL CHECK (status IN ('active','invited','disabled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE organization_memberships (
  org_id uuid NOT NULL REFERENCES organizations(id),
  user_id uuid NOT NULL REFERENCES users(id),
  role text NOT NULL,
  status text NOT NULL CHECK (status IN ('active','invited','disabled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, user_id)
);

CREATE TABLE auth_sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  user_id uuid NOT NULL REFERENCES users(id),
  refresh_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz
);

CREATE TABLE scheduling_bookings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  teacher_id uuid NOT NULL REFERENCES users(id),
  student_id uuid NOT NULL REFERENCES users(id),
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  status text NOT NULL CHECK (status IN ('confirmed','cancelled','completed','no_show')),
  idempotency_key text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at)
);

ALTER TABLE scheduling_bookings
  ADD COLUMN slot tstzrange GENERATED ALWAYS AS (tstzrange(starts_at, ends_at, '[)')) STORED;

ALTER TABLE scheduling_bookings
  ADD CONSTRAINT no_teacher_overlap
  EXCLUDE USING gist (org_id WITH =, teacher_id WITH =, slot WITH &&)
  WHERE (status = 'confirmed');

ALTER TABLE scheduling_bookings
  ADD CONSTRAINT no_student_overlap
  EXCLUDE USING gist (org_id WITH =, student_id WITH =, slot WITH &&)
  WHERE (status = 'confirmed');

CREATE UNIQUE INDEX scheduling_bookings_idem_idx
  ON scheduling_bookings(org_id, idempotency_key)
  WHERE idempotency_key IS NOT NULL;

CREATE INDEX scheduling_bookings_teacher_time_idx
  ON scheduling_bookings(org_id, teacher_id, starts_at);

CREATE INDEX scheduling_bookings_student_time_idx
  ON scheduling_bookings(org_id, student_id, starts_at);

CREATE TABLE payment_subscriptions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  provider text NOT NULL,
  provider_customer_id text,
  provider_subscription_id text,
  plan_id text NOT NULL,
  status text NOT NULL,
  current_period_end timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, provider_subscription_id)
);

CREATE TABLE notification_deliveries (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  user_id uuid REFERENCES users(id),
  channel text NOT NULL,
  template text NOT NULL,
  status text NOT NULL,
  attempts int NOT NULL DEFAULT 0,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE quran_assignments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  student_id uuid NOT NULL REFERENCES users(id),
  teacher_id uuid NOT NULL REFERENCES users(id),
  from_surah int NOT NULL,
  from_ayah int NOT NULL,
  to_surah int NOT NULL,
  to_ayah int NOT NULL,
  due_at timestamptz,
  status text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE outbox_events (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid,
  aggregate_type text NOT NULL,
  aggregate_id text NOT NULL,
  event_type text NOT NULL,
  payload jsonb NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  attempts int NOT NULL DEFAULT 0
);
```

Tenant rules:

- Every tenant-owned table has `org_id NOT NULL`.
- All repository methods accept `orgID` or read it from explicit command input.
- JWT contains `sub`, `org_id`, `roles`, `scopes`, `jti`, `exp`, `iat`.
- Tenant middleware validates that route org parameters match authenticated `org_id`, except for explicit super-admin routes.
- Optional hardening: enable PostgreSQL RLS later using `SET LOCAL app.org_id = '<uuid>'` inside transactions.

## 5. Cross-Cutting Concerns

Shared kernel should stay small:

- `shared/config`: Environment parsing and validation.
- `shared/database`: pgx pool creation, transaction manager, health checks.
- `shared/events`: In-process bus plus outbox abstraction.
- `shared/errors`: Typed application errors and RFC 7807 HTTP mapping.
- `shared/middleware`: Request ID, auth, tenant, recovery, rate limit.
- `shared/security`: JWT, password hashing, token hashing, idempotency helpers.
- `shared/logger`: `slog` setup.
- `shared/httpx`: Request binding, validation, response envelopes.

Best practices:

- Accept `context.Context` as the first parameter in every use case, repository, provider, and facade method.
- Use `pgxpool.Pool` at the edge and `pgx.Tx` through a transaction interface inside application services.
- Do not store raw refresh tokens. Store a SHA-256 or HMAC hash.
- Use Redis for rate limits, session deny lists, hot read models, and short-lived idempotency locks.
- Use database constraints as the final guard for concurrency conflicts.
- Keep migrations append-only and module-prefixed.
- Emit events after domain state changes and persist them in the same transaction using the outbox.

## 6. Example Code

Auth and tenant middleware:

```go
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authcontracts "github.com/etkan/server/internal/modules/auth/contracts"
)

const PrincipalKey = "principal"

func Auth(auth authcontracts.Facade) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || raw == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		principal, err := auth.VerifyAccessToken(c.Request.Context(), raw)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		c.Set(PrincipalKey, principal)
		c.Next()
	}
}

func RequireTenant() gin.HandlerFunc {
	return func(c *gin.Context) {
		value, exists := c.Get(PrincipalKey)
		if !exists {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		principal := value.(authcontracts.Principal)

		if orgID := c.Param("org_id"); orgID != "" && orgID != principal.OrgID {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "tenant mismatch"})
			return
		}

		c.Request = c.Request.WithContext(WithTenant(c.Request.Context(), principal.OrgID))
		c.Next()
	}
}
```

Transaction manager:

```go
package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TxManager struct {
	pool *pgxpool.Pool
}

func (m TxManager) WithinTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err = fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

Scheduling use case with idempotency and constraints:

```go
package application

import "context"

type CreateBookingHandler struct {
	tx       TxRunner
	bookings BookingRepository
	outbox   Outbox
	ids      IDGenerator
}

func (h CreateBookingHandler) Handle(ctx context.Context, cmd CreateBookingCommand) (BookingView, error) {
	var view BookingView
	err := h.tx.WithinTx(ctx, func(ctx context.Context) error {
		existing, found, err := h.bookings.FindByIdempotencyKey(ctx, cmd.OrgID, cmd.IdempotencyKey)
		if err != nil {
			return err
		}
		if found {
			view = toView(existing)
			return nil
		}

		booking, err := domain.NewBooking(h.ids.New(), cmd.OrgID, cmd.TeacherID, cmd.StudentID, cmd.StartsAt, cmd.EndsAt)
		if err != nil {
			return err
		}
		if err := h.bookings.Insert(ctx, booking, cmd.IdempotencyKey); err != nil {
			return mapBookingConstraint(err)
		}
		if err := h.outbox.Append(ctx, domain.BookingCreated{OrgID: cmd.OrgID, BookingID: booking.ID}); err != nil {
			return err
		}
		view = toView(booking)
		return nil
	})
	return view, err
}
```

Payment strategy:

```go
package application

import (
	"context"
	"fmt"
)

type CheckoutService struct {
	providers ProviderRegistry
	repo      SubscriptionRepository
}

func (s CheckoutService) Start(ctx context.Context, input CheckoutInput) (CheckoutSession, error) {
	provider, ok := s.providers.Get(input.Provider)
	if !ok {
		return CheckoutSession{}, fmt.Errorf("unsupported payment provider: %s", input.Provider)
	}

	session, err := provider.CreateCheckout(ctx, ProviderCheckoutInput{
		OrgID:      input.OrgID,
		PlanID:     input.PlanID,
		SuccessURL: input.SuccessURL,
		CancelURL:  input.CancelURL,
		IdemKey:    input.IdemKey,
	})
	if err != nil {
		return CheckoutSession{}, err
	}

	return CheckoutSession{URL: session.URL, ProviderRef: session.ProviderRef}, nil
}
```

Manual dependency injection:

```go
package bootstrap

type Container struct {
	Auth         authcontracts.Facade
	Users        usercontracts.Facade
	Organization organizationcontracts.Facade
	Scheduling   schedulingcontracts.Facade
	Payment      paymentcontracts.Facade
	Notification notificationcontracts.Facade
	QuranContent qurancontracts.Facade
}

func BuildContainer(cfg config.Config, db *pgxpool.Pool, redis *redis.Client, log *slog.Logger) (*Container, error) {
	eventBus := events.NewInMemoryBus(log)
	orgModule := organization.NewModule(db, redis, eventBus, log)
	userModule := user.NewModule(db, redis, eventBus, log, orgModule.Facade())
	authModule := auth.NewModule(db, redis, eventBus, log, userModule.Facade(), orgModule.Facade())
	notificationModule := notification.NewModule(db, redis, eventBus, log)
	paymentModule := payment.NewModule(db, redis, eventBus, log, orgModule.Facade())
	schedulingModule := scheduling.NewModule(db, redis, eventBus, log, userModule.Facade())
	quranModule := qurancontent.NewModule(db, redis, eventBus, log, schedulingModule.Facade())

	return &Container{
		Auth: authModule.Facade(), Users: userModule.Facade(), Organization: orgModule.Facade(),
		Scheduling: schedulingModule.Facade(), Payment: paymentModule.Facade(),
		Notification: notificationModule.Facade(), QuranContent: quranModule.Facade(),
	}, nil
}
```

Graceful shutdown:

```go
package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func Run(ctx context.Context, server *http.Server) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
```

Production Dockerfile:

```dockerfile
FROM golang:1.23-alpine AS builder
WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/etkan-api ./cmd/etkan-api

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/etkan-api /app/etkan-api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/etkan-api"]
```

## 7. Roadmap for Microservice Extraction

Phase 1: Strong modular monolith.

- Move existing shared `internal/domain` types into module-owned domains.
- Add `contracts` packages and make cross-module calls facade-only.
- Add module-owned migrations and sqlc query packages.
- Add outbox events for booking, payment, organization, and notification workflows.

Phase 2: Operational maturity.

- Add OpenTelemetry tracing, Prometheus metrics, structured audit logs, and module-level health checks.
- Add Redis-backed rate limiting and idempotency protection.
- Add background outbox dispatcher with retry and dead-letter handling.

Phase 3: Extract first service.

- Pick the module with the highest independent scaling or compliance pressure, likely `notification` or `payment`.
- Freeze its facade as a gRPC/protobuf contract.
- Replace in-process facade implementation with a gRPC client.
- Keep events backward compatible and move module tables behind the new service.

Phase 4: Gradual decomposition.

- Extract `quran-content` if content workloads become read-heavy.
- Extract `scheduling` if lesson booking concurrency becomes independently demanding.
- Keep `organization` and `auth` central until tenant identity and access patterns are stable.

## Scaling Notes

- Scale the monolith horizontally behind a load balancer. Keep instances stateless.
- Use PostgreSQL connection pooling with sane `MaxConns`; add PgBouncer if needed.
- Partition very large tenant-owned tables by time or `org_id` only after query patterns justify it.
- Use read replicas for analytics and read-heavy content paths.
- Keep booking conflict prevention in PostgreSQL exclusion constraints, not only application locks.
- Use Redis for short-lived cache and locks; never as the source of record for payments or bookings.
- Prefer async events for notification and billing side effects so user-facing requests stay fast.

