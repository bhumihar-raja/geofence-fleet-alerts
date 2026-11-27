package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/abhijeet/geofence-alerts/internal/ids"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/jackc/pgx/v5"
)

// NewAlertRule is the input to CreateAlertRule. VehicleID is nil when the
// rule should apply to every vehicle.
type NewAlertRule struct {
	GeofenceID string
	VehicleID  *string
	EventType  string
}

// CreateAlertRule stores a notification rule.
func (s *Store) CreateAlertRule(ctx context.Context, in NewAlertRule) (id, status string, err error) {
	id = ids.New(ids.AlertRule)

	err = s.pool.QueryRow(ctx, `
		INSERT INTO alert_rules (id, geofence_id, vehicle_id, event_type)
		VALUES ($1, $2, $3, $4)
		RETURNING status`,
		id, in.GeofenceID, in.VehicleID, in.EventType,
	).Scan(&status)

	switch {
	case isUniqueViolation(err):
		return "", "", fmt.Errorf("an identical rule already exists: %w", ErrDuplicate)
	case isForeignKeyViolation(err):
		return "", "", fmt.Errorf("geofence or vehicle does not exist: %w", ErrNotFound)
	case err != nil:
		return "", "", fmt.Errorf("inserting alert rule: %w", err)
	}

	return id, status, nil
}

// AlertRuleSummary is the compact view returned when a rule is created or
// changed — the same fields POST /alerts/configure answers with.
type AlertRuleSummary struct {
	AlertID    string
	GeofenceID string
	VehicleID  *string
	EventType  string
	Status     string
}

// SetAlertRuleStatus pauses or resumes a rule.
//
// Pausing is not the same as deleting: the rule stops matching immediately
// (the matcher only considers status = 'active') but stays configured, so
// resuming it needs no re-entry of the geofence, vehicle and event type.
func (s *Store) SetAlertRuleStatus(ctx context.Context, id, status string) (AlertRuleSummary, error) {
	var r AlertRuleSummary

	err := s.pool.QueryRow(ctx, `
		UPDATE alert_rules SET status = $2
		WHERE id = $1
		RETURNING id, geofence_id, vehicle_id, event_type, status`,
		id, status,
	).Scan(&r.AlertID, &r.GeofenceID, &r.VehicleID, &r.EventType, &r.Status)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return r, fmt.Errorf("alert rule %s: %w", id, ErrNotFound)
	case err != nil:
		return r, fmt.Errorf("updating alert rule %s: %w", id, err)
	}

	return r, nil
}

// DeleteAlertRule removes a rule.
//
// Alerts already delivered keep their history: alert_events.alert_rule_id is
// ON DELETE SET NULL, so deleting a rule stops future notifications without
// rewriting the past.
func (s *Store) DeleteAlertRule(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting alert rule %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("alert rule %s: %w", id, ErrNotFound)
	}
	return nil
}

// AlertRuleFilter narrows ListAlertRules. Empty strings mean "no filter".
type AlertRuleFilter struct {
	GeofenceID string
	VehicleID  string
	Limit      int
	Offset     int
}

// ListAlertRules returns configured rules joined to the names the dashboard
// shows, so the client never has to resolve ids itself.
func (s *Store) ListAlertRules(ctx context.Context, f AlertRuleFilter) ([]models.AlertRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.geofence_id, g.name, r.vehicle_id, v.vehicle_number,
		       r.event_type, r.status, r.created_at
		FROM alert_rules r
		JOIN geofences g ON g.id = r.geofence_id
		LEFT JOIN vehicles v ON v.id = r.vehicle_id
		WHERE ($1 = '' OR r.geofence_id = $1)
		  AND ($2 = '' OR r.vehicle_id = $2)
		ORDER BY r.created_at DESC, r.id
		LIMIT $3 OFFSET $4`,
		f.GeofenceID, f.VehicleID, f.Limit, f.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("querying alert rules: %w", err)
	}
	defer rows.Close()

	out := make([]models.AlertRule, 0, 16)
	for rows.Next() {
		var r models.AlertRule
		if err := rows.Scan(&r.AlertID, &r.GeofenceID, &r.GeofenceName, &r.VehicleID,
			&r.VehicleNumber, &r.EventType, &r.Status, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning alert rule: %w", err)
		}
		r.CreatedAt = utc(r.CreatedAt)
		out = append(out, r)
	}

	return out, rows.Err()
}
