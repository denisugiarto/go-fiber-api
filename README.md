# go-fiber-api

REST API book CRUD dengan Go 1.22, Fiber v2, dan SQLite (`modernc.org/sqlite`, pure Go tanpa CGO).

## Fitur

- CRUD book dengan validasi input dan SQLite persisten + migrasi otomatis
- Pagination dan pencarian (`page`, `per_page`, `search`)
- Autentikasi API key (`Authorization: Bearer <token>`) dengan RBAC (`reader`, `writer`, `admin`)
- Rate limiting per IP, CORS allowlist, security headers (helmet)
- HTTP server timeouts, body limit 1 MiB, graceful shutdown
- Structured JSON logging dengan `request_id` dan `trace_id` (OpenTelemetry)
- Metrics Prometheus (`/metrics`), health check terpisah (`/livez`, `/readyz`)
- Backup SQLite online (`cmd/dbbackup`)
- OpenAPI spec di [docs/openapi.yaml](docs/openapi.yaml)

## Menjalankan

```bash
export API_KEYS="dev-admin-key:admin,dev-writer-key:writer,dev-reader-key:reader"
make run
# atau
go run ./cmd/api
```

Lihat `.env.example` untuk seluruh environment variable:

| Variable | Default | Keterangan |
| --- | --- | --- |
| `APP_ENV` | `development` | `development` atau `production`. Di production, `CORS_ALLOW_ORIGINS` tidak boleh `*`. |
| `PORT` | `3000` | Port HTTP server (1-65535) |
| `DATABASE_DSN` | `file:books.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` | DSN SQLite |
| `API_KEYS` | wajib | Daftar `token:role` dipisah koma. Role: `reader`, `writer`, `admin`. |
| `CORS_ALLOW_ORIGINS` | `*` | Origin CORS dipisah koma; wajib spesifik di production |
| `RATE_LIMIT_MAX` | `100` | Maksimal request per IP per window |
| `RATE_LIMIT_WINDOW_SECONDS` | `60` | Panjang window rate limit |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | kosong | Endpoint OTLP HTTP; kosong = tracing nonaktif |
| `OTEL_SERVICE_NAME` | `go-fiber-api` | Nama service untuk tracing |

## Autentikasi & RBAC

Semua endpoint API kecuali `/`, `/livez`, `/readyz`, `/healthz` membutuhkan header:

```
Authorization: Bearer <token>
```

| Role | Hak akses |
| --- | --- |
| `reader` | `GET /api/v1/book`, `GET /api/v1/book/:id`, `GET /metrics` |
| `writer` | Semua akses reader + `POST` dan `PUT` book |
| `admin` | Semua akses + `DELETE` book |

Token dibandingkan constant-time. Jangan pernah menulis token ke log atau commit ke repository.

## Endpoint

| Method | Path | Role | Keterangan |
| --- | --- | --- | --- |
| GET | `/` | publik | Hello, World! |
| GET | `/livez` | publik | Liveness probe (proses hidup) |
| GET | `/readyz` | publik | Readiness probe (termasuk ping database) |
| GET | `/healthz` | publik | Alias dari `/readyz` |
| GET | `/metrics` | reader | Metrics Prometheus |
| GET | `/api/v1/book` | reader | Daftar book (pagination + search) |
| GET | `/api/v1/book/:id` | reader | Detail book |
| POST | `/api/v1/book` | writer/admin | Tambah book (`title`, `author` wajib, maks 255 karakter) |
| PUT | `/api/v1/book/:id` | writer/admin | Update book |
| DELETE | `/api/v1/book/:id` | admin | Hapus book |

### Query parameter daftar book

| Parameter | Default | Keterangan |
| --- | --- | --- |
| `page` | `1` | Halaman (minimal 1) |
| `per_page` | `10` | Jumlah per halaman (1-100) |
| `search` | - | Filter case-insensitive pada `title`/`author` (maks 100 karakter) |

