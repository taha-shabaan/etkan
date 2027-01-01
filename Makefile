.DEFAULT_GOAL := help
SHELL := /usr/bin/env bash

# Paths & tools
SERVER_DIR := server
CLIENT_DIR := client
SQLC := $(shell command -v sqlc 2>/dev/null || echo "$(HOME)/go/bin/sqlc")

# Local defaults (aligned with server/docker-compose.yml & ADR-0009)
DATABASE_URL ?= postgres://etkan:etkan@localhost:5436/etkan?sslmode=disable
REDIS_URL ?= redis://localhost:6380/0
APP_BASE_DOMAIN ?= etkan.com
SERVER_PORT ?= 8080
CLIENT_PORT ?= 3000
NEXT_PUBLIC_API_URL ?= http://localhost:$(SERVER_PORT)

.PHONY: help \
	infra-up infra-down infra-logs infra-reset \
	dev dev-server dev-server-mem dev-client \
	stop stop-server stop-client stop-all \
	migrate-up migrate-down migrate-status migrate-create sqlc \
	test test-server test-server-fast test-domain test-arch \
	test-client-typecheck test-client-e2e test-client-e2e-ui \
	build build-server build-client lint-client clean

##@ Help
help: ## Show all available Etkan Make commands
	@awk 'BEGIN {FS = ":.*##"; printf "\n\033[1mEtkan Development & Testing Makefile\033[0m\n"} \
		/^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2 } \
		/^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
	@echo ""

##@ Infrastructure (Docker Compose)
infra-up: ## Start Postgres (5436), Redis (6380), and MinIO (9000/9001) and wait until ready
	cd $(SERVER_DIR) && docker compose up -d postgres redis minio
	@echo "Waiting for PostgreSQL (5436) and Redis (6380)..."
	@for i in $$(seq 1 25); do \
		cd $(SERVER_DIR) && docker compose exec -T postgres pg_isready -U etkan -d etkan >/dev/null 2>&1 && \
		docker compose exec -T redis redis-cli ping >/dev/null 2>&1 && break; \
		sleep 1; \
	done
	@echo "Infra ready: Postgres :5436 | Redis :6380 | MinIO :9000 (console :9001)"

infra-down: ## Stop Docker Compose infrastructure containers
	cd $(SERVER_DIR) && docker compose down

infra-logs: ## Tail Docker Compose logs (postgres, redis, minio)
	cd $(SERVER_DIR) && docker compose logs -f postgres redis minio

infra-reset: ## Stop containers and WIPE local Postgres/MinIO volumes
	cd $(SERVER_DIR) && docker compose down -v

##@ Development (Run Server & Client)
dev-server: ## Run Go API server (:8080) connected to local Postgres + Redis
	cd $(SERVER_DIR) && \
		APP_ENV=development \
		APP_BASE_DOMAIN=$(APP_BASE_DOMAIN) \
		SERVER_PORT=$(SERVER_PORT) \
		DATABASE_URL="$(DATABASE_URL)" \
		REDIS_URL="$(REDIS_URL)" \
		go run ./cmd/etkan-api

dev-server-mem: ## Run Go API server (:8080) in fast in-memory mode (no Docker required)
	cd $(SERVER_DIR) && \
		APP_ENV=development \
		APP_BASE_DOMAIN=$(APP_BASE_DOMAIN) \
		SERVER_PORT=$(SERVER_PORT) \
		DATABASE_URL="" \
		go run ./cmd/etkan-api

dev-client: ## Run Next.js frontend dev server (:3000)
	cd $(CLIENT_DIR) && \
		BACKEND_URL="http://localhost:$(SERVER_PORT)" \
		NEXT_PUBLIC_API_URL="$(NEXT_PUBLIC_API_URL)" \
		npm run dev -- --port $(CLIENT_PORT)

dev: stop infra-up migrate-up ## Stop old dev processes, start infra, apply migrations, and run Go API (:8080) + Next.js (:3000)
	@echo "Starting Etkan API (:$(SERVER_PORT)) and Web Client (:$(CLIENT_PORT)) — press Ctrl+C to stop both"
	@set -euo pipefail; \
	$(MAKE) dev-server & pid1=$$!; \
	$(MAKE) dev-client & pid2=$$!; \
	trap 'kill -TERM $$pid1 $$pid2 2>/dev/null || true; $(MAKE) stop >/dev/null 2>&1 || true' EXIT INT TERM; \
	wait $$pid1 $$pid2

