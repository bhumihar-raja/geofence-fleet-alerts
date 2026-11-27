// Package ids generates the prefixed, URL-safe identifiers used across the API.
package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// Prefixes used by the API, kept together so the set is easy to audit.
const (
	Geofence  = "geo"
	Vehicle   = "veh"
	AlertRule = "alert"
	Violation = "viol"
	Event     = "evt"
)

// New returns an identifier such as "geo_9f21c4a8b3d1".
func New(prefix string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand only fails if the system entropy source is broken, in
		// which case the process cannot do anything useful anyway.
		panic("ids: reading random bytes: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}
