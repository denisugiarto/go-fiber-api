package server

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/denzord/go-fiber-api/internal/database"
	"github.com/gofiber/fiber/v2"
)

func newTestApp(t *testing.T, allowedOrigins []string) *fiber.App {
	t.Helper()

	db, err := database.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return New(Options{
		DB:             db,
		AllowedOrigins: allowedOrigins,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func testRequest(t *testing.T, app *fiber.App, req *http.Request) (*http.Response, string) {
	t.Helper()

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(body)
}

func TestHealthz(t *testing.T) {
	app := newTestApp(t, []string{"*"})

	resp, body := testRequest(t, app, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if body != `{"status":"ok"}` {
		t.Fatalf("body = %q, want health status", body)
	}
}

func TestRootHelloWorld(t *testing.T) {
	app := newTestApp(t, []string{"*"})

	resp, body := testRequest(t, app, httptest.NewRequest(http.MethodGet, "/", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if body != "Hello, World!" {
		t.Fatalf("body = %q, want %q", body, "Hello, World!")
	}
}

func TestNotFoundReturnsJSON(t *testing.T) {
	app := newTestApp(t, []string{"*"})

	resp, body := testRequest(t, app, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
	if body != `{"error":"route not found"}` {
		t.Fatalf("body = %q, want JSON error", body)
	}
}

func TestBookRoutesRegistered(t *testing.T) {
	app := newTestApp(t, []string{"*"})

	resp, body := testRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/book", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, http.StatusOK, body)
	}
}

func TestCORSAllowedOrigin(t *testing.T) {
	app := newTestApp(t, []string{"https://app.example.com"})

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/book", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)

	resp, _ := testRequest(t, app, req)
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}
}

func TestHealthzDatabaseUnavailable(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	app := New(Options{
		DB:             db,
		AllowedOrigins: []string{"*"},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	resp, body := testRequest(t, app, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
	if body != `{"error":"database unavailable"}` {
		t.Fatalf("body = %q, want database unavailable", body)
	}
}
