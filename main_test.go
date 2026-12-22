package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	app := newApp()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "Hello, World!" {
		t.Fatalf("GET / = %d %q, want 200 %q", resp.StatusCode, string(body), "Hello, World!")
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/book", nil))
	if err != nil {
		t.Fatalf("GET book list: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/book status = %d, want 200", resp.StatusCode)
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if err != nil {
		t.Fatalf("GET unknown: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unknown status = %d, want 404", resp.StatusCode)
	}
	if string(body) != `{"error":"route not found"}` {
		t.Fatalf("GET unknown body = %q, want JSON error", string(body))
	}
}
