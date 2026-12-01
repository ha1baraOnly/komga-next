# AGENTS.md

Project guidance for AI coding assistants and contributors working in Komga Next.

## Project Overview

- **Backend**: Go `1.26.6`, Gin, PostgreSQL (`sqlx`/`pgx`), Goose migrations (`CGO_ENABLED=0`).
- **Frontend**: React + TypeScript + Tailwind CSS + shadcn/ui under `webui/react/` (Node `24.22.2`, npm `12.2.1`); built to `webui/dist/` and embedded into the Go binary via `-tags='go_json,embed_ui'`.
- **Migration CLI**: `komga-next migrate-sqlite` (also `cmd/sqlitepg-migrate/`) imports upstream Komga SQLite databases (validated against Komga `v1.28.0`) into PostgreSQL.

## Repository Layout

- `cmd/komga/` — main server entrypoint; `cmd/sqlitepg-migrate/` — standalone SQLite importer wrapper.
- `internal/app/` — dependency wiring, HTTP router setup, and lifecycle management.
- `internal/config/` — authoritative environment variable parsing and defaults (`config.go`).
- `internal/domain/` — domain models, repository interfaces, and business services.
- `internal/infrastructure/` — PostgreSQL adapters & Goose migrations, search index, archive/media processing, security, observability, and SQLite migrator.
- `internal/interfaces/` — HTTP handlers/DTOs/middleware, OPDS, KOReader, and background task dispatchers.
- `pkg/` — reusable packages without domain coupling.
- `webui/react/` — React application, unit tests, and Playwright E2E harness.
- `docs/` — public user/operator documentation ([docs/README.md](docs/README.md)) and generated Swagger 2 artifacts.

## Build & Verification Commands

Prefer scoped checks matching the changed area before running full suites (see [CONTRIBUTING.md](CONTRIBUTING.md) and [Taskfile.yml](Taskfile.yml)):

```bash
# Backend
go test ./...
CGO_ENABLED=0 go build -tags='go_json' ./cmd/komga

# Frontend
./scripts/webui.sh deps
./scripts/webui.sh lint
./scripts/webui.sh typecheck
./scripts/webui.sh test
./scripts/webui.sh build
```

## Working Constraints

- **Database & integration tests**: PostgreSQL is the only runtime database. Changes to SQL, migrations, authorization filters, or search must run the relevant PostgreSQL integration tests (requires Docker); never treat skipped tests as passing.
- **Generated artifacts**: After editing Swagger annotations, regenerate `docs/docs.go`, `docs/swagger.json`, and `docs/swagger.yaml` with `task backend:swag` (`swag` v1.16.6). Do not run generators for prose-only changes.
- **Licenses & notices**: When adding, removing, or upgrading Go/npm dependencies or vendored assets, update [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md), [licenses/go/README.md](licenses/go/README.md), and [webui/react/licenses/README.md](webui/react/licenses/README.md) (`node scripts/quality/collect_react_licenses.mjs`).
- **Repository hygiene**: Keep `.env`, build outputs (`webui/dist/`, `komga-next`), and `temp/` out of commits; keep public docs free of local paths, private domains, or secrets.
