package book

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func setupTestApp() *fiber.App {
	resetStore()
	app := fiber.New()
	app.Get("/api/v1/book", GetBooks)
	app.Get("/api/v1/book/:id", GetBook)
	app.Post("/api/v1/book", NewBook)
	app.Put("/api/v1/book/:id", UpdateBook)
	app.Delete("/api/v1/book/:id", DeleteBook)
	return app
}

func doRequest(t *testing.T, app *fiber.App, method, target string, body any) (*http.Response, string) {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		switch v := body.(type) {
		case string:
			buf.WriteString(v)
		default:
			if err := json.NewEncoder(&buf).Encode(v); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
	}

	req := httptest.NewRequest(method, target, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(raw)
}

func TestGetBooksEmpty(t *testing.T) {
	app := setupTestApp()
	resp, body := doRequest(t, app, http.MethodGet, "/api/v1/book", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if body != "[]" {
		t.Fatalf("body = %q, want %q", body, "[]")
	}
}

func TestCreateAndGetBook(t *testing.T) {
	app := setupTestApp()

	resp, body := doRequest(t, app, http.MethodPost, "/api/v1/book", bookInput{Title: "The Go Programming Language", Author: "Alan Donovan"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body = %s", resp.StatusCode, http.StatusCreated, body)
	}

	var created Book
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.ID != 1 || created.Title != "The Go Programming Language" || created.Author != "Alan Donovan" {
		t.Fatalf("unexpected created book: %+v", created)
	}

	resp, body = doRequest(t, app, http.MethodGet, "/api/v1/book/1", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var got Book
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode got: %v", err)
	}
	if got != created {
		t.Fatalf("got = %+v, want %+v", got, created)
	}

	resp, _ = doRequest(t, app, http.MethodPost, "/api/v1/book", bookInput{Title: "Clean Code", Author: "Robert Martin"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("second create status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}

	_, body = doRequest(t, app, http.MethodGet, "/api/v1/book", nil)
	var all []Book
	if err := json.Unmarshal([]byte(body), &all); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(all) != 2 || all[1].ID != 2 {
		t.Fatalf("unexpected list: %+v", all)
	}
}

func TestNewBookValidation(t *testing.T) {
	app := setupTestApp()

	cases := []struct {
		name string
		body any
	}{
		{"missing title", bookInput{Author: "Someone"}},
		{"blank title", bookInput{Title: "   ", Author: "Someone"}},
		{"missing author", bookInput{Title: "Some Book"}},
		{"malformed json", `{"title": `},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := doRequest(t, app, http.MethodPost, "/api/v1/book", tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, http.StatusBadRequest, body)
			}
		})
	}
}

func TestGetBookErrors(t *testing.T) {
	app := setupTestApp()

	resp, _ := doRequest(t, app, http.MethodGet, "/api/v1/book/999", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("not found status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	resp, _ = doRequest(t, app, http.MethodGet, "/api/v1/book/abc", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestUpdateBook(t *testing.T) {
	app := setupTestApp()

	doRequest(t, app, http.MethodPost, "/api/v1/book", bookInput{Title: "Old", Author: "Author"})

	resp, body := doRequest(t, app, http.MethodPut, "/api/v1/book/1", bookInput{Title: "New", Author: "New Author"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d, want %d, body = %s", resp.StatusCode, http.StatusOK, body)
	}
	var updated Book
	if err := json.Unmarshal([]byte(body), &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.ID != 1 || updated.Title != "New" || updated.Author != "New Author" {
		t.Fatalf("unexpected updated book: %+v", updated)
	}

	resp, _ = doRequest(t, app, http.MethodPut, "/api/v1/book/999", bookInput{Title: "X", Author: "Y"})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("update missing status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	resp, _ = doRequest(t, app, http.MethodPut, "/api/v1/book/1", bookInput{Title: ""})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update invalid status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteBook(t *testing.T) {
	app := setupTestApp()

	doRequest(t, app, http.MethodPost, "/api/v1/book", bookInput{Title: "Title", Author: "Author"})

	resp, _ := doRequest(t, app, http.MethodDelete, "/api/v1/book/1", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}

	resp, _ = doRequest(t, app, http.MethodGet, "/api/v1/book/1", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	resp, _ = doRequest(t, app, http.MethodDelete, "/api/v1/book/1", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}
