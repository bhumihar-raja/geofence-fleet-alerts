// Package geo validates geofence rings and implements the point-in-polygon
// test used as a cross-check against PostGIS.
//
// Coordinates cross the API boundary as [latitude, longitude] pairs, which is
// the reverse of the (x=longitude, y=latitude) order PostGIS expects. The
// conversion happens in exactly one place — ToWKT — so the axis order cannot
// drift between call sites.
package geo

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// MinRingPoints is the smallest ring the API accepts: three distinct corners
// plus the repeated closing point.
const MinRingPoints = 4

// Point is a single [latitude, longitude] position.
type Point struct {
	Lat float64
	Lng float64
}

// Ring is a closed polygon boundary whose first and last points are identical.
type Ring []Point

// ValidationError collects every rule a ring broke, so the client can fix the
// whole shape in one pass rather than one message per round trip.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "invalid coordinates: " + strings.Join(e.Problems, "; ")
}

// ParseRing converts the wire format ([][2]float64 of [lat, lng]) into a Ring,
// applying every validation rule from the API contract.
func ParseRing(raw [][]float64) (Ring, error) {
	problems := make([]string, 0, 4)

	if len(raw) < MinRingPoints {
		problems = append(problems, fmt.Sprintf(
			"a polygon needs at least %d points (3 unique plus the closing repeat), got %d",
			MinRingPoints, len(raw)))
	}

	ring := make(Ring, 0, len(raw))
	for i, pair := range raw {
		if len(pair) != 2 {
			problems = append(problems, fmt.Sprintf(
				"point %d must be a [latitude, longitude] pair, got %d values", i+1, len(pair)))
			continue
		}

		lat, lng := pair[0], pair[1]
		switch {
		case math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0):
			problems = append(problems, fmt.Sprintf("point %d is not a finite coordinate", i+1))
			continue
		case lat < -90 || lat > 90:
			problems = append(problems, fmt.Sprintf(
				"point %d latitude %s is outside -90 to 90", i+1, trim(lat)))
		case lng < -180 || lng > 180:
			problems = append(problems, fmt.Sprintf(
				"point %d longitude %s is outside -180 to 180", i+1, trim(lng)))
		}

		ring = append(ring, Point{Lat: lat, Lng: lng})
	}

	if len(ring) >= 2 {
		first, last := ring[0], ring[len(ring)-1]
		if first != last {
			problems = append(problems, fmt.Sprintf(
				"the ring is not closed: the last point [%s, %s] must repeat the first [%s, %s]",
				trim(last.Lat), trim(last.Lng), trim(first.Lat), trim(first.Lng)))
		}
	}

	if len(problems) > 0 {
		return nil, &ValidationError{Problems: problems}
	}

	if distinct(ring) < 3 {
		return nil, &ValidationError{Problems: []string{
			"the ring has fewer than 3 distinct corners, so it encloses no area"}}
	}

	return ring, nil
}

// ValidatePosition checks a single vehicle position.
func ValidatePosition(lat, lng float64) error {
	problems := make([]string, 0, 2)
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		problems = append(problems, fmt.Sprintf("latitude %s is outside -90 to 90", trim(lat)))
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		problems = append(problems, fmt.Sprintf("longitude %s is outside -180 to 180", trim(lng)))
	}
	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

// ToWKT renders the ring as POLYGON well-known text in PostGIS axis order
// (longitude first). This is the single place where the swap happens.
func (r Ring) ToWKT() string {
	var b strings.Builder
	b.WriteString("POLYGON((")
	for i, p := range r {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(trim(p.Lng))
		b.WriteByte(' ')
		b.WriteString(trim(p.Lat))
	}
	b.WriteString("))")
	return b.String()
}

// Contains reports whether the ring encloses the point, using the ray-casting
// algorithm with a half-open rule on the vertical span so that a vertex shared
// by two edges is counted exactly once.
//
// PostGIS is the source of truth in production; this exists so the detection
// rule can be unit-tested without a database, and as the fallback when
// PostGIS is unavailable.
func (r Ring) Contains(p Point) bool {
	inside := false
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		a, b := r[i], r[j]
		if (a.Lat > p.Lat) == (b.Lat > p.Lat) {
			continue // the edge does not straddle the ray
		}
		// Longitude of the edge where it crosses the point's latitude.
		crossing := (b.Lng-a.Lng)*(p.Lat-a.Lat)/(b.Lat-a.Lat) + a.Lng
		if p.Lng < crossing {
			inside = !inside
		}
	}
	return inside
}

// AsValidationError reports whether err is a coordinate validation failure.
func AsValidationError(err error) (*ValidationError, bool) {
	var ve *ValidationError
	ok := errors.As(err, &ve)
	return ve, ok
}

func distinct(r Ring) int {
	seen := make(map[Point]struct{}, len(r))
	for _, p := range r {
		seen[p] = struct{}{}
	}
	return len(seen)
}

// trim formats a coordinate without trailing zeroes or scientific notation.
func trim(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
