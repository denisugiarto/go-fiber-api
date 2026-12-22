.PHONY: run build test test-race vet lint fmt tidy

BINARY := bin/api

run:
	go run ./cmd/api

build:
	go build -o $(BINARY) ./cmd/api

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

lint:
	go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint not installed; skipping"; fi

fmt:
	gofmt -s -w .

tidy:
	go mod tidy
