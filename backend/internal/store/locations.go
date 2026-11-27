package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/ids"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/jackc/pgx/v5"
)

// LocationUpdate is the input to RecordLocation.
type LocationUpdate struct {
	VehicleID string
	Latitude  float64
	Longitude float64
	Timestamp time.Time
}

// LocationResult is what the caller needs to answer the request and to push
// notifications once the transaction has committed.
type LocationResult struct {
	Current []models.GeofenceMembership
	Alerts  []models.AlertEvent
}

// zone is a geofence a vehicle is inside at a point in time.
type zone struct {
	id       string
	name     string
	category string
}

// RecordLocation stores a position, works out which geofences the vehicle
// entered or left since its previous fix, records those transitions, and
// builds the alert payloads for the rules that were listening.
//
// Everything runs in one transaction that starts by locking the vehicle row.
// Two updates for the same vehicle therefore serialise, which is what stops a
// burst of fixes from racing and producing a duplicate or missing entry
// event. Updates for different vehicles do not contend.
//
// The returned alerts are not delivered here. The caller sends them after the
// commit so that notification fan-out never holds the HTTP response open.
func (s *Store) RecordLocation(ctx context.Context, in LocationUpdate) (LocationResult, error) {
	var result LocationResult

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once committed

	// Lock the vehicle for the life of the transaction, and read the fields
	// the alert payload needs while we are here.
	var vehicleNumber, driverName string
	err = tx.QueryRow(ctx,
		`SELECT vehicle_number, driver_name FROM vehicles WHERE id = $1 FOR UPDATE`,
		in.VehicleID,
	).Scan(&vehicleNumber, &driverName)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return result, fmt.Errorf("vehicle %s: %w", in.VehicleID, ErrNotFound)
	case err != nil:
		return result, fmt.Errorf("locking vehicle %s: %w", in.VehicleID, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO vehicle_locations (vehicle_id, geom, latitude, longitude, recorded_at)
		VALUES ($1, ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, $3, $2, $4)`,
		in.VehicleID, in.Longitude, in.Latitude, in.Timestamp,
	); err != nil {
		return result, fmt.Errorf("inserting location: %w", err)
	}

	current, err := zonesContaining(ctx, tx, in.Longitude, in.Latitude)
	if err != nil {
		return result, err
	}

	previous, err := previousZones(ctx, tx, in.VehicleID)
	if err != nil {
		return result, err
	}

	entered, exited := diffZones(previous, current)

	if err := applyStateChange(ctx, tx, in, entered, exited); err != nil {
		return result, err
	}

	// Record every transition, then push only the ones a rule asked for.
	for _, transition := range []struct {
		eventType string
		zones     []zone
	}{
		{models.EventEntry, entered},
		{models.EventExit, exited},
	} {
		for _, z := range transition.zones {
			violationID := ids.New(ids.Violation)
			if _, err := tx.Exec(ctx, `
				INSERT INTO violations
					(id, vehicle_id, geofence_id, event_type, latitude, longitude, occurred_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				violationID, in.VehicleID, z.id, transition.eventType,
				in.Latitude, in.Longitude, in.Timestamp,
			); err != nil {
				return result, fmt.Errorf("inserting violation: %w", err)
			}

			ruleID, err := matchingRule(ctx, tx, z.id, in.VehicleID, transition.eventType)
			if err != nil {
				return result, err
			}
			if ruleID == "" {
				continue // the transition is recorded, but nobody is listening
			}

			event := buildAlert(in, transition.eventType, z, vehicleNumber, driverName)
			payload, err := json.Marshal(event)
			if err != nil {
				return result, fmt.Errorf("encoding alert payload: %w", err)
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO alert_events
					(id, alert_rule_id, violation_id, vehicle_id, geofence_id, event_type, payload)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				event.EventID, ruleID, violationID, in.VehicleID, z.id,
				transition.eventType, payload,
			); err != nil {
				return result, fmt.Errorf("inserting alert event: %w", err)
			}

			result.Alerts = append(result.Alerts, event)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("committing location update: %w", err)
	}

	result.Current = make([]models.GeofenceMembership, 0, len(current))
	for _, z := range current {
		result.Current = append(result.Current, models.GeofenceMembership{
			GeofenceID:   z.id,
			GeofenceName: z.name,
			Status:       "inside",
		})
	}

	return result, nil
}

