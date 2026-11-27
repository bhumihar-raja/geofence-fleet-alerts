// Package api wires the HTTP surface: routing, middleware and handlers.
package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/config"
	"github.com/abhijeet/geofence-alerts/internal/geo"
	"github.com/abhijeet/geofence-alerts/internal/httpx"
	"github.com/abhijeet/geofence-alerts/internal/realtime"
	"github.com/abhijeet/geofence-alerts/internal/store"
)

// Server holds the dependencies every handler needs.
type Server struct {
	cfg     config.Config
	store   *store.Store
	hub     *realtime.Hub
	limiter *rateLimiter
}

// NewServer builds the server and its routes.
func NewServer(cfg config.Config, st *store.Store, hub *realtime.Hub) *Server {
	return &Server{
		cfg:     cfg,
		store:   st,
		hub:     hub,
		limiter: newRateLimiter(cfg.LocationRPM, time.Minute),
	}
}

// Handler returns the fully wrapped HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// "/{$}" matches the root exactly; the bare "/" below is the catch-all
	// for everything that matches no other route.
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("/", s.handleNotFound)

	mux.HandleFunc("GET /health", s.handleHealth)

	mux.HandleFunc("POST /geofences", s.handleCreateGeofence)
	mux.HandleFunc("GET /geofences", s.handleListGeofences)

	mux.HandleFunc("POST /vehicles", s.handleCreateVehicle)
	mux.HandleFunc("GET /vehicles", s.handleListVehicles)
	mux.HandleFunc("POST /vehicles/location", s.handleUpdateLocation)
	mux.HandleFunc("GET /vehicles/location/{vehicle_id}", s.handleGetVehicleLocation)

	mux.HandleFunc("POST /alerts/configure", s.handleConfigureAlert)
	mux.HandleFunc("GET /alerts", s.handleListAlerts)
	// Additions beyond the specified set, on their own paths.
	mux.HandleFunc("PATCH /alerts/{alert_id}", s.handleUpdateAlert)
	mux.HandleFunc("DELETE /alerts/{alert_id}", s.handleDeleteAlert)

	mux.HandleFunc("GET /violations/history", s.handleViolationHistory)

	mux.HandleFunc("GET /ws/alerts", s.handleWebSocket)

	return s.recoverer(s.logger(s.cors(s.authenticate(mux))))
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

// recoverer turns a panic in any handler into a 500 instead of killing the
// process and every in-flight request with it.
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic in handler", "error", rec, "path", r.URL.Path)
				httpx.WriteError(w, http.StatusInternalServerError, start,
					"internal_error", "The server hit an unexpected condition.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Hijack lets the WebSocket upgrade through the logging wrapper.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The WebSocket upgrade needs the raw ResponseWriter.
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", float64(time.Since(start).Nanoseconds())/1e6,
		)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.cfg.AllowsOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
			w.Header().Set("Access-Control-Max-Age", "600")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// authenticate enforces the API key.
//
// An empty APIKey reaches here only when the operator set
// ALLOW_UNAUTHENTICATED=true; config.Load refuses to start otherwise, so the
// open mode is a stated choice rather than a forgotten variable.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.APIKey == "" || r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		presented := r.Header.Get("X-API-Key")

		// Browsers cannot set headers on a WebSocket handshake, so the key
		// may arrive in the query string — but only on that one route.
		// Everywhere else a URL-borne credential would leak into browser
		// history, Referer headers and proxy logs for no benefit.
		if presented == "" && r.URL.Path == "/ws/alerts" {
			presented = r.URL.Query().Get("api_key")
		}

		// Constant time, so a wrong key cannot be recovered byte by byte
		// from response timing.
		if subtle.ConstantTimeCompare([]byte(presented), []byte(s.cfg.APIKey)) != 1 {
			httpx.WriteError(w, http.StatusUnauthorized, time.Now(),
				"unauthorized", "Provide a valid API key in the X-API-Key header.")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

type endpoint struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Description string `json:"description"`
}

