package config

import (
	"reflect"
	"testing"
	"time"
)

func setBaseEnv(t *testing.T) {
	t.Helper()

	t.Setenv("APP_ENV", "")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("CORS_ALLOW_ORIGINS", "")
	t.Setenv("API_KEYS", "admin-token:admin")
	t.Setenv("RATE_LIMIT_MAX", "")
	t.Setenv("RATE_LIMIT_WINDOW_SECONDS", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
}

func TestLoadDefaults(t *testing.T) {
	setBaseEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != AppEnvDevelopment {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, AppEnvDevelopment)
	}
	if cfg.Port != "3000" {
		t.Errorf("Port = %q, want %q", cfg.Port, "3000")
	}
	if cfg.DatabaseDSN != DefaultDatabaseDSN {
		t.Errorf("DatabaseDSN = %q, want %q", cfg.DatabaseDSN, DefaultDatabaseDSN)
	}
	if want := []string{"*"}; !reflect.DeepEqual(cfg.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, want)
	}
	if cfg.APIKeys != "admin-token:admin" {
		t.Errorf("APIKeys = %q, want admin-token:admin", cfg.APIKeys)
	}
	if cfg.RateLimitMax != 100 {
		t.Errorf("RateLimitMax = %d, want 100", cfg.RateLimitMax)
	}
	if cfg.RateLimitWindow != time.Minute {
		t.Errorf("RateLimitWindow = %v, want 1m", cfg.RateLimitWindow)
	}
	if cfg.ServiceName != "go-fiber-api" {
		t.Errorf("ServiceName = %q, want go-fiber-api", cfg.ServiceName)
	}
	if cfg.OTLPEndpoint != "" {
		t.Errorf("OTLPEndpoint = %q, want empty", cfg.OTLPEndpoint)
	}
}

func TestLoadCustomValues(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("APP_ENV", AppEnvProduction)
	t.Setenv("PORT", "8080")
	t.Setenv("DATABASE_DSN", "file:test.db")
	t.Setenv("CORS_ALLOW_ORIGINS", " https://app.example.com , https://admin.example.com ")
	t.Setenv("API_KEYS", "reader:reader,admin:admin")
	t.Setenv("RATE_LIMIT_MAX", "50")
	t.Setenv("RATE_LIMIT_WINDOW_SECONDS", "30")
	t.Setenv("OTEL_SERVICE_NAME", "books-api")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector:4318/v1/traces")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != AppEnvProduction || cfg.Port != "8080" || cfg.DatabaseDSN != "file:test.db" {
		t.Errorf("unexpected basic config: %+v", cfg)
	}
	wantOrigins := []string{"https://app.example.com", "https://admin.example.com"}
	if !reflect.DeepEqual(cfg.CORSAllowedOrigins, wantOrigins) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
	if cfg.APIKeys != "reader:reader,admin:admin" {
		t.Errorf("APIKeys = %q", cfg.APIKeys)
	}
	if cfg.RateLimitMax != 50 || cfg.RateLimitWindow != 30*time.Second {
		t.Errorf("rate limit = %d/%v, want 50/30s", cfg.RateLimitMax, cfg.RateLimitWindow)
	}
	if cfg.ServiceName != "books-api" || cfg.OTLPEndpoint != "http://collector:4318/v1/traces" {
		t.Errorf("telemetry config = %q %q", cfg.ServiceName, cfg.OTLPEndpoint)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{name: "invalid app env", env: map[string]string{"APP_ENV": "staging"}},
		{name: "non numeric port", env: map[string]string{"PORT": "abc"}},
		{name: "port out of range", env: map[string]string{"PORT": "70000"}},
		{name: "missing api keys", env: map[string]string{"API_KEYS": ""}},
		{name: "wildcard cors in production", env: map[string]string{"APP_ENV": AppEnvProduction, "CORS_ALLOW_ORIGINS": "*"}},
		{name: "empty origins", env: map[string]string{"CORS_ALLOW_ORIGINS": " , "}},
		{name: "zero rate limit", env: map[string]string{"RATE_LIMIT_MAX": "0"}},
		{name: "invalid rate window", env: map[string]string{"RATE_LIMIT_WINDOW_SECONDS": "abc"}},
		{name: "invalid otel endpoint", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "ftp://collector"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}
