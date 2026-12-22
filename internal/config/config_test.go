package config

import (
	"reflect"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("CORS_ALLOW_ORIGINS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "3000" {
		t.Errorf("Port = %q, want %q", cfg.Port, "3000")
	}
	if cfg.DatabaseDSN == "" {
		t.Error("DatabaseDSN is empty")
	}
	if want := []string{"*"}; !reflect.DeepEqual(cfg.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, want)
	}
}

func TestLoadCustomValues(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("DATABASE_DSN", "file:test.db")
	t.Setenv("CORS_ALLOW_ORIGINS", " https://app.example.com , https://admin.example.com ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want %q", cfg.Port, "8080")
	}
	if cfg.DatabaseDSN != "file:test.db" {
		t.Errorf("DatabaseDSN = %q, want %q", cfg.DatabaseDSN, "file:test.db")
	}
	want := []string{"https://app.example.com", "https://admin.example.com"}
	if !reflect.DeepEqual(cfg.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, want)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	cases := []struct {
		name    string
		port    string
		origins string
	}{
		{name: "non numeric port", port: "abc", origins: "*"},
		{name: "port out of range", port: "70000", origins: "*"},
		{name: "zero port", port: "0", origins: "*"},
		{name: "empty origins", port: "3000", origins: " , "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PORT", tc.port)
			t.Setenv("CORS_ALLOW_ORIGINS", tc.origins)

			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}
