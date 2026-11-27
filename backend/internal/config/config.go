// Package config reads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every knob the server reads at boot.
type Config struct {
	Port           string
	DatabaseURL    string
	AllowedOrigins []string
	// APIKey is required unless AllowAnonymous is set. Empty here means the
	// operator explicitly chose to run the API open.
	APIKey string
	// AllowAnonymous records that running without authentication was a
	// deliberate choice rather than an omission.
	AllowAnonymous  bool
	LocationRPM     int // per-vehicle rate limit for POST /vehicles/location
	ShutdownTimeout time.Duration
}

// Load builds a Config from the environment, applying defaults that let the
// service boot inside docker-compose with no extra wiring.
func Load() (Config, error) {
	cfg := Config{
		Port:            env("PORT", "8080"),
		DatabaseURL:     env("DATABASE_URL", ""),
		APIKey:          env("API_KEY", ""),
		ShutdownTimeout: 15 * time.Second,
	}

	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("DATABASE_URL is required")
	}

	// Fail closed. An unset API_KEY used to disable authentication silently,
	// which meant a deployment that simply forgot to set it served driver
	// names, phone numbers and live positions to anyone who asked. Running
	// open is still supported — a reviewer cloning this repo should not need
	// credentials — but it now has to be said out loud.
	cfg.AllowAnonymous = env("ALLOW_UNAUTHENTICATED", "") == "true"
	if cfg.APIKey == "" && !cfg.AllowAnonymous {
		return cfg, fmt.Errorf(
			"API_KEY is required: set it, or set ALLOW_UNAUTHENTICATED=true to serve this API " +
				"without authentication on purpose")
	}

	rpm, err := strconv.Atoi(env("LOCATION_RATE_LIMIT_PER_MINUTE", "120"))
	if err != nil || rpm < 0 {
		return cfg, fmt.Errorf("LOCATION_RATE_LIMIT_PER_MINUTE must be a non-negative integer")
	}
	cfg.LocationRPM = rpm

	for _, origin := range strings.Split(env("CORS_ALLOWED_ORIGINS", "*"), ",") {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, trimmed)
		}
	}

	return cfg, nil
}

// AllowsOrigin reports whether cross-origin requests from origin are permitted.
func (c Config) AllowsOrigin(origin string) bool {
	for _, allowed := range c.AllowedOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
