// Package httpx holds the JSON response envelope shared by every handler.
//
// The assessment contract requires every response to carry the handler's
// execution time in nanoseconds. Rather than rely on a middleware that would
// have to re-marshal each body, every response struct embeds Timed; WriteJSON
// stamps the elapsed time just before the body is written, so the number
// covers the whole handler including database work.
package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// Timed is embedded by every response struct to carry the time_ns field.
type Timed struct {
	TimeNS string `json:"time_ns"`
}

func (t *Timed) setElapsed(d time.Duration) {
	t.TimeNS = strconv.FormatInt(d.Nanoseconds(), 10)
}

// Response is satisfied by any struct embedding Timed.
type Response interface {
	setElapsed(time.Duration)
}

// ErrorBody describes a failed request.
type ErrorBody struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}

// ErrorResponse is the envelope returned for every non-2xx response.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
	Timed
}

// WriteJSON stamps time_ns and writes body as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, start time.Time, body Response) {
	body.setElapsed(time.Since(start))

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		// The status line is already on the wire, so there is nothing to
		// recover here beyond making the failure visible in the logs.
		slog.Error("writing json response", "error", err)
	}
}

// WriteError sends a structured error, time_ns included.
func WriteError(w http.ResponseWriter, status int, start time.Time, code, message string, details ...string) {
	WriteJSON(w, status, start, &ErrorResponse{
		Error: ErrorBody{Code: code, Message: message, Details: details},
	})
}