stop-server: ## Stop running Go API server (:8080 / etkan-api)
	@fuser -k -TERM $(SERVER_PORT)/tcp >/dev/null 2>&1 || true
	@pids=$$(lsof -ti tcp:$(SERVER_PORT) 2>/dev/null || true); \
	if [ -n "$$pids" ]; then kill -TERM $$pids 2>/dev/null || true; sleep 0.3; kill -KILL $$pids 2>/dev/null || true; fi
	@pkill -f "[c]md/etkan-api|[b]in/etkan-api" 2>/dev/null || true
	@if ss -tln 2>/dev/null | grep -q ":$(SERVER_PORT) "; then \
		echo "Warning: port $(SERVER_PORT) is still in use (possibly owned by another user or container). Run: make dev SERVER_PORT=8081"; \
	else \
		echo "Stopped Go API server (port $(SERVER_PORT))."; \
	fi

stop-client: ## Stop running Next.js dev servers (:3000 / :3100)
	@for port in $(CLIENT_PORT) 3100; do \
		fuser -k -TERM $$port/tcp >/dev/null 2>&1 || true; \
		sleep 0.2; \
		fuser -k -KILL $$port/tcp >/dev/null 2>&1 || true; \
		pids=$$(lsof -ti tcp:$$port 2>/dev/null || true); \
		if [ -n "$$pids" ]; then kill -KILL $$pids 2>/dev/null || true; fi; \
	done
	@pkill -KILL -f "[n]ext dev|[n]ext-server" 2>/dev/null || true
	@echo "Stopped Next.js client (ports $(CLIENT_PORT), 3100)."

stop: stop-server stop-client ## Stop running Go API server and Next.js client

stop-all: stop infra-down ## Stop Go API, Next.js client, and Docker infrastructure containers

##@ Database Migrations & Codegen
migrate-up: ## Apply all pending goose SQL migrations to local Postgres
	cd $(SERVER_DIR) && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate up

migrate-down: ## Roll back the latest goose SQL migration
	cd $(SERVER_DIR) && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate down

migrate-status: ## Print current goose migration status
	cd $(SERVER_DIR) && DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate status

migrate-create: ## Create a new SQL migration (usage: make migrate-create NAME=academy_rbac)
	@if [ -z "$(NAME)" ]; then echo "Usage: make migrate-create NAME=your_migration_name"; exit 1; fi
	cd $(SERVER_DIR) && go run ./cmd/migrate create $(NAME)

sqlc: ## Regenerate type-safe Go queries per Bounded Context (sqlc generate)
	cd $(SERVER_DIR) && "$(SQLC)" generate

##@ Testing (TDD Seams)
test-domain: ## Run fast pure Domain Aggregate tests (< 10ms, no DB)
	cd $(SERVER_DIR) && go test -count=1 -v ./internal/modules/.../domain

test-arch: ## Verify DDD Bounded Context import boundaries (arch_test.go)
	cd $(SERVER_DIR) && go test -count=1 -v ./internal -run TestDDDArchitectureBoundaries

test-server-fast: ## Run Go race tests without Docker (skips Postgres/Redis integration tests)
	cd $(SERVER_DIR) && go test -count=1 -race -v ./...

test-server: ## Run full Go race tests against real Postgres (RLS/pgvector) + Redis (0 skips)
	cd $(SERVER_DIR) && docker compose up -d postgres redis
	@for i in $$(seq 1 20); do \
		cd $(SERVER_DIR) && docker compose exec -T postgres pg_isready -U etkan -d etkan >/dev/null 2>&1 && break; \
		sleep 1; \
	done
	cd $(SERVER_DIR) && \
		TEST_DATABASE_URL="$(DATABASE_URL)" \
		TEST_REDIS_URL="$(REDIS_URL)" \
		go test -count=1 -race -v ./...

test-client-typecheck: ## Run TypeScript typecheck in client/
	cd $(CLIENT_DIR) && npx tsc --noEmit

test-client-e2e: ## Run Playwright E2E browser tests (auto-boots Next.js webServer)
	cd $(CLIENT_DIR) && npx playwright test

test-client-e2e-ui: ## Open Playwright interactive UI runner
	cd $(CLIENT_DIR) && npx playwright test --ui

test: test-server test-client-typecheck lint-client test-client-e2e ## Run full test suite: Go (Postgres+Redis+Race) + TS + ESLint + Playwright E2E

##@ Build, Lint & Clean
build-server: ## Compile Go server binaries (server/bin/etkan-api & server/bin/migrate)
	mkdir -p $(SERVER_DIR)/bin
	cd $(SERVER_DIR) && go build -o bin/etkan-api ./cmd/etkan-api
	cd $(SERVER_DIR) && go build -o bin/migrate ./cmd/migrate

build-client: ## Build Next.js production bundle
	cd $(CLIENT_DIR) && npm run build

build: build-server build-client ## Build both Go server binaries and Next.js client

lint-client: ## Run ESLint in client/
	cd $(CLIENT_DIR) && npm run lint

clean: ## Remove built binaries and Playwright test artifacts
	rm -rf $(SERVER_DIR)/bin $(CLIENT_DIR)/test-results $(CLIENT_DIR)/playwright-report
