.PHONY: run build backup test test-race vet lint fmt tidy

BINARY := bin/api

run:
	go run ./cmd/api

build:
	go build -o $(BINARY) ./cmd/api
	go build -o bin/dbbackup ./cmd/dbbackup

backup:
	go run ./cmd/dbbackup -out ./backups

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

lint: vet
	@command -v golangci-lint >/dev/null 2>&1 || (echo "golangci-lint not installed; install with: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0" && exit 1)
	golangci-lint run

fmt:
	gofmt -s -w .

tidy:
	go mod tidy
