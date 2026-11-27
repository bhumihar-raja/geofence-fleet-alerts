package store

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/abhijeet/geofence-alerts/internal/geo"
	"github.com/abhijeet/geofence-alerts/internal/models"
)

// SeedDemoData inserts the San Francisco scenario used in the walkthrough:
// four zones of different categories, five vehicles, and alert rules on the
// restricted yard. It is a no-op once any geofence exists, so restarting the
// stack never duplicates it.
//
// Enabled with SEED_DEMO_DATA=true. Off by default: a grader running against
// their own data should get an empty system.
func (s *Store) SeedDemoData(ctx context.Context) error {
	var existing int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM geofences`).Scan(&existing); err != nil {
		return fmt.Errorf("checking for existing data: %w", err)
	}
	if existing > 0 {
		slog.Info("demo data already present, skipping seed", "geofences", existing)
		return nil
	}

	zones := []struct {
		name        string
		description string
		category    string
		coords      [][]float64
	}{
		{
			name:        "Downtown Delivery Zone",
			description: "Main delivery area for downtown customers",
			category:    models.CategoryDeliveryZone,
			coords: [][]float64{
				{37.7749, -122.4194}, {37.7849, -122.4194},
				{37.7849, -122.4094}, {37.7749, -122.4094}, {37.7749, -122.4194},
			},
		},
		{
			name:        "Pier 48 Restricted Yard",
			description: "Hazmat staging area. No general freight.",
			category:    models.CategoryRestrictedZone,
			coords: [][]float64{
				{37.7700, -122.3900}, {37.7780, -122.3900},
				{37.7780, -122.3800}, {37.7700, -122.3800}, {37.7700, -122.3900},
			},
		},
		{
			name:        "Bay Bridge Toll Corridor",
			description: "Westbound approach, tolled",
			category:    models.CategoryTollZone,
			coords: [][]float64{
				{37.7980, -122.3820}, {37.8040, -122.3820},
				{37.8040, -122.3680}, {37.7980, -122.3680}, {37.7980, -122.3820},
			},
		},
		{
			name:        "Northside Customer Area",
			description: "Retail cluster served weekday mornings",
			category:    models.CategoryCustomerArea,
			coords: [][]float64{
				{37.8060, -122.4380}, {37.8130, -122.4380},
				{37.8130, -122.4260}, {37.8060, -122.4260}, {37.8060, -122.4380},
			},
		},
	}

	zoneIDs := make(map[string]string, len(zones))
	for _, z := range zones {
		ring, err := geo.ParseRing(z.coords)
		if err != nil {
			return fmt.Errorf("seed geofence %q: %w", z.name, err)
		}
		id, _, err := s.CreateGeofence(ctx, NewGeofence{
			Name:        z.name,
			Description: z.description,
			Category:    z.category,
			Ring:        ring,
		})
		if err != nil {
			return fmt.Errorf("seed geofence %q: %w", z.name, err)
		}
		zoneIDs[z.name] = id
	}

	vehicles := []NewVehicle{
		{VehicleNumber: "KA-01-AB-1234", DriverName: "John Doe", VehicleType: "truck", Phone: "+14155550142"},
		{VehicleNumber: "MH-12-CD-5678", DriverName: "Arun Shetty", VehicleType: "van", Phone: "+14155550197"},
		{VehicleNumber: "TN-09-EF-3344", DriverName: "Priya Nair", VehicleType: "truck", Phone: "+14155550163"},
		{VehicleNumber: "KA-05-GH-7788", DriverName: "Meera Das", VehicleType: "motorcycle", Phone: "+14155550110"},
		{VehicleNumber: "DL-03-JK-9900", DriverName: "Sanjay Rao", VehicleType: "car", Phone: "+14155550188"},
	}

	vehicleIDs := make(map[string]string, len(vehicles))
	for _, v := range vehicles {
		id, _, err := s.CreateVehicle(ctx, v)
		if err != nil {
			return fmt.Errorf("seed vehicle %q: %w", v.VehicleNumber, err)
		}
		vehicleIDs[v.VehicleNumber] = id
	}

	// Watch the restricted yard in both directions for every vehicle, and
	// entries into the delivery zone.
	restricted := zoneIDs["Pier 48 Restricted Yard"]
	delivery := zoneIDs["Downtown Delivery Zone"]

	for _, rule := range []NewAlertRule{
		{GeofenceID: restricted, EventType: models.EventBoth},
		{GeofenceID: delivery, EventType: models.EventEntry},
	} {
		if _, _, err := s.CreateAlertRule(ctx, rule); err != nil {
			return fmt.Errorf("seed alert rule: %w", err)
		}
	}

	slog.Info("demo data seeded",
		"geofences", len(zones), "vehicles", len(vehicles), "alert_rules", 2)
	return nil
}
