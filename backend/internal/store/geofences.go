package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/abhijeet/geofence-alerts/internal/geo"
	"github.com/abhijeet/geofence-alerts/internal/ids"
	"github.com/abhijeet/geofence-alerts/internal/models"
)

// NewGeofence is the input to CreateGeofence.
type NewGeofence struct {
	Name        string
	Description string
	Category    string
	Ring        geo.Ring
}

// CreateGeofence stores a polygon and returns its generated id and status.
//
// The ring is validated for shape by the geo package before it gets here;
// this additionally asks PostGIS whether the polygon is topologically valid,
// which catches self-intersecting ("bow tie") rings that pass the simpler
// checks but would make containment tests meaningless.
func (s *Store) CreateGeofence(ctx context.Context, in NewGeofence) (id, status string, err error) {
	wkt := in.Ring.ToWKT()

	var valid bool
	var reason string
	err = s.pool.QueryRow(ctx,
		`SELECT ST_IsValid(g), ST_IsValidReason(g) FROM ST_GeomFromText($1, 4326) AS g`,
		wkt,
	).Scan(&valid, &reason)
	if err != nil {
		return "", "", fmt.Errorf("checking polygon validity: %w", err)
	}
	if !valid {
		return "", "", &geo.ValidationError{Problems: []string{
			"the polygon is not topologically valid (" + reason + "); edges must not cross",
		}}
	}

	id = ids.New(ids.Geofence)
	err = s.pool.QueryRow(ctx, `
		INSERT INTO geofences (id, name, description, category, geom)
		VALUES ($1, $2, $3, $4, ST_GeogFromText('SRID=4326;' || $5))
		RETURNING status`,
		id, in.Name, in.Description, in.Category, wkt,
	).Scan(&status)
	if err != nil {
		return "", "", fmt.Errorf("inserting geofence: %w", err)
	}

	return id, status, nil
}

// GeofenceFilter narrows ListGeofences.
type GeofenceFilter struct {
	Category string
	Limit    int
	Offset   int
}

// ListGeofences returns stored geofences, newest first.
func (s *Store) ListGeofences(ctx context.Context, f GeofenceFilter) ([]models.Geofence, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, category,
		       ST_AsGeoJSON(geom::geometry) AS shape,
		       created_at
		FROM geofences
		WHERE ($1 = '' OR category = $1)
		ORDER BY created_at DESC, id
		LIMIT $2 OFFSET $3`,
		f.Category, f.Limit, f.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("querying geofences: %w", err)
	}
	defer rows.Close()

	out := make([]models.Geofence, 0, 16)
	for rows.Next() {
		var g models.Geofence
		var shape string
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.Category, &shape, &g.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning geofence: %w", err)
		}

		g.CreatedAt = utc(g.CreatedAt)

		g.Coordinates, err = ringFromGeoJSON(shape)
		if err != nil {
			return nil, fmt.Errorf("decoding geofence %s: %w", g.ID, err)
		}
		out = append(out, g)
	}

	return out, rows.Err()
}

// GeofenceExists reports whether the id refers to a stored geofence.
func (s *Store) GeofenceExists(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM geofences WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking geofence %s: %w", id, err)
	}
	return exists, nil
}

// ringFromGeoJSON converts the PostGIS GeoJSON representation back to the
// [latitude, longitude] pairs the API speaks. Only the outer ring is used:
// the API does not accept holes, so there is never more than one.
func ringFromGeoJSON(raw string) ([][]float64, error) {
	var shape struct {
		Coordinates [][][]float64 `json:"coordinates"`
	}
	if err := json.Unmarshal([]byte(raw), &shape); err != nil {
		return nil, fmt.Errorf("parsing GeoJSON: %w", err)
	}
	if len(shape.Coordinates) == 0 {
		return nil, fmt.Errorf("GeoJSON polygon has no rings")
	}

	outer := shape.Coordinates[0]
	out := make([][]float64, 0, len(outer))
	for _, pair := range outer {
		if len(pair) < 2 {
			return nil, fmt.Errorf("GeoJSON position has %d values, want 2", len(pair))
		}
		// GeoJSON is [longitude, latitude]; the API is [latitude, longitude].
		out = append(out, []float64{pair[1], pair[0]})
	}
	return out, nil
}
