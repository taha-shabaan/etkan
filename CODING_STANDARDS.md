# Etkan Coding Standards

Judgement-call standards enforced during `/code-review`. Mechanical import/type/formatting rules belong to `server/internal/arch_test.go`, `.golangci.yml`, `tsc`, and `pre-commit` hooks — not here.

## Backend (`server/`, Go 1.25 DDD Modular Monolith)

- **Read-only cross-context Facades:** `internal/modules/<ctx>/contracts/` exposes narrow read-only query Facades and event constants. Cross-context writes flow asynchronously through `outbox_events` (`ADR-0008`).
- **Tenant transactions & RLS:** Every tenant-scoped write and multi-statement read runs inside `TxManager.WithinTx(ctx, fn)` (`SET LOCAL ROLE etkan_app` + `app.current_org_id`). Lock the parent row (`SELECT ... FOR UPDATE`) before any check-then-insert capacity guard, and keep ownership checks + reads inside one `WithinTx`. Never bypass `WithinTx` with ad-hoc `pool.Begin`.
- **SQL & `sqlc` ownership:** Queries live in each module's own `adapters/postgres/queries.sql` (or `Masterminds/squirrel` for dynamic filters). Generated `sqlcgen/` structs never escape `adapters/postgres/`; repositories map cleanly to `domain/` Aggregates.
- **Append-only migrations:** Never edit already-committed `server/migrations/*.sql` files; append a new migration via `make migrate-create NAME=...`.
- **Single config & composition root:** Read environment variables only via `config.Load()` and wire runtime/test dependencies through `app.New(opts, ports)`.

## Security & Tenancy Invariants

- **Strict tenant binding:** `RequireAuth` must reject JWTs whose `TenantID` disagrees with the resolved subdomain and abort (`403`) when `len(Roles) == 0` (disabled/revoked memberships).
- **Composite tenant FKs:** Any junction table referencing an Academy-scoped entity must enforce `(org_id, <entity_id>)` foreign keys so foreign-Academy IDs fail at PostgreSQL level.
- **No credential/PIN oracles & no owner lockout:** Check `IsActive()` *before* comparing password/PIN hashes, and protect the last active `Academy Owner` from role stripping or non-Owner self-escalation.

## Frontend (`client/`, Next.js 16 + React 19 + Tailwind v4)

- **RTL-first logical CSS:** Use logical properties (`ms-*`, `me-*`, `ps-*`, `pe-*`, `start-*`, `end-*`, `text-start`, `text-end`) so Arabic RTL (`dir="rtl"`) and English LTR (`dir="ltr"`) mirror cleanly without directional hacks.
- **Calm Linear aesthetic:** Preserve `#FAFAFA`/`#FFFFFF` surfaces, `IBM Plex Sans Arabic`, restrained emerald accents, and clean hierarchy.

## Domain Vocabulary

- Match `GLOSSARY.md` terms in types, endpoints, errors, and tests (`Academy`, `Academy Owner`, `Role`, `ClassGroup`, `Session`, `Recitation Log`, `Grace Period`, `Tuition Ledger`, `Session Pack`).
