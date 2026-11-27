// Package store owns every database access path in the service.
//
// All geospatial work happens in PostGIS rather than in Go: containment is a
// GiST index lookup, which keeps a location update at a handful of
// milliseconds whether there are ten geofences or ten thousand.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Sentinel errors the API layer maps onto HTTP status codes.
var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("already exists")
	ErrConflict  = errors.New("conflicting state")
)

// Store is a handle on the PostGIS-backed database.
type Store struct {
	pool *pgxpool.Pool
}

// New opens a connection pool and waits for the database to accept queries.
// docker-compose starts Postgres and the API together, so the first few
// attempts routinely fail while PostGIS initialises.
func New(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parsing DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 16
	cfg.MaxConnLifetime = time.Hour
	cfg.HealthCheckPeriod = 30 * time.Second

	// Keep the session in UTC so anything evaluated server-side (now(),
	// date_trunc, range comparisons) is unambiguous. Note this does not
	// affect what pgx hands back to Go: it decodes timestamptz into the
	// process's local zone, so values are normalised with utc() at each
	// scan site before they reach the API.
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	const attempts = 30
	for attempt := 1; ; attempt++ {
		err = pool.Ping(ctx)
		if err == nil {
			break
		}
		if attempt == attempts {
			pool.Close()
			return nil, fmt.Errorf("database unreachable after %d attempts: %w", attempts, err)
		}
		slog.Info("waiting for database", "attempt", attempt, "error", err)

		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}

	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping reports whether the database is reachable, for the health endpoint.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Migrate applies the embedded schema. Every statement is idempotent, so this
// is safe to run on each boot and on every replica.
func (s *Store) Migrate(ctx context.Context) error {
	entries, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("listing migrations: %w", err)
	}
	sort.Strings(entries)

	for _, name := range entries {
		body, err := migrationFS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("reading %s: %w", name, err)
		}
		if _, err := s.pool.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("applying %s: %w", name, err)
		}
		slog.Info("migration applied", "file", name)
	}
	return nil
}

// utc normalises a timestamp read from Postgres.
//
// pgx decodes timestamptz into the process's local time zone, so a server
// running in, say, IST would otherwise render stored instants as
// "2026-01-15T16:10:00+05:30". The API contract is "2026-01-15T10:40:00Z":
// the same instant, but the shape clients are promised.
func utc(t time.Time) time.Time { return t.UTC() }

// isUniqueViolation reports whether err is a Postgres unique-constraint error.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// isForeignKeyViolation reports whether err is a Postgres FK error, which in
// this schema always means the referenced vehicle or geofence does not exist.
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
