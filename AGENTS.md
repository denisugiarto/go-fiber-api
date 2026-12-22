# AGENTS.md

Instructions for AI coding agents and contributors working on this repository.

## Project overview

REST API built with Go 1.27, Fiber v2, and SQLite (`modernc.org/sqlite`, pure Go, no CGO).

Architecture:

- `cmd/api` — entrypoint: config, auth, database, telemetry, HTTP server, graceful shutdown.
- `cmd/dbbackup` — CLI for online SQLite backup (`VACUUM INTO`).
- `internal/config` — environment configuration loading and validation.
- `internal/auth` — API key authentication (Bearer) and RBAC (`reader`, `writer`, `admin`).
- `internal/database` — SQLite connection, embedded SQL migrations, backup.
- `internal/book` — domain model, validation, repository (SQL), HTTP handler.
- `internal/httpapi` — consistent error payload and error code mapping.
- `internal/metrics` — Prometheus metrics and middleware.
- `internal/telemetry` — OpenTelemetry tracing setup and middleware.
- `internal/server` — Fiber app wiring, middleware, routes, error handler.
- `docs/openapi.yaml` — API contract; keep it in sync with handlers.

## Commands

- Run: `make run` or `go run ./cmd/api` (requires `API_KEYS`)
- Backup: `make backup` or `go run ./cmd/dbbackup -out ./backups`
- Test: `make test` or `go test ./...`
- Race tests: `make test-race` or `go test -race ./...`
- Vet: `make vet` or `go vet ./...`
- Lint: `make lint` (runs `go vet` + `golangci-lint run`; fails if golangci-lint is missing)
- Format: `make fmt` or `gofmt -s -w .`
- Dependencies: `make tidy` or `go mod tidy`

## Rules (MUST follow)

1. **Respect layer boundaries.** Handlers parse/validate HTTP input and map results to
   status codes; they never contain SQL. Repositories own all SQL and use parameterized
   queries only. Domain validation lives on domain types (e.g. `book.Input.NormalizeAndValidate`).
2. **Handle errors properly.** Wrap with `fmt.Errorf("context: %w", err)`, use `errors.Is`
   for sentinel errors (`book.ErrNotFound`), never ignore errors (only explicit `_ =` for
   cleanup), never leak internal error details to clients. Use `httpapi.WriteError` with an
   appropriate error code. Every error response is `{"error","code","request_id"}`.
3. **Use context and timeouts.** Every database or I/O call takes `context.Context` and a
   timeout; propagate the request context.
4. **Validate at the boundary.** Trim strings, enforce maximum lengths, and bound
   pagination parameters. Reject invalid IDs and query parameters with `400`.
5. **Preserve the API contract.** Routes are versioned under `/api/v1`. List responses use
   `{"data":[...],"meta":{"page":...,"per_page":...,"total":...,"total_pages":...}}`.
   Any behavior change must update `README.md`, `docs/openapi.yaml`, and tests.
6. **Configure through environment variables.** New env vars must be validated in
   `internal/config`, documented in `.env.example` and `README.md`. Never commit secrets.
   `APP_ENV=production` must reject wildcard CORS.
7. **Migrate the database safely.** Add a new numbered file in
   `internal/database/migrations/` (e.g. `0002_add_column.sql`). Never edit an
   already-applied migration. Use parameterized queries and `LIMIT` on list queries.
8. **Test every change.** Every feature or bug fix needs tests. Use table-driven tests
   where appropriate, in-memory SQLite (`:memory:`) for integration tests, and Fiber's
   `app.Test`. Run `go test -race ./...` before finishing. Tests must not require
   network access or external services.
9. **Write idiomatic Go.** Run `gofmt`/`goimports`; prefer small focused functions and
   early returns; avoid global mutable state; add doc comments to exported identifiers;
   use `log/slog` for structured logging. Do not add dependencies without justification;
   run `go mod tidy`.
10. **Keep it secure.** Parameterized SQL only, strict input validation. Every protected
    route must go through `auth.Middleware()` and `auth.Require(permission)`. Never log
    API key tokens or sensitive data. CORS allowlist is required in production; keep HTTP
    timeouts and body limits in place.
11. **Observability rules.** Access logs include `request_id` (and `trace_id` when tracing
    is active). Metrics must use route templates (`c.Route().Path`), never raw paths, to
    avoid high cardinality. Keep `/livez` cheap and `/readyz` reflective of dependencies.
12. **Keep changes focused.** Make the smallest change that satisfies the task. Do not
    refactor unrelated code or change behavior that was not requested.
13. **Definition of done.** Code compiles, `gofmt` is clean, `go vet` passes, tests pass
    (including `-race`), docs/OpenAPI/env examples are updated when behavior/config
    changes, and no scratch files or secrets are left behind.

If a user request conflicts with these rules, point out the conflict and confirm before
proceeding.
