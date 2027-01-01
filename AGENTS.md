## Agent skills

### Issue tracker

Notion (`Etkan — Project Home` in workspace `goal 2026`) via the Notion MCP server (`notion_notion`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default five canonical triage roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) mapped to the `Triage` property in `Etkan Tasks`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context (`GLOSSARY.md` and `docs/adr/` at the repo root, mirrored in Notion `Etkan Docs & Decisions`). See `docs/agents/domain.md`.

### Testing & TDD

Vertical-slice Red → Green TDD at 3 pre-agreed seams (`domain_test`, `httptest.Server` + `OpenTestDB`/`OpenTestRedis`, and Playwright E2E) with boundary-only fakes. See `docs/agents/testing.md`.

### Coding standards & Dev commands

- **Review standards:** See `CODING_STANDARDS.md` (judgement calls) and `server/internal/arch_test.go` (mechanical DDD/sqlc guards).
- **Commands & environment:** Run tasks from `Makefile` (`make help`, `make dev`, `make test`). Git lives at the monorepo root (`server/` + `client/` + `docs/`); local Docker Postgres (`pgvector`) runs on port `5436` and Redis on `6380`.
- **Git & PR workflow:** `staging` is the default branch. When implementing a new ticket, ALWAYS create a dedicated branch from `staging` (`ticket/<NN>-<slug>`), push it to `origin`, and open a new Pull Request targeting `staging` (`gh pr create --base staging`) using `/pr` (`main` accepts PRs from `staging` only).
