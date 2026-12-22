# go-fiber-api

REST API using Go Language with Fiber Framework. Data disimpan in-memory.

## Menjalankan

```bash
go run .
```

Port default `3000`, bisa diubah lewat env `PORT`.

## Endpoint

| Method | Path | Keterangan |
| --- | --- | --- |
| GET | `/` | Hello, World! |
| GET | `/api/v1/book` | Daftar semua book |
| GET | `/api/v1/book/:id` | Detail book |
| POST | `/api/v1/book` | Tambah book (`title`, `author` wajib) |
| PUT | `/api/v1/book/:id` | Update book (`title`, `author` wajib) |
| DELETE | `/api/v1/book/:id` | Hapus book |

## Test

```bash
go test ./...
```
