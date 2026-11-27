package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/httpx"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

type violationHistoryResponse struct {
	Violations []models.Violation `json:"violations"`
	TotalCount int                `json:"total_count"`
	httpx.Timed
}

func (s *Server) handleViolationHistory(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	query := r.URL.Query()

	limit, err := clampLimit(query.Get("limit"), 50, 500)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}
	offset, err := readOffset(query.Get("offset"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}

	startDate, err := optionalTime(query.Get("start_date"), "start_date")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}
	endDate, err := optionalTime(query.Get("end_date"), "end_date")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error", err.Error())
		return
	}
	if startDate != nil && endDate != nil && endDate.Before(*startDate) {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error",
			"The date range is inverted.", "end_date must not be before start_date")
		return
	}

	violations, total, err := s.store.ListViolations(r.Context(), store.ViolationFilter{
		VehicleID:  strings.TrimSpace(query.Get("vehicle_id")),
		GeofenceID: strings.TrimSpace(query.Get("geofence_id")),
		StartDate:  startDate,
		EndDate:    endDate,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &violationHistoryResponse{
		Violations: violations,
		TotalCount: total,
	})
}

// optionalTime parses an RFC 3339 query parameter, returning nil when absent.
func optionalTime(raw, field string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	ts, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, &fieldError{field: field}
	}

	utc := ts.UTC()
	return &utc, nil
}

type fieldError struct{ field string }

func (e *fieldError) Error() string {
	return e.field + " must be an ISO 8601 instant such as 2026-01-15T00:00:00Z"
}