// zonesContaining asks PostGIS which active geofences cover the point. This
// is the point-in-polygon test, served by the GiST index on geofences.geom.
func zonesContaining(ctx context.Context, tx pgx.Tx, lng, lat float64) ([]zone, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, category
		FROM geofences
		WHERE status = 'active'
		  AND ST_Covers(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography)
		ORDER BY id`,
		lng, lat,
	)
	if err != nil {
		return nil, fmt.Errorf("finding containing geofences: %w", err)
	}
	defer rows.Close()

	out := make([]zone, 0, 4)
	for rows.Next() {
		var z zone
		if err := rows.Scan(&z.id, &z.name, &z.category); err != nil {
			return nil, fmt.Errorf("scanning geofence: %w", err)
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

// previousZones reads the occupancy recorded by the previous location update.
func previousZones(ctx context.Context, tx pgx.Tx, vehicleID string) ([]zone, error) {
	rows, err := tx.Query(ctx, `
		SELECT g.id, g.name, g.category
		FROM vehicle_geofence_state s
		JOIN geofences g ON g.id = s.geofence_id
		WHERE s.vehicle_id = $1
		ORDER BY g.id`,
		vehicleID,
	)
	if err != nil {
		return nil, fmt.Errorf("reading previous geofence state: %w", err)
	}
	defer rows.Close()

	out := make([]zone, 0, 4)
	for rows.Next() {
		var z zone
		if err := rows.Scan(&z.id, &z.name, &z.category); err != nil {
			return nil, fmt.Errorf("scanning previous state: %w", err)
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

// diffZones returns the zones newly entered and the zones just left.
func diffZones(previous, current []zone) (entered, exited []zone) {
	was := make(map[string]struct{}, len(previous))
	for _, z := range previous {
		was[z.id] = struct{}{}
	}
	is := make(map[string]struct{}, len(current))
	for _, z := range current {
		is[z.id] = struct{}{}
	}

	for _, z := range current {
		if _, seen := was[z.id]; !seen {
			entered = append(entered, z)
		}
	}
	for _, z := range previous {
		if _, still := is[z.id]; !still {
			exited = append(exited, z)
		}
	}
	return entered, exited
}

// applyStateChange brings vehicle_geofence_state in line with the new fix.
func applyStateChange(ctx context.Context, tx pgx.Tx, in LocationUpdate, entered, exited []zone) error {
	for _, z := range entered {
		if _, err := tx.Exec(ctx, `
			INSERT INTO vehicle_geofence_state (vehicle_id, geofence_id, entered_at)
			VALUES ($1, $2, $3)
			ON CONFLICT (vehicle_id, geofence_id) DO NOTHING`,
			in.VehicleID, z.id, in.Timestamp,
		); err != nil {
			return fmt.Errorf("recording entry into %s: %w", z.id, err)
		}
	}

	for _, z := range exited {
		if _, err := tx.Exec(ctx, `
			DELETE FROM vehicle_geofence_state
			WHERE vehicle_id = $1 AND geofence_id = $2`,
			in.VehicleID, z.id,
		); err != nil {
			return fmt.Errorf("recording exit from %s: %w", z.id, err)
		}
	}

	return nil
}

// matchingRule returns the id of an active rule listening for this event, or
// an empty string when none is.
//
// A vehicle-specific rule and an all-vehicles rule can both match the same
// transition. That is one event, not two, so the more specific rule wins and
// a single alert is emitted.
func matchingRule(ctx context.Context, tx pgx.Tx, geofenceID, vehicleID, eventType string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id FROM alert_rules
		WHERE status = 'active'
		  AND geofence_id = $1
		  AND (vehicle_id = $2 OR vehicle_id IS NULL)
		  AND (event_type = $3 OR event_type = 'both')
		ORDER BY (vehicle_id IS NULL), created_at
		LIMIT 1`,
		geofenceID, vehicleID, eventType,
	).Scan(&id)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("matching alert rules: %w", err)
	}
	return id, nil
}

func buildAlert(in LocationUpdate, eventType string, z zone, vehicleNumber, driverName string) models.AlertEvent {
	var e models.AlertEvent
	e.EventID = ids.New(ids.Event)
	e.EventType = eventType
	e.Timestamp = in.Timestamp
	e.Vehicle.VehicleID = in.VehicleID
	e.Vehicle.VehicleNumber = vehicleNumber
	e.Vehicle.DriverName = driverName
	e.Geofence.GeofenceID = z.id
	e.Geofence.GeofenceName = z.name
	e.Geofence.Category = z.category
	e.Location.Latitude = in.Latitude
	e.Location.Longitude = in.Longitude
	return e
}

// VehicleSnapshot is the answer to GET /vehicles/location/{vehicle_id}.
type VehicleSnapshot struct {
	Vehicle   models.Vehicle
	Location  *models.Location
	Geofences []models.GeofenceContext
}

// GetVehicleSnapshot returns a vehicle's newest fix and the geofences it is
// currently inside. Location is nil when the vehicle has never reported.
func (s *Store) GetVehicleSnapshot(ctx context.Context, vehicleID string) (VehicleSnapshot, error) {
	var snap VehicleSnapshot

	vehicle, err := s.GetVehicle(ctx, vehicleID)
	if err != nil {
		return snap, err
	}
	snap.Vehicle = vehicle

	var loc models.Location
	err = s.pool.QueryRow(ctx, `
		SELECT latitude, longitude, recorded_at
		FROM vehicle_locations
		WHERE vehicle_id = $1
		ORDER BY recorded_at DESC, id DESC
		LIMIT 1`,
		vehicleID,
	).Scan(&loc.Latitude, &loc.Longitude, &loc.Timestamp)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Registered but never reported: a valid state, not an error.
		snap.Geofences = []models.GeofenceContext{}
		return snap, nil
	case err != nil:
		return snap, fmt.Errorf("reading latest location: %w", err)
	}
	loc.Timestamp = utc(loc.Timestamp)
	snap.Location = &loc

	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, g.category
		FROM vehicle_geofence_state s
		JOIN geofences g ON g.id = s.geofence_id
		WHERE s.vehicle_id = $1
		ORDER BY g.name`,
		vehicleID,
	)
	if err != nil {
		return snap, fmt.Errorf("reading current geofences: %w", err)
	}
	defer rows.Close()

	snap.Geofences = make([]models.GeofenceContext, 0, 4)
	for rows.Next() {
		var g models.GeofenceContext
		if err := rows.Scan(&g.GeofenceID, &g.GeofenceName, &g.Category); err != nil {
			return snap, fmt.Errorf("scanning current geofence: %w", err)
		}
		snap.Geofences = append(snap.Geofences, g)
	}

	return snap, rows.Err()
}
