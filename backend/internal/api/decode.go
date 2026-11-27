package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// maxBodyBytes caps request bodies. A geofence with a few thousand vertices
// still fits comfortably.
const maxBodyBytes = 1 << 20 // 1 MiB

// decodeJSON reads a JSON request body into dst, returning a message that is
// safe and useful to show the caller.
//
// Unknown fields are rejected: a typo such as "catagory" should fail loudly
// at the edge rather than silently create a geofence with a missing field.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		if mediaType := strings.TrimSpace(strings.Split(ct, ";")[0]); mediaType != "application/json" {
			return fmt.Errorf("Content-Type must be application/json, got %q", mediaType)
		}
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		var maxBytesErr *http.MaxBytesError

		switch {
		case errors.As(err, &syntaxErr):
			return fmt.Errorf("the body is not valid JSON (at byte %d)", syntaxErr.Offset)
		case errors.As(err, &typeErr):
			return fmt.Errorf("field %q expects %s", typeErr.Field, typeErr.Type)
		case errors.As(err, &maxBytesErr):
			return fmt.Errorf("the body is larger than %d bytes", maxBodyBytes)
		case errors.Is(err, io.EOF):
			return errors.New("the request body is empty")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			name := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return fmt.Errorf("unknown field %s", name)
		default:
			return fmt.Errorf("the body could not be read: %w", err)
		}
	}

	// Reject trailing content so "{} {}" is an error rather than a silent
	// half-read.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("the body must contain a single JSON object")
	}

	return nil
}

// requireFields returns the names of the required fields that are blank.
func requireFields(fields map[string]string) []string {
	missing := make([]string, 0, len(fields))
	for name, value := range fields {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, name+" is required")
		}
	}
	return missing
}
