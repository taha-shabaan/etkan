# Etkan Backend

This workspace contains a modular monolith backend skeleton for the Etkan Quran learning SaaS platform.

## Architecture highlights

- Go 1.23+ with Gin
- Modular monolith under internal/modules
- Shared kernel under internal/shared
- PostgreSQL + Redis ready for future sqlc/pgx integration
- Auth, scheduling, payment, organization, and user modules scaffolded
- Docker and docker-compose included for local development

## Run locally

```bash
go run ./cmd/etkan-api
```

## Build

```bash
go test ./...
```
