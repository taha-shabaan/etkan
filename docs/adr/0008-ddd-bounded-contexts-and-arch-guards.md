---
status: accepted
---

# Differentiated DDD Bounded Contexts, Strict Logical Isolation, and Automated Architecture Guards

Etkan's Go Modular Monolith (`server/internal`) is organized into 10 Bounded Contexts partitioned by strategic DDD importance, with tactical DDD depth applied selectively where domain invariants justify it, strict logical isolation inside a single PostgreSQL database, and compile-time/test-time boundary enforcement via `internal/arch_test.go`.

## Strategic Context Map

- **Core Domain (Rich Tactical DDD — Aggregate Roots, Value Objects, Domain Events):**
  - `teaching`: `ClassGroup` and `Session` (separate Aggregates linked by `ClassGroupID`), attendance, Zoom/Google Meet adapters.
  - `curriculum`: Subject-agnostic Core LMS + pluggable `Quran` (`Recitation Log`) and `Arabic` (4-skill & decks) extensions.
  - `gamification`: `LearnerProfile` Aggregate (XP, Streaks, Levels, Badges, opt-in Leaderboard) + 3 reusable `Mini-Game Templates`.
- **Supporting Subdomains (Rich where invariant-heavy, Lean where CRUD):**
  - `academy` *(replaces `organization`)*: Rich `Academy` Aggregate (`active → grace_period → read_only_lock`), `Role` / Custom Roles RBAC, memberships, invitations.
  - `tuition`: Rich `TuitionAccount` Aggregate (Monthly plans + idempotent prepaid `Session Pack` credits).
  - `library`: Lean deep module (`Platform Library` + `Academy Library`, audience gating).
  - `communication`: WebSocket + Redis Pub/Sub real-time chat, voice notes, Guardian auto-visibility, `Announcements`.
- **Generic Subdomains (Lean Deep Modules — avoid Aggregate ceremony):**
  - `identity` *(replaces `auth` + `user`)*: Credentials, JWT/refresh sessions, email-less `Child Profile` PIN login, `Guardian` links.
  - `billing` *(replaces `payment`)*: `SaaS Plan` quotas, swappable Paymob/Stripe adapters, idempotent webhooks.
  - `notification`: In-App, Email, and `wa.me` quick-share formatting.

## Considered Options

- **Differentiated Tactical DDD + 4-package Go layout (`domain/`, `app/`, `adapters/`, `contracts/` + `module.go`) + single DB logical isolation (chosen):** Gives compiler-enforced dependency direction and clean seams where complexity lives without padding simple CRUD modules.
- **Uniform heavy Tactical DDD across every module:** Adds boilerplate to `library`, `notification`, and `billing` without improving safety.
- **Separate PostgreSQL schemas per context:** Stronger physical wall, but complicates `goose` migrations, local testing, and transactional outbox queries in v1.

## Consequences

- Every Bounded Context owns its module-prefixed tables and its own `sqlc` package; cross-context references store IDs only (no cross-context SQL joins or foreign keys outside `academy_id`/`user_id`).
- Cross-context reads go through narrow synchronous `contracts/` Facades; cross-context writes propagate asynchronously via atomic PostgreSQL transactions into `outbox_events` dispatched in-process.
- `internal/arch_test.go` enforces via `go/parser` in `go test ./...` that: (1) `domain/` never imports infrastructure (`gin`, `pgx`, `redis`, `net/http`) or other modules, (2) no module imports another module outside `contracts/`, and (3) `shared/` never imports `modules/`.
- The inherited `namy/store` ERP code in `shared/` and duplicate `platform/` vs `shared/` wrappers are purged before Ticket #3 while keeping `migrations/001` and `002` intact.
