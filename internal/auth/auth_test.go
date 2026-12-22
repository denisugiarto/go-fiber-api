package auth

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestNewValidation(t *testing.T) {
	valid, err := New("reader-token:reader, writer-token:writer, admin-token:admin")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if len(valid.keys) != 3 {
		t.Fatalf("keys len = %d, want 3", len(valid.keys))
	}

	cases := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "missing role", raw: "token-only"},
		{name: "empty token", raw: ":admin"},
		{name: "empty role", raw: "token:"},
		{name: "unknown role", raw: "token:superuser"},
		{name: "duplicate token", raw: "dup:admin,dup:reader"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.raw); err == nil {
				t.Fatalf("New(%q) error = nil, want error", tc.raw)
			}
		})
	}
}

func TestRoleAllows(t *testing.T) {
	cases := []struct {
		role Role
		perm Permission
		want bool
	}{
		{RoleReader, PermissionRead, true},
		{RoleReader, PermissionWrite, false},
		{RoleReader, PermissionDelete, false},
		{RoleWriter, PermissionRead, true},
		{RoleWriter, PermissionWrite, true},
		{RoleWriter, PermissionDelete, false},
		{RoleAdmin, PermissionRead, true},
		{RoleAdmin, PermissionWrite, true},
		{RoleAdmin, PermissionDelete, true},
		{Role("unknown"), PermissionRead, false},
	}

	for _, tc := range cases {
		if got := tc.role.Allows(tc.perm); got != tc.want {
			t.Errorf("%s.Allows(%s) = %v, want %v", tc.role, tc.perm, got, tc.want)
		}
	}
}

func newAuthTestApp(t *testing.T) *fiber.App {
	t.Helper()

	authenticator, err := New("reader-token:reader,writer-token:writer,admin-token:admin")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}})
	app.Use(authenticator.Middleware())
	app.Get("/read", Require(PermissionRead), func(c *fiber.Ctx) error {
		role, _ := RoleFromContext(c)
		return c.SendString(string(role))
	})
	app.Post("/write", Require(PermissionWrite), func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })
	app.Delete("/delete", Require(PermissionDelete), func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })
	return app
}

func performAuthRequest(t *testing.T, app *fiber.App, method, path, token string) (*http.Response, string) {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set(fiber.HeaderAuthorization, "Bearer "+token)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(body)
}

func TestAuthenticatorMiddleware(t *testing.T) {
	app := newAuthTestApp(t)

	resp, _ := performAuthRequest(t, app, http.MethodGet, "/read", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get(fiber.HeaderWWWAuthenticate); got != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
	}

	resp, _ = performAuthRequest(t, app, http.MethodGet, "/read", "wrong-token")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d, want 401", resp.StatusCode)
	}

	resp, body := performAuthRequest(t, app, http.MethodGet, "/read", "reader-token")
	if resp.StatusCode != http.StatusOK || body != string(RoleReader) {
		t.Fatalf("reader /read = %d %q, want 200 %q", resp.StatusCode, body, RoleReader)
	}
}

func TestRequirePermissions(t *testing.T) {
	app := newAuthTestApp(t)

	cases := []struct {
		name   string
		method string
		path   string
		token  string
		want   int
	}{
		{"reader can read", http.MethodGet, "/read", "reader-token", http.StatusOK},
		{"reader cannot write", http.MethodPost, "/write", "reader-token", http.StatusForbidden},
		{"writer can write", http.MethodPost, "/write", "writer-token", http.StatusNoContent},
		{"writer cannot delete", http.MethodDelete, "/delete", "writer-token", http.StatusForbidden},
		{"admin can delete", http.MethodDelete, "/delete", "admin-token", http.StatusNoContent},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, _ := performAuthRequest(t, app, tc.method, tc.path, tc.token)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}
