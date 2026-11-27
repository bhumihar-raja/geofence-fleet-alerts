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
	Port            string
	DatabaseURL     string
	AllowedOrigins  []string
	APIKey          string // when empty, authentication is disabled
	LocationRPM     int    // per-vehicle rate limit for POST /vehicles/location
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
