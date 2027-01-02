# Testing & TDD Rules (Etkan)

How every agent and engineer writes tests in Etkan. Follows vertical-slice TDD (**Red → Green**) at pre-agreed public seams using `GLOSSARY.md` vocabulary.

## 1. Pre-Agreed Testing Seams

Tests live **only at public seams** — never against private functions, internal collaborators, or raw SQL internals. Confirm the target seam(s) before writing tests for a new feature:

| Seam | Location | Catches | Misses |
|---|---|---|---|
| **Domain Aggregate Seam** | `server/internal/modules/<ctx>/domain/*_test.go` (`package domain_test`) | Pure business invariants, value-object boundaries, illegal state-machine transitions, idempotency (`< 1ms`, zero DB/HTTP) | SQL, Postgres constraints/RLS, HTTP status codes, middleware |
| **HTTP + App + Real Postgres/RLS Seam** | `server/internal/app/*_integration_test.go` (`httptest.Server` + `testkit.OpenTestDB` + `testkit.OpenTestRedis`) | End-to-end wiring (Gin middleware → Handler → App Service → `WithinTx`/RLS → `sqlcgen` → Postgres + `outbox_events`), status codes (`201/400/403/404/409`), rollback atomicity | Browser DOM & RTL/LTR layout |
| **Browser E2E Seam** | `client/e2e/*.spec.ts` (`Playwright`) | Real user journeys, Arabic RTL (`dir="rtl"`) ↔ English LTR (`dir="ltr"`), subdomain workspace UI | Fast combinatorial edge-case matrices |

## 2. Rules of the Red → Green Loop

- **Red before green:** Write one failing test first, run it, and observe it fail for the expected reason before writing production code.
- **Vertical slices (tracer bullets), never horizontal slicing:** One seam → one test → minimal production code to pass → repeat. Never write 20 speculative tests up front.
- **No refactoring mid-loop:** Structural cleanup happens during `/code-review`, not while cycling Red → Green.
- **Glossary vocabulary:** Use `GLOSSARY.md` terms (`Academy`, `Academy Owner`, `Role`, `ClassGroup`, `Session`, `Recitation Log`, `Grace Period`, `Tuition Ledger`, `Session Pack`) in test names and assertions.

## 3. Forbidden Anti-Patterns

- **Implementation-coupled tests:** Never mock our own repositories, services, or domain objects; never assert internal call counts; never bypass public interfaces with raw `SELECT` checks when a public endpoint/Facade exists.
- **Tautological tests:** Never compute expected values using the same formula or constant under test (e.g., `t0.Add(domain.GracePeriodDuration)`). Use independent spec literals (`2027-01-07T12:00:00Z` for 7 days after `2026-12-31T12:00:00Z`).
- **Mocking internals:** Fake **only** external system boundaries via `app.ExternalPorts`:
  - `testkit.FakeClock` (time)
  - `testkit.EmailSpy` (Resend / SES)
  - `testkit.StorageSpy` (Cloudflare R2 / S3)
  - Fake `MeetingProvider` / `PaymentProvider` (Zoom, Google Meet, Paymob, Stripe)
  - Real `testkit.OpenTestDB` (isolated schema + `search_path=<schema>,public`) and `testkit.OpenTestRedis` (isolated key prefix) for persistence & RLS.

## 4. Edge-Case Checklist (Cover Systematically per Slice)

1. **Boundaries & Normalization:** Min/max lengths (e.g., slug 2 vs 3 vs 48 vs 49 chars), leading/trailing hyphens, whitespace-only strings, uppercase normalization, Unicode/Arabic characters in ASCII fields, reserved identifiers.
2. **State Machine & Idempotency:** Illegal transitions (e.g., `EnforceSoftLock` while `active` or 1ns before grace ends), exact boundary (`now == graceEndsAt`), idempotent repeat calls (must not extend deadlines or emit duplicate events), suspended/locked write guards (`EnsureWritable`).
3. **Tenancy, Security & Atomicity:** Host spoofing (`a.b.etkan.com`, bare domain, trailing dot, port stripping), `X-Academy-Slug` mismatch (`403`), PostgreSQL RLS isolation under `SET LOCAL ROLE etkan_app`, and transaction rollback when `outbox.Writer` fails (no orphan DB rows).
4. **Locale & HTTP Contracts:** Default `ar`/`rtl`, Academy `default_locale: "en"` honored when no explicit header is sent, explicit `X-Locale` & weighted `Accept-Language` (`q=...`) overrides, malformed JSON (`400`), duplicate keys (`409`), CORS preflight & disallowed origins.

## 5. Verification Commands

> **Fast inner loop:** During Red → Green cycles, run `make test-domain` (`<10ms`) or `go test -count=1 -v ./internal/app -run <TestName>` first, then run the full `make test` suite once at the end.

```bash
# Backend: full suite with race detector, real Postgres (pgvector + RLS) & Redis (0 skips)
cd server
TEST_DATABASE_URL="postgres://etkan:etkan@localhost:5436/etkan?sslmode=disable" \
TEST_REDIS_URL="redis://localhost:6380/0" \
go test -count=1 -race -v ./...

# Frontend: TypeScript + Playwright E2E
cd client
npx tsc --noEmit
npx playwright test
```
