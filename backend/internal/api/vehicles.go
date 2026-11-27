package api

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/geo"
	"github.com/abhijeet/geofence-alerts/internal/httpx"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

type createVehicleRequest struct {
	VehicleNumber string `json:"vehicle_number"`
	DriverName    string `json:"driver_name"`
	VehicleType   string `json:"vehicle_type"`
	Phone         string `json:"phone"`
}

type createVehicleResponse struct {
	ID            string `json:"id"`
	VehicleNumber string `json:"vehicle_number"`
	Status        string `json:"status"`
	httpx.Timed
}

func (s *Server) handleCreateVehicle(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req createVehicleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "invalid_body", err.Error())
		return
	}

	req.VehicleNumber = strings.TrimSpace(req.VehicleNumber)
	req.DriverName = strings.TrimSpace(req.DriverName)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	req.Phone = strings.TrimSpace(req.Phone)

	problems := requireFields(map[string]string{
		"vehicle_number": req.VehicleNumber,
		"driver_name":    req.DriverName,
		"vehicle_type":   req.VehicleType,
		"phone":          req.Phone,
	})
	if len(problems) > 0 {
		sort.Strings(problems)
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "The vehicle could not be registered.", problems...)
		return
	}

	id, status, err := s.store.CreateVehicle(r.Context(), store.NewVehicle{
		VehicleNumber: req.VehicleNumber,
		DriverName:    req.DriverName,
		VehicleType:   req.VehicleType,
		Phone:         req.Phone,
	})
	if err != nil {
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, start, &createVehicleResponse{
		ID:            id,
		VehicleNumber: req.VehicleNumber,
		Status:        status,
	})
}

type listVehiclesResponse struct {
	Vehicles []models.Vehicle `json:"vehicles"`
	httpx.Timed
}

func (s *Server) handleListVehicles(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	query := r.URL.Query()

	limit, err := clampLimit(query.Get("limit"), 200, 1000)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}
	offset, err := readOffset(query.Get("offset"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}

	vehicles, err := s.store.ListVehicles(r.Context(), store.VehicleFilter{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &listVehiclesResponse{Vehicles: vehicles})
}

// ---------------------------------------------------------------------------
// POST /vehicles/location
// ---------------------------------------------------------------------------

type updateLocationRequest struct {
	VehicleID string   `json:"vehicle_id"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Timestamp string   `json:"timestamp"`
}

type updateLocationResponse struct {
	VehicleID        string                      `json:"vehicle_id"`
	LocationUpdated  bool                        `json:"location_updated"`
	CurrentGeofences []models.GeofenceMembership `json:"current_geofences"`
	httpx.Timed
}

func (s *Server) handleUpdateLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req updateLocationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "invalid_body", err.Error())
		return
	}

	req.VehicleID = strings.TrimSpace(req.VehicleID)

	problems := requireFields(map[string]string{"vehicle_id": req.VehicleID})
	// Pointers distinguish "absent" from a legitimate 0.0 on the equator or
	// the prime meridian.
	if req.Latitude == nil {
		problems = append(problems, "latitude is required")
	}
	if req.Longitude == nil {
		problems = append(problems, "longitude is required")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "The location could not be recorded.", problems...)
		return
	}

	if err := geo.ValidatePosition(*req.Latitude, *req.Longitude); err != nil {
		if !writeValidationError(w, start, err) {
			writeStoreError(w, start, err, "")
		}
		return
	}

	recordedAt, err := parseTimestamp(req.Timestamp)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "The location could not be recorded.", err.Error())
		return
	}

	if ok, retryIn := s.limiter.allow(req.VehicleID); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryIn.Seconds())+1))
		httpx.WriteError(w, http.StatusTooManyRequests, start, "rate_limited",
			"Too many location updates for this vehicle.",
			"the limit is "+strconv.Itoa(s.cfg.LocationRPM)+" updates per minute per vehicle")
		return
	}

	result, err := s.store.RecordLocation(r.Context(), store.LocationUpdate{
		VehicleID: req.VehicleID,
		Latitude:  *req.Latitude,
		Longitude: *req.Longitude,
		Timestamp: recordedAt,
	})
	if err != nil {
		writeStoreError(w, start, err, "No vehicle with id "+req.VehicleID+" is registered.")
		return
	}

	// Delivery happens after the response is composed and never blocks it:
	// Broadcast only queues, and the hub fans out on its own goroutine.
	if len(result.Alerts) > 0 {
		s.hub.Broadcast(result.Alerts...)
	}

	httpx.WriteJSON(w, http.StatusOK, start, &updateLocationResponse{
		VehicleID:        req.VehicleID,
		LocationUpdated:  true,
		CurrentGeofences: result.Current,
	})
}

// parseTimestamp accepts RFC 3339 and defaults to now when the field is
// absent, which is what a telematics client without a clock will send.
func parseTimestamp(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Now().UTC(), nil
	}

	ts, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, errors.New(
			"timestamp must be an ISO 8601 / RFC 3339 instant such as 2026-01-15T10:35:00Z")
	}
	return ts.UTC(), nil
}

// ---------------------------------------------------------------------------
// GET /vehicles/location/{vehicle_id}
// ---------------------------------------------------------------------------

type vehicleLocationResponse struct {
	VehicleID        string                   `json:"vehicle_id"`
	VehicleNumber    string                   `json:"vehicle_number"`
	CurrentLocation  *models.Location         `json:"current_location"`
	CurrentGeofences []models.GeofenceContext `json:"current_geofences"`
	httpx.Timed
}

func (s *Server) handleGetVehicleLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	vehicleID := r.PathValue("vehicle_id")
	if strings.TrimSpace(vehicleID) == "" {
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "A vehicle id is required.")
		return
	}

	snap, err := s.store.GetVehicleSnapshot(r.Context(), vehicleID)
	if err != nil {
		writeStoreError(w, start, err, "No vehicle with id "+vehicleID+" is registered.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &vehicleLocationResponse{
		VehicleID:        snap.Vehicle.ID,
		VehicleNumber:    snap.Vehicle.VehicleNumber,
		CurrentLocation:  snap.Location,
		CurrentGeofences: snap.Geofences,
	})
}
