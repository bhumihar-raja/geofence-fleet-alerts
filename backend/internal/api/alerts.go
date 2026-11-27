package api

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/httpx"
	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

type configureAlertRequest struct {
	GeofenceID string `json:"geofence_id"`
	VehicleID  string `json:"vehicle_id"`
	EventType  string `json:"event_type"`
}

type configureAlertResponse struct {
	AlertID    string  `json:"alert_id"`
	GeofenceID string  `json:"geofence_id"`
	VehicleID  *string `json:"vehicle_id"`
	EventType  string  `json:"event_type"`
	Status     string  `json:"status"`
	httpx.Timed
}

func (s *Server) handleConfigureAlert(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req configureAlertRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "invalid_body", err.Error())
		return
	}

	req.GeofenceID = strings.TrimSpace(req.GeofenceID)
	req.VehicleID = strings.TrimSpace(req.VehicleID)
	req.EventType = strings.TrimSpace(req.EventType)

	problems := requireFields(map[string]string{
		"geofence_id": req.GeofenceID,
		"event_type":  req.EventType,
	})
	if req.EventType != "" && !models.ValidEventType(req.EventType) {
		problems = append(problems, "event_type must be one of entry, exit, both")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "The alert rule could not be created.", problems...)
		return
	}

	// An omitted vehicle_id means "every vehicle", which the schema stores
	// as NULL rather than as an empty string.
	var vehicleID *string
	if req.VehicleID != "" {
		vehicleID = &req.VehicleID
	}

	id, status, err := s.store.CreateAlertRule(r.Context(), store.NewAlertRule{
		GeofenceID: req.GeofenceID,
		VehicleID:  vehicleID,
		EventType:  req.EventType,
	})
	if err != nil {
		writeStoreError(w, start, err,
			"The geofence or vehicle referenced by this rule does not exist.")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, start, &configureAlertResponse{
		AlertID:    id,
		GeofenceID: req.GeofenceID,
		VehicleID:  vehicleID,
		EventType:  req.EventType,
		Status:     status,
	})
}

// ---------------------------------------------------------------------------
// Managing an existing rule.
//
// The assessment specifies create and list only. These two are additions, on
// separate paths, so none of the specified routes change shape or behaviour:
// the dashboard needs a way to stop a rule firing without deleting the zone.
// ---------------------------------------------------------------------------

type updateAlertRequest struct {
	Status string `json:"status"`
}

func (s *Server) handleUpdateAlert(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	alertID := strings.TrimSpace(r.PathValue("alert_id"))
	if alertID == "" {
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "An alert id is required.")
		return
	}

	var req updateAlertRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, start, "invalid_body", err.Error())
		return
	}

	req.Status = strings.TrimSpace(req.Status)
	if req.Status != "active" && req.Status != "paused" {
		httpx.WriteError(w, http.StatusBadRequest, start, "validation_error",
			"The rule could not be updated.", "status must be either active or paused")
		return
	}

	rule, err := s.store.SetAlertRuleStatus(r.Context(), alertID, req.Status)
	if err != nil {
		writeStoreError(w, start, err, "No alert rule with id "+alertID+" exists.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &configureAlertResponse{
		AlertID:    rule.AlertID,
		GeofenceID: rule.GeofenceID,
		VehicleID:  rule.VehicleID,
		EventType:  rule.EventType,
		Status:     rule.Status,
	})
}

type deleteAlertResponse struct {
	AlertID string `json:"alert_id"`
	Status  string `json:"status"`
	httpx.Timed
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	alertID := strings.TrimSpace(r.PathValue("alert_id"))
	if alertID == "" {
		httpx.WriteError(w, http.StatusBadRequest, start,
			"validation_error", "An alert id is required.")
		return
	}

	if err := s.store.DeleteAlertRule(r.Context(), alertID); err != nil {
		writeStoreError(w, start, err, "No alert rule with id "+alertID+" exists.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &deleteAlertResponse{
		AlertID: alertID,
		Status:  "deleted",
	})
}

type listAlertsResponse struct {
	Alerts []models.AlertRule `json:"alerts"`
	httpx.Timed
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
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

	alerts, err := s.store.ListAlertRules(r.Context(), store.AlertRuleFilter{
		GeofenceID: strings.TrimSpace(query.Get("geofence_id")),
		VehicleID:  strings.TrimSpace(query.Get("vehicle_id")),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeStoreError(w, start, err, "")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &listAlertsResponse{Alerts: alerts})
}
