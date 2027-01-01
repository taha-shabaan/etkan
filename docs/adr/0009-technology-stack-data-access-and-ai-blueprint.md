---
status: accepted
---

# Master Technology Stack, Hybrid sqlc/Squirrel Data Access, and Phase 2 LangChain/LangGraph Blueprint

Etkan locks in a cohesive, low-cost, Arabic-first technology stack across Frontend, Backend, Database/Infra, and the Phase 2 AI Agent microservice so every vertical-slice ticket builds on uniform conventions.

## Frontend (`client/`)

- **Next.js 16 (App Router) + React 19 + TypeScript + Tailwind CSS v4** in the validated calm Linear-style Arabic RTL (`IBM Plex Sans Arabic`) / English LTR layout.
- **`shadcn/ui`** (RTL logical properties `ms-/me-/ps-/pe-`), **Lucide icons**, **React Hook Form + Zod**, **TanStack Query**, **`next-intl`**, and **OpenAPI 3.1 generated TypeScript clients** (`openapi-typescript` / `openapi-fetch`).
- **Playwright E2E** (AR RTL + EN LTR) as the primary UI seam.

## Backend (`server/`) & Hybrid Data Access

- **Go 1.25 DDD Modular Monolith** (`Gin`, `pgx/v5`, `goose`, `go-redis/v9`) with **`github.com/coder/websocket`** + Redis Pub/Sub for real-time chat and **`River`** (`pgx/v5` transactional Postgres jobs) + `outbox_events` in the same binary.
- **Hybrid `sqlc` + `Squirrel`:**
  - **`sqlc`** handles ~90% of queries (writes, lookups, RBAC, GiST-guarded bookings) via one root `server/sqlc.yaml` emitting **per-module private `internal/modules/<ctx>/adapters/postgres/sqlcgen/`** packages with Go stdlib/UUID overrides (`uuid.UUID`, `time.Time`, `emit_pointers_for_null_types: true`, `json.RawMessage`, `emit_empty_slices: true`, `emit_interface: false`, `omit_unused_structs: true`).
  - **`Masterminds/squirrel` + `pgx.CollectRows(..., pgx.RowToStructByName)`** handles genuinely dynamic multi-facet search/filter lists inside `adapters/postgres/`.
  - DB row structs never escape `adapters/postgres/`; repositories map cleanly to pure `domain/` Aggregates.
- **Zero-Boilerplate Transactions + RLS:** `*database.Pool` implements `DBTX` and reads `TxFromContext(ctx)`. `TxManager.WithinTx(ctx, fn)` starts a `pgx.Tx`, executes `SET LOCAL app.current_org_id` when a tenant is present in context (defense-in-depth PostgreSQL RLS), and runs `sqlc`, `Squirrel`, and `outbox.PostgresStore` atomically on the same transaction.
- **Cross-Subdomain Auth:** `HttpOnly`, `Secure`, `SameSite=Lax` Refresh Cookie (`Domain=.etkan.com`) + 15-minute Access JWT + Next.js Middleware subdomain resolution.

## Database, Storage, Hosting & CI

- **PostgreSQL 16 (`pgvector/pgvector:pg16`)** (with `pg_trgm` diacritic-normalized Arabic search and `pgvector` ready from day one), **Redis 7**, **Cloudflare R2** (zero-egress PDFs & voice notes; MinIO locally), **Resend** email.
- **Hosting:** **Vercel** for Next.js (`*.etkan.com` wildcards + global edge) + single **Hetzner/VPS** (Go + Postgres + Redis + Caddy auto-TLS).
- **DevEx & CI:** GitHub Actions (`go test -race ./...` including `arch_test.go`, `golangci-lint`, `go build`; Next.js `tsc`, `eslint`, `next build`), `log/slog` JSON logs with `request_id`/`org_id`, Sentry, and local `docker-compose.yml` mapped to Postgres `5436:5432` and Redis `6380:6379` (avoiding host port conflicts).

## Phase 2 AI Agent Microservice (Deferred per ADR-0007)

- **Python FastAPI + LangChain** (`langchain-google-genai` → **Gemini 2.5 Flash**, swappable via `BaseChatModel`, loaders, Arabic PDF splitters, embeddings) + **LangGraph** (stateful multi-step agents, human-in-the-loop, guardrails) + **`pgvector`** (shared Postgres) + **LangSmith** tracing.
- **Safety Invariants:** Every `pgvector` chunk stores `org_id` (or `platform`) and `audience` (`all_members` / `teachers_only`) enforced at query time; LangGraph citation guardrails require grounded Book+Page or Surah+Ayah sources and refuse ungrounded religious claims. Triggered asynchronously from Go Outbox events (`library.document.uploaded`, `curriculum.recitation.logged`).
