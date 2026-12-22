package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// AppEnv values.
const (
	AppEnvDevelopment = "development"
	AppEnvProduction  = "production"
)

// DefaultDatabaseDSN is the default SQLite DSN used when DATABASE_DSN is unset.
const DefaultDatabaseDSN = "file:books.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

const (
	defaultPort                   = "3000"
	defaultCORSAllowOrigins       = "*"
	defaultRateLimitMax           = 100
	defaultRateLimitWindowSeconds = 60
	defaultOTELServiceName        = "go-fiber-api"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	AppEnv             string
	Port               string
	DatabaseDSN        string
	CORSAllowedOrigins []string
	APIKeys            string
	RateLimitMax       int
	RateLimitWindow    time.Duration
	ServiceName        string
	OTLPEndpoint       string
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:       getEnv("APP_ENV", AppEnvDevelopment),
		Port:         getEnv("PORT", defaultPort),
		DatabaseDSN:  getEnv("DATABASE_DSN", DefaultDatabaseDSN),
		APIKeys:      getEnv("API_KEYS", ""),
		ServiceName:  getEnv("OTEL_SERVICE_NAME", defaultOTELServiceName),
		OTLPEndpoint: getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
	}

	if cfg.AppEnv != AppEnvDevelopment && cfg.AppEnv != AppEnvProduction {
		return Config{}, fmt.Errorf("invalid APP_ENV %q: must be %q or %q", cfg.AppEnv, AppEnvDevelopment, AppEnvProduction)
	}

	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q: must be a number between 1 and 65535", cfg.Port)
	}

	if cfg.APIKeys == "" {
		return Config{}, fmt.Errorf("API_KEYS is required (format: token:role,token:role)")
	}

	rawOrigins := getEnv("CORS_ALLOW_ORIGINS", defaultCORSAllowOrigins)
	for _, origin := range strings.Split(rawOrigins, ",") {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		if cfg.AppEnv == AppEnvProduction && origin == "*" {
			return Config{}, fmt.Errorf("CORS_ALLOW_ORIGINS must not contain '*' in production")
		}
		cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, origin)
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		return Config{}, fmt.Errorf("CORS_ALLOW_ORIGINS must contain at least one origin")
	}

	limitMax, err := strconv.Atoi(getEnv("RATE_LIMIT_MAX", strconv.Itoa(defaultRateLimitMax)))
	if err != nil || limitMax < 1 {
		return Config{}, fmt.Errorf("invalid RATE_LIMIT_MAX: must be a positive integer")
	}
	cfg.RateLimitMax = limitMax

	limitWindowSeconds, err := strconv.Atoi(getEnv("RATE_LIMIT_WINDOW_SECONDS", strconv.Itoa(defaultRateLimitWindowSeconds)))
	if err != nil || limitWindowSeconds < 1 {
		return Config{}, fmt.Errorf("invalid RATE_LIMIT_WINDOW_SECONDS: must be a positive integer")
	}
	cfg.RateLimitWindow = time.Duration(limitWindowSeconds) * time.Second

	if cfg.OTLPEndpoint != "" {
		parsed, err := url.Parse(cfg.OTLPEndpoint)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return Config{}, fmt.Errorf("invalid OTEL_EXPORTER_OTLP_ENDPOINT %q: must be an http(s) URL", cfg.OTLPEndpoint)
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