Contoh:

```bash
curl http://localhost:3000/api/v1/book?page=1&per_page=10 \
  -H "Authorization: Bearer dev-reader-key"
```

Response sukses list:

```json
{
  "data": [
    { "id": 1, "title": "Belajar Go", "author": "Deni" }
  ],
  "meta": { "page": 1, "per_page": 10, "total": 1, "total_pages": 1 }
}
```

Response error konsisten:

```json
{
  "error": "book not found",
  "code": "NOT_FOUND",
  "request_id": "6f0c1c9c-7f4e-4e0d-9a2b-8f5f9a1b2c3d"
}
```

Kode error: `INVALID_REQUEST`, `VALIDATION_ERROR`, `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`,
`ROUTE_NOT_FOUND`, `METHOD_NOT_ALLOWED`, `RATE_LIMITED`, `PAYLOAD_TOO_LARGE`, `INTERNAL_ERROR`,
`SERVICE_UNAVAILABLE`.

## Keamanan & hardening

- Semua SQL memakai parameter binding; LIKE wildcard di-escape.
- `fiber.Config` membatasi `ReadTimeout` 5s, `WriteTimeout` 10s, `IdleTimeout` 60s, `BodyLimit` 1 MiB.
- Middleware `helmet` menambahkan security headers; CORS dibatasi allowlist.
- Rate limiting in-memory per IP (untuk multi-replica gunakan rate limiter terdistribusi seperti Redis).
- Error internal tidak pernah bocor ke client; detail hanya dicatat di log terstruktur.

## Observability

- Log JSON via `log/slog` berisi `request_id`, `method`, `path`, `status`, `duration_ms`, `ip`,
  serta `trace_id`/`span_id` bila tracing aktif.
- `GET /metrics` (butuh role reader) mengekspos `http_requests_total` dan
  `http_request_duration_seconds` dengan label route template (bukan path mentah).
- Tracing OpenTelemetry dikonfigurasi lewat `OTEL_EXPORTER_OTLP_ENDPOINT` (W3C Trace Context
  dipropagasikan via header `traceparent`/`tracestate`).

## Database & backup

Migrasi SQL ada di `internal/database/migrations/` dan dijalankan otomatis saat startup.

Backup online (aman selama aplikasi berjalan):

```bash
make backup
# atau
go run ./cmd/dbbackup -out ./backups
```

Restore: hentikan aplikasi, salin file backup ke path `DATABASE_DSN`, lalu jalankan lagi.

## Docker & CI

```bash
docker build -t go-fiber-api .
docker run --rm -p 3000:3000 \
  -e API_KEYS="dev-admin-key:admin" \
  -v books-data:/data \
  go-fiber-api
```

Image berjalan sebagai user non-root dengan volume `/data` untuk SQLite. CI GitHub Actions
(`.github/workflows/ci.yml`) menjalankan gofmt check, `go vet`, golangci-lint, test `-race`,
govulncheck, build, dan validasi Docker build.

## Struktur project

```
cmd/api/                 Entrypoint API: config, auth, database, telemetry, server
cmd/dbbackup/            CLI backup SQLite online
internal/auth/           API key authentication + RBAC
internal/book/           Domain, validasi, repository, HTTP handler
internal/config/         Loading dan validasi environment variable
internal/database/       Koneksi SQLite, migrasi SQL, backup
internal/httpapi/        Error response & kode error konsisten
internal/metrics/        Metrics Prometheus
internal/server/         Wiring Fiber, middleware, routes, health check
internal/telemetry/      OpenTelemetry tracing
docs/openapi.yaml        OpenAPI 3.0 spec
```

## Development

```bash
make test        # go test ./...
make test-race   # go test -race ./...
make vet         # go vet ./...
make lint        # go vet + golangci-lint
make fmt         # gofmt -s -w .
```

Aturan coding untuk kontributor dan AI coding agent tersedia di [AGENTS.md](AGENTS.md).
