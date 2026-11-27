package api

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/geo"
	"github.com/abhijeet/geofence-alerts/internal/httpx"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

type createGeofenceRequest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Coordinates [][]float64 `json:"coordinates"`
	Category    string      `json:"category"`
}

type createGeofenceResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	httpx.Timed
}

func (s *Server) handleCreateGeofence(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req createGeofenceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "invalid_body", err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)

	problems := requireFields(map[string]string{
		"name":     req.Name,
		"category": req.Category,
	})
	if req.Category != "" && !models.ValidCategory(req.Category) {
		problems = append(problems, "category must be one of delivery_zone, "+
			"restricted_zone, toll_zone, customer_area")
	}
	if len(req.Coordinates) == 0 {
		problems = append(problems, "coordinates is required")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "The geofence could not be created.", problems...)
		return
	}

	ring, err := geo.ParseRing(req.Coordinates)
	if err != nil {
		if writeValidationError(w, start, err) {
			return
		}
		writeStoreError(w, start, err, "")
		return
	}

	id, status, err := s.store.CreateGeofence(r.Context(), store.NewGeofence{
		Name:        req.Name,
		Description: strings.TrimSpace(req.Description),
		Category:    req.Category,
		Ring:        ring,
	})
	if err != nil {
		if writeValidationError(w, start, err) {
			return
		}
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, start, &createGeofenceResponse{
		ID:     id,
		Name:   req.Name,
		Status: status,
	})
}

type listGeofencesResponse struct {
	Geofences []models.Geofence `json:"geofences"`
	httpx.Timed
}

func (s *Server) handleListGeofences(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	query := r.URL.Query()

	category := strings.TrimSpace(query.Get("category"))
	if category != "" && !models.ValidCategory(category) {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error",
			"Unknown category.",
			"category must be one of delivery_zone, restricted_zone, toll_zone, customer_area")
		return
	}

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

	geofences, err := s.store.ListGeofences(r.Context(), store.GeofenceFilter{
		Category: category,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &listGeofencesResponse{Geofences: geofences})
}
