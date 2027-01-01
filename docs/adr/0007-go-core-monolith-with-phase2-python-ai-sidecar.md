---
status: accepted
---

# Go Modular Monolith for Core SaaS with Optional Python AI Sidecar in Phase 2

We evaluated Go versus Python for Etkan's backend (`etkan/server`). We keep **Go (Modular Monolith)** with `sqlc` + `pgx/v5` + `goose` and in-process Postgres-backed jobs for the entire v1 core SaaS, and defer any **Python (FastAPI)** service to a narrow, isolated AI sidecar in Phase 2 if heavy local ML, Arabic OCR, or RAG pipelines become necessary.

## Considered Options

- **Go Modular Monolith + Phase 2 Python AI sidecar (chosen):** Preserves ~6,941 lines of production Go infrastructure already in `etkan/server` (JWT, tenant middleware, `pgxpool` transactions, S3/R2, Resend/SES, migrations); handles self-hosted WebSockets + Redis Pub/Sub and background jobs in one low-RAM binary (protecting Free Solo tier margins on inexpensive VPS hosting); gives compile-time SQL safety via `sqlc` for tenant scoping and PostgreSQL GiST exclusion constraints.
- **Full Python (FastAPI / Django) rewrite:** Faster early ORM/admin scaffolding and native AI ecosystem, but discards existing Go infrastructure, consumes significantly more RAM and worker processes (Gunicorn/Uvicorn + Celery) for concurrent WebSockets and background jobs, and forces Python's runtime overhead onto billing, scheduling, and RBAC before AI is even in scope.

## Consequences

- v1 ships as a single Go binary (`etkan/server`) paired with Next.js (`etkan/client`), PostgreSQL, and Redis—minimizing operational complexity and hosting cost.
- Database access uses explicit SQL via `sqlc` + `pgx/v5` + `goose` rather than an ORM, preserving full control over multi-tenant filtering and GiST constraints.
- Background jobs (session reminders, outbox dispatch, 7-day subscription Grace Period checks, email delivery) run inside the Go binary backed by PostgreSQL (`outbox_events` / River-style workers).
- When Phase 2 AI features (Book Q&A Bot, speech/Tajweed ML) are introduced, Go calls a dedicated Python FastAPI sidecar over an internal contract without rewriting the core SaaS.
