package server

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/denzord/go-fiber-api/internal/auth"
	"github.com/denzord/go-fiber-api/internal/book"
	"github.com/denzord/go-fiber-api/internal/httpapi"
	"github.com/denzord/go-fiber-api/internal/metrics"
	"github.com/denzord/go-fiber-api/internal/telemetry"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"go.opentelemetry.io/otel/trace"
)

const (
	healthCheckTimeout  = 2 * time.Second
	readTimeout         = 5 * time.Second
	writeTimeout        = 10 * time.Second
	idleTimeout         = 60 * time.Second
	bodyLimit           = 1 << 20 // 1 MiB
	defaultRateLimitMax = 100
	defaultRateWindow   = time.Minute
)

// Options configures the HTTP server.
type Options struct {
	DB              *sql.DB
	AllowedOrigins  []string
	Logger          *slog.Logger
	Auth            *auth.Authenticator
	RateLimitMax    int
	RateLimitWindow time.Duration
}

// New builds the Fiber application with middleware, routes, and consistent error handling.
func New(opts Options) (*fiber.App, error) {
	if opts.DB == nil {
		return nil, errors.New("database is required")
	}
	if opts.Auth == nil {
		return nil, errors.New("authenticator is required")
	}
	if len(opts.AllowedOrigins) == 0 {
		return nil, errors.New("at least one allowed origin is required")
	}

	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}

	rateLimitMax := opts.RateLimitMax
	if rateLimitMax <= 0 {
		rateLimitMax = defaultRateLimitMax
	}
	rateLimitWindow := opts.RateLimitWindow
	if rateLimitWindow <= 0 {
		rateLimitWindow = defaultRateWindow
	}

	appMetrics := metrics.New()

	app := fiber.New(fiber.Config{
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
		BodyLimit:    bodyLimit,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			status := fiber.StatusInternalServerError
			message := "internal server error"
			var fiberErr *fiber.Error
			if errors.As(err, &fiberErr) {
				status = fiberErr.Code
				message = fiberErr.Message
			}
			if status >= fiber.StatusInternalServerError {
				log.Error("request failed",
					"request_id", httpapi.RequestID(c),
					"method", c.Method(),
					"path", c.Path(),
					"error", err,
				)
			}
			return httpapi.WriteError(c, status, httpapi.CodeForStatus(status), message)
		},
	})

	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(accessLogMiddleware(log))
	app.Use(telemetry.Middleware())
	app.Use(appMetrics.Middleware())
	app.Use(helmet.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: strings.Join(opts.AllowedOrigins, ","),
		AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
		AllowHeaders: "Content-Type,Accept,Authorization,X-Request-ID",
		MaxAge:       86400,
	}))
	app.Use(limiter.New(limiter.Config{
		Max:        rateLimitMax,
		Expiration: rateLimitWindow,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		Next: func(c *fiber.Ctx) bool {
			switch c.Path() {
			case "/", "/healthz", "/livez", "/readyz":
				return true
			}
			return false
		},
		LimitReached: func(c *fiber.Ctx) error {
			return httpapi.WriteError(c, fiber.StatusTooManyRequests, httpapi.CodeRateLimited, "rate limit exceeded")
		},
	}))

	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("Hello, World!")
	})
	app.Get("/livez", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})
	readiness := readinessHandler(opts.DB)
	app.Get("/healthz", readiness)
	app.Get("/readyz", readiness)

	app.Use(opts.Auth.Middleware())

	app.Get("/metrics", auth.Require(auth.PermissionRead), appMetrics.Handler())

	repo := book.NewRepository(opts.DB)
	bookHandler := book.NewHandler(repo, log)
	app.Get("/api/v1/book", auth.Require(auth.PermissionRead), bookHandler.GetBooks)
	app.Get("/api/v1/book/:id", auth.Require(auth.PermissionRead), bookHandler.GetBook)
	app.Post("/api/v1/book", auth.Require(auth.PermissionWrite), bookHandler.NewBook)
	app.Put("/api/v1/book/:id", auth.Require(auth.PermissionWrite), bookHandler.UpdateBook)
	app.Delete("/api/v1/book/:id", auth.Require(auth.PermissionDelete), bookHandler.DeleteBook)

	app.Use(func(c *fiber.Ctx) error {
		return httpapi.WriteError(c, fiber.StatusNotFound, httpapi.CodeRouteNotFound, "route not found")
	})

	return app, nil
}

func readinessHandler(db *sql.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), healthCheckTimeout)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			return httpapi.WriteError(c, fiber.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, "database unavailable")
		}
		return c.JSON(fiber.Map{"status": "ok"})
	}
}

func accessLogMiddleware(log *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()

		status := c.Response().StatusCode()
		if err != nil {
			var fiberErr *fiber.Error
			if errors.As(err, &fiberErr) {
				status = fiberErr.Code
			} else {
				status = fiber.StatusInternalServerError
			}
		}

		attrs := []any{
			"request_id", httpapi.RequestID(c),
			"method", c.Method(),
			"path", c.Path(),
			"status", status,
			"duration_ms", float64(time.Since(start).Microseconds()) / 1000,
			"ip", c.IP(),
		}
		if spanCtx := trace.SpanFromContext(c.UserContext()).SpanContext(); spanCtx.IsValid() {
			attrs = append(attrs,
				"trace_id", spanCtx.TraceID().String(),
				"span_id", spanCtx.SpanID().String(),
			)
		}

		if status >= fiber.StatusInternalServerError {
			attrs = append(attrs, "error", err)
			log.Error("http request", attrs...)
		} else {
			log.Info("http request", attrs...)
		}
		return err
	}
}
