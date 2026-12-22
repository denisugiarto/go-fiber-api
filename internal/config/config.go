package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPort             = "3000"
	defaultDatabaseDSN      = "file:books.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	defaultCORSAllowOrigins = "*"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	DatabaseDSN        string
	CORSAllowedOrigins []string
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		Port:        getEnv("PORT", defaultPort),
		DatabaseDSN: getEnv("DATABASE_DSN", defaultDatabaseDSN),
	}

	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q: must be a number between 1 and 65535", cfg.Port)
	}

	rawOrigins := getEnv("CORS_ALLOW_ORIGINS", defaultCORSAllowOrigins)
	for _, origin := range strings.Split(rawOrigins, ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, origin)
		}
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		return Config{}, fmt.Errorf("CORS_ALLOW_ORIGINS must contain at least one origin")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
