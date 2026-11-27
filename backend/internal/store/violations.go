package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/models"
)

// ViolationFilter narrows ListViolations. Zero values mean "no filter".
type ViolationFilter struct {
	VehicleID  string
	GeofenceID string
	StartDate  *time.Time
	EndDate    *time.Time
	Limit      int
	Offset     int
}

// ListViolations returns historical entry and exit events, newest first,
// along with the total number of rows matching the filter before the limit
// was applied.
//
// The count comes from a window function rather than a second query, so the
// page and its total are read in one pass and cannot disagree.
func (s *Store) ListViolations(ctx context.Context, f ViolationFilter) ([]models.Violation, int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT vi.id, vi.vehicle_id, v.vehicle_number, vi.geofence_id, g.name,
		       vi.event_type, vi.latitude, vi.longitude, vi.occurred_at,
		       COUNT(*) OVER () AS total_count
		FROM violations vi
		JOIN vehicles v  ON v.id = vi.vehicle_id
		JOIN geofences g ON g.id = vi.geofence_id
		WHERE ($1 = '' OR vi.vehicle_id = $1)
		  AND ($2 = '' OR vi.geofence_id = $2)
		  AND ($3::timestamptz IS NULL OR vi.occurred_at >= $3)
		  AND ($4::timestamptz IS NULL OR vi.occurred_at <= $4)
		ORDER BY vi.occurred_at DESC, vi.id
		LIMIT $5 OFFSET $6`,
		f.VehicleID, f.GeofenceID, f.StartDate, f.EndDate, f.Limit, f.Offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("querying violations: %w", err)
	}
	defer rows.Close()

	out := make([]models.Violation, 0, 64)
	total := 0
	for rows.Next() {
		var v models.Violation
		if err := rows.Scan(&v.ID, &v.VehicleID, &v.VehicleNumber, &v.GeofenceID,
			&v.GeofenceName, &v.EventType, &v.Latitude, &v.Longitude,
			&v.Timestamp, &total); err != nil {
			return nil, 0, fmt.Errorf("scanning violation: %w", err)
		}
		v.Timestamp = utc(v.Timestamp)
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	// COUNT(*) OVER () yields no row when the page is empty, so fall back to
	// a plain count rather than reporting a total of zero on, say, page 9.
	if len(out) == 0 && f.Offset > 0 {
		if err := s.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM violations vi
			WHERE ($1 = '' OR vi.vehicle_id = $1)
			  AND ($2 = '' OR vi.geofence_id = $2)
			  AND ($3::timestamptz IS NULL OR vi.occurred_at >= $3)
			  AND ($4::timestamptz IS NULL OR vi.occurred_at <= $4)`,
			f.VehicleID, f.GeofenceID, f.StartDate, f.EndDate,
		).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("counting violations: %w", err)
		}
	}

	return out, total, nil
}

// RecentAlerts returns the most recently delivered alert payloads, so a
// client that connects mid-session can backfill its feed.
func (s *Store) RecentAlerts(ctx context.Context, limit int) ([]models.AlertEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT payload FROM alert_events
		ORDER BY created_at DESC, id
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("querying recent alerts: %w", err)
	}
	defer rows.Close()

	out := make([]models.AlertEvent, 0, limit)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("scanning alert payload: %w", err)
		}
		var e models.AlertEvent
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, fmt.Errorf("decoding alert payload: %w", err)
		}
		out = append(out, e)
	}

	return out, rows.Err()
}
