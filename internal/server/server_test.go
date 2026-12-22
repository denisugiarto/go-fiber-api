package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/denzord/go-fiber-api/internal/auth"
	"github.com/denzord/go-fiber-api/internal/database"
	"github.com/denzord/go-fiber-api/internal/httpapi"
	"github.com/gofiber/fiber/v2"
)

const (
	testAPIKeys     = "reader-token:reader,writer-token:writer,admin-token:admin"
	readerToken     = "reader-token"
	writerToken     = "writer-token"
	adminToken      = "admin-token"
	discardLogLevel = 0
)

func newTestServer(t *testing.T, allowedOrigins []string, rateLimitMax int) (*fiber.App, *sql.DB) {
	t.Helper()

	db, err := database.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	authenticator, err := auth.New(testAPIKeys)
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}

	app, err := New(Options{
		DB:              db,
		AllowedOrigins:  allowedOrigins,
		Logger:          slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.Level(discardLogLevel)})),
		Auth:            authenticator,
		RateLimitMax:    rateLimitMax,
		RateLimitWindow: time.Minute,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return app, db
}

func newTestApp(t *testing.T, allowedOrigins []string, rateLimitMax int) *fiber.App {
	t.Helper()
	app, _ := newTestServer(t, allowedOrigins, rateLimitMax)
	return app
}

func testRequest(t *testing.T, app *fiber.App, method, path, token, body string) (*http.Response, string) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(raw)
}

func decodeError(t *testing.T, body string) httpapi.ErrorResponse {
	t.Helper()

	var errResp httpapi.ErrorResponse
	if err := json.Unmarshal([]byte(body), &errResp); err != nil {
		t.Fatalf("decode error response %q: %v", body, err)
	}
	return errResp
}

func TestNewValidation(t *testing.T) {
	authenticator, err := auth.New(testAPIKeys)
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}

	cases := []struct {
		name string
		opts Options
	}{
		{name: "missing database", opts: Options{Auth: authenticator, AllowedOrigins: []string{"*"}}},
		{name: "missing auth", opts: Options{DB: &sql.DB{}, AllowedOrigins: []string{"*"}}},
		{name: "missing origins", opts: Options{DB: &sql.DB{}, Auth: authenticator}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.opts); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}
}

func TestPublicEndpoints(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 1000)

	cases := []struct {
		path string
		want string
	}{
		{path: "/", want: "Hello, World!"},
		{path: "/livez", want: `{"status":"ok"}`},
		{path: "/readyz", want: `{"status":"ok"}`},
		{path: "/healthz", want: `{"status":"ok"}`},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			resp, body := testRequest(t, app, http.MethodGet, tc.path, "", "")
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
			}
			if body != tc.want {
				t.Fatalf("body = %q, want %q", body, tc.want)
			}
		})
	}
}

func TestReadinessDatabaseUnavailable(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	authenticator, err := auth.New(testAPIKeys)
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}
	app, err := New(Options{
		DB:             db,
		AllowedOrigins: []string{"*"},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:           authenticator,
		RateLimitMax:   1000,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	resp, body := testRequest(t, app, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
	errResp := decodeError(t, body)
	if errResp.Code != httpapi.CodeServiceUnavailable {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeServiceUnavailable)
	}
}

func TestAuthentication(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 1000)

	resp, body := testRequest(t, app, http.MethodGet, "/api/v1/book", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get(fiber.HeaderWWWAuthenticate); got != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
	}
	if errResp := decodeError(t, body); errResp.Code != httpapi.CodeUnauthorized {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeUnauthorized)
	}

	resp, _ = testRequest(t, app, http.MethodGet, "/api/v1/book", "invalid-token", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d, want 401", resp.StatusCode)
	}
}

func TestRBACAndBookFlow(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 1000)

	resp, _ := testRequest(t, app, http.MethodGet, "/api/v1/book", readerToken, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reader GET status = %d, want 200", resp.StatusCode)
	}

	resp, body := testRequest(t, app, http.MethodPost, "/api/v1/book", readerToken, `{"title":"Go","author":"Gopher"}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader POST status = %d, want 403", resp.StatusCode)
	}
	if errResp := decodeError(t, body); errResp.Code != httpapi.CodeForbidden {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeForbidden)
	}

	resp, _ = testRequest(t, app, http.MethodPost, "/api/v1/book", writerToken, `{"title":"Go","author":"Gopher"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("writer POST status = %d, want 201", resp.StatusCode)
	}

	resp, _ = testRequest(t, app, http.MethodDelete, "/api/v1/book/1", writerToken, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("writer DELETE status = %d, want 403", resp.StatusCode)
	}

	resp, _ = testRequest(t, app, http.MethodDelete, "/api/v1/book/1", adminToken, "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("admin DELETE status = %d, want 204", resp.StatusCode)
	}

	resp, body = testRequest(t, app, http.MethodGet, "/api/v1/book/1", readerToken, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted book status = %d, want 404", resp.StatusCode)
	}
	if errResp := decodeError(t, body); errResp.Code != httpapi.CodeNotFound {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeNotFound)
	}
}

func TestNotFoundAndRequestID(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 1000)

	resp, body := testRequest(t, app, http.MethodGet, "/does-not-exist", readerToken, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	errResp := decodeError(t, body)
	if errResp.Code != httpapi.CodeRouteNotFound {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeRouteNotFound)
	}
	requestID := resp.Header.Get("X-Request-Id")
	if requestID == "" {
		t.Fatal("X-Request-Id header is empty")
	}
	if errResp.RequestID != requestID {
		t.Fatalf("body request_id = %q, header = %q", errResp.RequestID, requestID)
	}
}

func TestCORSAndSecurityHeaders(t *testing.T) {
	app := newTestApp(t, []string{"https://app.example.com"}, 1000)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/book", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}

	resp, _ = testRequest(t, app, http.MethodGet, "/", "", "")
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 1000)

	resp, _ := testRequest(t, app, http.MethodGet, "/metrics", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("metrics without token status = %d, want 401", resp.StatusCode)
	}

	resp, _ = testRequest(t, app, http.MethodGet, "/api/v1/book", readerToken, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("book list status = %d, want 200", resp.StatusCode)
	}

	resp, body := testRequest(t, app, http.MethodGet, "/metrics", readerToken, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(body, "http_requests_total") {
		t.Fatalf("metrics body missing http_requests_total")
	}
	if !strings.Contains(body, `route="/api/v1/book"`) {
		t.Fatalf("metrics body missing route label for /api/v1/book")
	}
}

func TestRateLimiting(t *testing.T) {
	app := newTestApp(t, []string{"*"}, 2)

	for i := 0; i < 2; i++ {
		resp, _ := testRequest(t, app, http.MethodGet, "/api/v1/book", readerToken, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, resp.StatusCode)
		}
	}

	resp, body := testRequest(t, app, http.MethodGet, "/api/v1/book", readerToken, "")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("limited request status = %d, want 429", resp.StatusCode)
	}
	if errResp := decodeError(t, body); errResp.Code != httpapi.CodeRateLimited {
		t.Fatalf("code = %q, want %q", errResp.Code, httpapi.CodeRateLimited)
	}

	resp, _ = testRequest(t, app, http.MethodGet, "/livez", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("livez status after limit = %d, want 200", resp.StatusCode)
	}
}
