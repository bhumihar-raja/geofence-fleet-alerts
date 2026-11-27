// Command server runs the geofencing and vehicle tracking API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/api"
	"github.com/abhijeet/geofence-alerts/internal/config"
	"github.com/abhijeet/geofence-alerts/internal/realtime"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Signals cancel this context, which unwinds the whole process.
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		return err
	}

	if os.Getenv("SEED_DEMO_DATA") == "true" {
		if err := st.SeedDemoData(ctx); err != nil {
			// Seeding is a convenience for demos; never block boot on it.
			slog.Error("seeding demo data", "error", err)
		}
	}

	hubDone := make(chan struct{})
	hub := realtime.NewHub()
	go hub.Run(hubDone)

	srv := api.NewServer(cfg, st, hub)

	httpServer := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: srv.Handler(),
		// No WriteTimeout: it would cut long-lived WebSocket connections.
		// The hub enforces its own per-frame deadlines instead.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if cfg.AllowAnonymous {
		slog.Warn("serving without authentication",
			"reason", "ALLOW_UNAUTHENTICATED=true",
			"effect", "every endpoint except /health is reachable by anyone, "+
				"including driver names, phone numbers and live positions")
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", cfg.Port,
			"auth", cfg.APIKey != "",
			"location_rate_limit_per_minute", cfg.LocationRPM)

		if err := httpServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
	close(hubDone)
	_ = srv.Shutdown(shutdownCtx)

	slog.Info("stopped")
	return nil
}