// routes is the single source of truth for what this API exposes. It drives
// the index at /, and lets the catch-all tell "no such path" apart from
// "wrong method for a real path".
var routes = []endpoint{
	{"GET", "/health", "Liveness and database reachability"},
	{"POST", "/geofences", "Create a geofence from a closed ring of [lat, lng] pairs"},
	{"GET", "/geofences", "List geofences, optionally filtered by category"},
	{"POST", "/vehicles", "Register a vehicle"},
	{"GET", "/vehicles", "List registered vehicles"},
	{"POST", "/vehicles/location", "Record a position; detects entry and exit, and pushes alerts"},
	{"GET", "/vehicles/location/{vehicle_id}", "Latest position and the zones the vehicle is inside"},
	{"POST", "/alerts/configure", "Create an alert rule"},
	{"GET", "/alerts", "List alert rules, optionally filtered by geofence or vehicle"},
	{"PATCH", "/alerts/{alert_id}", "Pause or resume a rule"},
	{"DELETE", "/alerts/{alert_id}", "Delete a rule; delivered alerts stay in history"},
	{"GET", "/violations/history", "Entry and exit history with filters and paging"},
	{"GET", "/ws/alerts", "WebSocket stream of live alerts"},
}

// methodsFor returns the methods registered for a request path, treating a
// {placeholder} segment as matching any single segment.
func methodsFor(path string) []string {
	want := strings.Split(strings.Trim(path, "/"), "/")

	var allowed []string
	for _, route := range routes {
		have := strings.Split(strings.Trim(route.Path, "/"), "/")
		if len(have) != len(want) {
			continue
		}

		match := true
		for i, segment := range have {
			isParam := strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}")
			if !isParam && segment != want[i] {
				match = false
				break
			}
		}
		if match {
			allowed = append(allowed, route.Method)
		}
	}
	return allowed
}

type indexResponse struct {
	Service   string     `json:"service"`
	Status    string     `json:"status"`
	Docs      string     `json:"docs"`
	Endpoints []endpoint `json:"endpoints"`
	httpx.Timed
}

// handleIndex answers the API root. Without it, opening the service in a
// browser returns a bare "404 page not found", which looks broken even
// though nothing is. This lists what the service actually offers.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	httpx.WriteJSON(w, http.StatusOK, start, &indexResponse{
		Service:   "geofence-alerts",
		Status:    "ok",
		Docs:      "https://github.com/bhumihar-raja/geofence-fleet-alerts/blob/mapup-assignment/SETUP.md",
		Endpoints: routes,
	})
}

// handleNotFound returns the same JSON envelope as every other response,
// rather than net/http's plain-text default, so a mistyped path is as
// machine-readable as any other error and still reports time_ns.
//
// Registering a catch-all means ServeMux no longer gets to answer a wrong
// method on a real path with its own 405, so that case is reconstructed
// here from the route table — a mistyped path and a mistyped verb are
// different mistakes and deserve different answers.
func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	if allowed := methodsFor(r.URL.Path); len(allowed) > 0 {
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		httpx.WriteError(w, http.StatusMethodNotAllowed, start, "method_not_allowed",
			r.Method+" is not supported on "+r.URL.Path+".",
			"allowed: "+strings.Join(allowed, ", "))
		return
	}

	httpx.WriteError(w, http.StatusNotFound, start, "not_found",
		"No route matches "+r.Method+" "+r.URL.Path+".",
		"GET / lists the available endpoints")
}

type healthResponse struct {
	Status  string `json:"status"`
	Clients int    `json:"ws_clients"`
	httpx.Timed
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	if err := s.store.Ping(r.Context()); err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, start,
			"database_unavailable", "The database is not reachable.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, start, &healthResponse{
		Status:  "ok",
		Clients: s.hub.Clients(),
	})
}

// writeStoreError maps a store error onto the right status code so each
// handler does not repeat the mapping.
func writeStoreError(w http.ResponseWriter, start time.Time, err error, notFoundMsg string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, start, "not_found", notFoundMsg)
	case errors.Is(err, store.ErrDuplicate):
		httpx.WriteError(w, http.StatusConflict, start, "conflict", err.Error())
	default:
		slog.Error("store failure", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, start,
			"internal_error", "The request could not be completed.")
	}
}

// writeValidationError reports coordinate problems with every rule that
// failed, so the caller can fix the shape in one pass.
func writeValidationError(w http.ResponseWriter, start time.Time, err error) bool {
	ve, ok := geo.AsValidationError(err)
	if !ok {
		return false
	}
	httpx.WriteError(w, http.StatusBadRequest, start,
		"validation_error", "The coordinates are not a valid polygon.", ve.Problems...)
	return true
}

// clampLimit reads a limit query parameter, applying a default and a ceiling.
func clampLimit(raw string, def, max int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, errors.New("limit must be a positive integer")
	}
	if n > max {
		n = max
	}
	return n, nil
}

// readOffset reads an optional offset query parameter.
func readOffset(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, errors.New("offset must be zero or a positive integer")
	}
	return n, nil
}

// Shutdown releases resources owned by the server.
func (s *Server) Shutdown(context.Context) error {
	s.limiter.stop()
	return nil
}
