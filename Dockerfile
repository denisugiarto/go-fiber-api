# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dbbackup ./cmd/dbbackup

FROM alpine:3.20

RUN addgroup -S app && adduser -S -G app app \
    && mkdir -p /data /app \
    && chown -R app:app /data /app

COPY --from=builder /out/api /app/api
COPY --from=builder /out/dbbackup /app/dbbackup

WORKDIR /app
USER app

ENV PORT=3000 \
    DATABASE_DSN="file:/data/books.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

EXPOSE 3000
VOLUME ["/data"]

ENTRYPOINT ["/app/api"]
