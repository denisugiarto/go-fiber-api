# go-fiber-api

REST API menggunakan Go 1.22, Fiber v2, dan SQLite (`modernc.org/sqlite`, pure Go tanpa CGO).

## Fitur

- CRUD book dengan validasi input
- Penyimpanan persisten di SQLite + migrasi otomatis
- Pagination dan pencarian (`page`, `per_page`, `search`)
- CORS, request ID, structured logging, recover middleware, graceful shutdown
- Health check `/healthz`
- Test otomatis (unit + integration dengan in-memory SQLite)

## Menjalankan

```bash
make run
# atau
go run ./cmd/api
```

Konfigurasi lewat environment variable (lihat `.env.example`):

| Variable | Default | Keterangan |
| --- | --- | --- |
| `PORT` | `3000` | Port HTTP server (1-65535) |
| `DATABASE_DSN` | `file:books.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` | DSN SQLite |
| `CORS_ALLOW_ORIGINS` | `*` | Daftar origin CORS dipisah koma (batasi di production) |

## Endpoint

| Method | Path | Keterangan |
| --- | --- | --- |
| GET | `/` | Hello, World! |
| GET | `/healthz` | Health check (termasuk ping database) |
| GET | `/api/v1/book` | Daftar book (pagination + search) |
| GET | `/api/v1/book/:id` | Detail book |
| POST | `/api/v1/book` | Tambah book (`title`, `author` wajib, maks 255 karakter) |
| PUT | `/api/v1/book/:id` | Update book (`title`, `author` wajib, maks 255 karakter) |
| DELETE | `/api/v1/book/:id` | Hapus book |

### Query parameter daftar book

| Parameter | Default | Keterangan |
| --- | --- | --- |
| `page` | `1` | Halaman (minimal 1) |
| `per_page` | `10` | Jumlah per halaman (1-100) |
| `search` | - | Filter case-insensitive pada `title` atau `author` (maks 100 karakter) |

Contoh response:

```json
{
  "data": [
    { "id": 1, "title": "Belajar Go", "author": "Deni" }
  ],
  "meta": {
    "page": 1,
    "per_page": 10,
    "total": 1,
    "total_pages": 1
  }
}
```

Semua error dikembalikan dengan format `{"error":"<message>"}`.

## Struktur project

```
cmd/api/                 Entrypoint: config, database, server, graceful shutdown
internal/config/         Loading dan validasi environment variable
internal/database/       Koneksi SQLite + migrasi SQL (embedded)
internal/book/           Domain, validasi, repository, HTTP handler
internal/server/         Wiring Fiber, middleware, routes, error handler
```

Migrasi database ada di `internal/database/migrations/` dan dijalankan otomatis saat startup.

## Development

```bash
make test        # go test ./...
make test-race   # go test -race ./...
make vet         # go vet ./...
make lint        # go vet + golangci-lint (jika terpasang)
make fmt         # gofmt -s -w .
```

Aturan coding untuk kontributor dan AI coding agent tersedia di [AGENTS.md](AGENTS.md).
