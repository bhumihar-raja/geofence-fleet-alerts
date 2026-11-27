package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/abhijeet/geofence-alerts/internal/ids"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/jackc/pgx/v5"
)

// NewVehicle is the input to CreateVehicle.
type NewVehicle struct {
	VehicleNumber string
	DriverName    string
	VehicleType   string
	Phone         string
}

// CreateVehicle registers a vehicle. It returns ErrDuplicate when the
// registration number is already taken.
func (s *Store) CreateVehicle(ctx context.Context, in NewVehicle) (id, status string, err error) {
	id = ids.New(ids.Vehicle)

	err = s.pool.QueryRow(ctx, `
		INSERT INTO vehicles (id, vehicle_number, driver_name, vehicle_type, phone)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING status`,
		id, in.VehicleNumber, in.DriverName, in.VehicleType, in.Phone,
	).Scan(&status)

	switch {
	case isUniqueViolation(err):
		return "", "", fmt.Errorf("vehicle_number %q: %w", in.VehicleNumber, ErrDuplicate)
	case err != nil:
		return "", "", fmt.Errorf("inserting vehicle: %w", err)
	}

	return id, status, nil
}

// VehicleFilter narrows ListVehicles.
type VehicleFilter struct {
	Limit  int
	Offset int
}

// ListVehicles returns registered vehicles, newest first.
func (s *Store) ListVehicles(ctx context.Context, f VehicleFilter) ([]models.Vehicle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles
		ORDER BY created_at DESC, id
		LIMIT $1 OFFSET $2`,
		f.Limit, f.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("querying vehicles: %w", err)
	}
	defer rows.Close()

	out := make([]models.Vehicle, 0, 16)
	for rows.Next() {
		var v models.Vehicle
		if err := rows.Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType,
			&v.Phone, &v.Status, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning vehicle: %w", err)
		}
		v.CreatedAt = utc(v.CreatedAt)
		out = append(out, v)
	}

	return out, rows.Err()
}

// GetVehicle returns one vehicle, or ErrNotFound.
func (s *Store) GetVehicle(ctx context.Context, id string) (models.Vehicle, error) {
	var v models.Vehicle
	err := s.pool.QueryRow(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles WHERE id = $1`, id,
	).Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType,
		&v.Phone, &v.Status, &v.CreatedAt)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return v, fmt.Errorf("vehicle %s: %w", id, ErrNotFound)
	case err != nil:
		return v, fmt.Errorf("querying vehicle %s: %w", id, err)
	}

	v.CreatedAt = utc(v.CreatedAt)
	return v, nil
}
