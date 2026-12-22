package book

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/denzord/go-fiber-api/internal/httpapi"
	"github.com/gofiber/fiber/v2"
)

func newTestApp(t *testing.T) (*fiber.App, Repository) {
	t.Helper()

	repo := NewRepository(openTestDB(t))
	app := fiber.New()
	handler := NewHandler(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	app.Get("/api/v1/book", handler.GetBooks)
	app.Get("/api/v1/book/:id", handler.GetBook)
	app.Post("/api/v1/book", handler.NewBook)
	app.Put("/api/v1/book/:id", handler.UpdateBook)
	app.Delete("/api/v1/book/:id", handler.DeleteBook)
	return app, repo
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
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(raw)
}

func TestGetBooksEmpty(t *testing.T) {
	app, _ := newTestApp(t)

	resp, body := doRequest(t, app, http.MethodGet, "/api/v1/book", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if !strings.Contains(body, `"data":[]`) {
		t.Fatalf("body = %q, want empty data array", body)
	}

	var list listResponse
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	wantMeta := paginationMeta{Page: 1, PerPage: 10, Total: 0, TotalPages: 0}
	if list.Meta != wantMeta {
		t.Fatalf("meta = %+v, want %+v", list.Meta, wantMeta)
	}
}

func TestCreateAndGetBook(t *testing.T) {
	app, _ := newTestApp(t)

	resp, body := doRequest(t, app, http.MethodPost, "/api/v1/book", Input{Title: "The Go Programming Language", Author: "Alan Donovan"})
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

	resp, _ = doRequest(t, app, http.MethodPost, "/api/v1/book", Input{Title: "Clean Code", Author: "Robert Martin"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("second create status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}

	_, body = doRequest(t, app, http.MethodGet, "/api/v1/book", nil)
	var list listResponse
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 2 || list.Data[1].ID != 2 || list.Meta.Total != 2 || list.Meta.TotalPages != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
}

func TestNewBookValidation(t *testing.T) {
	app, _ := newTestApp(t)

	cases := []struct {
		name     string
		body     any
		wantCode string
	}{
		{"missing title", Input{Author: "Someone"}, httpapi.CodeValidationError},
		{"blank title", Input{Title: "   ", Author: "Someone"}, httpapi.CodeValidationError},
		{"missing author", Input{Title: "Some Book"}, httpapi.CodeValidationError},
		{"malformed json", `{"title": `, httpapi.CodeInvalidRequest},
		{"wrong field type", `{"title": 123, "author": "Someone"}`, httpapi.CodeInvalidRequest},
		{"title too long", Input{Title: strings.Repeat("a", MaxTitleLength+1), Author: "Someone"}, httpapi.CodeValidationError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := doRequest(t, app, http.MethodPost, "/api/v1/book", tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, http.StatusBadRequest, body)
			}
			var errResp httpapi.ErrorResponse
			if err := json.Unmarshal([]byte(body), &errResp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if errResp.Code != tc.wantCode || errResp.Error == "" {
				t.Fatalf("error response = %+v, want code %q and non-empty message", errResp, tc.wantCode)
			}
		})
	}
}

func TestGetBookErrors(t *testing.T) {
	app, _ := newTestApp(t)

	cases := []struct {
		path string
		want int
	}{
		{"/api/v1/book/999", http.StatusNotFound},
		{"/api/v1/book/abc", http.StatusBadRequest},
		{"/api/v1/book/0", http.StatusBadRequest},
		{"/api/v1/book/-1", http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			resp, _ := doRequest(t, app, http.MethodGet, tc.path, nil)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestUpdateBook(t *testing.T) {
	app, _ := newTestApp(t)

	doRequest(t, app, http.MethodPost, "/api/v1/book", Input{Title: "Old", Author: "Author"})

	resp, body := doRequest(t, app, http.MethodPut, "/api/v1/book/1", Input{Title: "New", Author: "New Author"})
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

	resp, _ = doRequest(t, app, http.MethodPut, "/api/v1/book/999", Input{Title: "X", Author: "Y"})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("update missing status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	resp, _ = doRequest(t, app, http.MethodPut, "/api/v1/book/1", Input{Title: ""})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update invalid status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteBook(t *testing.T) {
	app, _ := newTestApp(t)

	doRequest(t, app, http.MethodPost, "/api/v1/book", Input{Title: "Title", Author: "Author"})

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

func TestListBooksPaginationAndSearch(t *testing.T) {
	app, repo := newTestApp(t)
	seedBooks(t, repo, 15)

	resp, body := doRequest(t, app, http.MethodGet, "/api/v1/book?page=1&per_page=5", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, http.StatusOK, body)
	}
	var list listResponse
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	wantMeta := paginationMeta{Page: 1, PerPage: 5, Total: 15, TotalPages: 3}
	if len(list.Data) != 5 || list.Meta != wantMeta {
		t.Fatalf("page 1 = data len %d, meta %+v, want len 5, meta %+v", len(list.Data), list.Meta, wantMeta)
	}

	_, body = doRequest(t, app, http.MethodGet, "/api/v1/book?page=3&per_page=5", nil)
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode page 3: %v", err)
	}
	if len(list.Data) != 5 || list.Data[0].ID != 11 {
		t.Fatalf("page 3 = len %d, first %+v", len(list.Data), list.Data)
	}

	_, body = doRequest(t, app, http.MethodGet, "/api/v1/book?search=book+15", nil)
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].Title != "Book 15" || list.Meta.Total != 1 {
		t.Fatalf("search result = %+v", list)
	}

	invalidQueries := []string{
		"page=0",
		"page=abc",
		"per_page=0",
		"per_page=101",
		"search=" + strings.Repeat("a", maxSearchLen+1),
	}
	for _, query := range invalidQueries {
		t.Run(query, func(t *testing.T) {
			resp, body := doRequest(t, app, http.MethodGet, "/api/v1/book?"+query, nil)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, http.StatusBadRequest, body)
			}
		})
	}
}

type failingRepository struct {
	Repository
}

func (failingRepository) List(context.Context, ListParams) ([]Book, int, error) {
	return nil, 0, errors.New("database exploded")
}

func TestInternalErrorIsNotLeaked(t *testing.T) {
	app := fiber.New()
	handler := NewHandler(failingRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	app.Get("/api/v1/book", handler.GetBooks)

	resp, body := doRequest(t, app, http.MethodGet, "/api/v1/book", nil)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusInternalServerError)
	}
	var errResp httpapi.ErrorResponse
	if err := json.Unmarshal([]byte(body), &errResp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if errResp.Error != "internal server error" || errResp.Code != httpapi.CodeInternalError {
		t.Fatalf("error response = %+v, want generic internal error", errResp)
	}
	if strings.Contains(body, "exploded") {
		t.Fatalf("body leaked internal error: %q", body)
	}
}
