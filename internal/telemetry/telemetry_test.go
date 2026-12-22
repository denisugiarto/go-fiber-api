package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestSetupWithoutEndpoint(t *testing.T) {
	shutdown, err := Setup(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown() error = %v", err)
	}
}

func TestSetupInvalidEndpoint(t *testing.T) {
	if _, err := Setup(context.Background(), Options{Endpoint: "://invalid"}); err == nil {
		t.Fatal("Setup() error = nil, want error")
	}
}

func TestMiddlewarePassesThrough(t *testing.T) {
	app := fiber.New()
	app.Use(Middleware())
	app.Get("/trace", func(c *fiber.Ctx) error {
		if TraceID(c.UserContext()) != "" || SpanID(c.UserContext()) != "" {
			t.Error("expected noop trace context by default")
		}
		return c.SendStatus(fiber.StatusNoContent)
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/trace", nil))
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 204, body = %s", resp.StatusCode, body)
	}
}
