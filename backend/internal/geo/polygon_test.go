package geo

import (
	"strings"
	"testing"
)

// The square used across these tests, in [lat, lng] wire order.
func square() [][]float64 {
	return [][]float64{
		{37.7749, -122.4194},
		{37.7849, -122.4194},
		{37.7849, -122.4094},
		{37.7749, -122.4094},
		{37.7749, -122.4194},
	}
}

func TestParseRingAcceptsClosedSquare(t *testing.T) {
	ring, err := ParseRing(square())
	if err != nil {
		t.Fatalf("ParseRing() returned %v, want nil", err)
	}
	if len(ring) != 5 {
		t.Fatalf("len(ring) = %d, want 5", len(ring))
	}
	if ring[0] != ring[len(ring)-1] {
		t.Error("parsed ring is not closed")
	}
}

func TestParseRingRejectsOpenRing(t *testing.T) {
	open := square()[:4]

	_, err := ParseRing(open)

	ve, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("ParseRing() returned %v, want a *ValidationError", err)
	}
	if !strings.Contains(ve.Error(), "not closed") {
		t.Errorf("error = %q, want it to mention the ring is not closed", ve.Error())
	}
}

func TestParseRingRejectsTooFewPoints(t *testing.T) {
	triangle := [][]float64{{0, 0}, {1, 1}, {0, 0}}

	_, err := ParseRing(triangle)

	ve, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("ParseRing() returned %v, want a *ValidationError", err)
	}
	if !strings.Contains(ve.Error(), "at least 4 points") {
		t.Errorf("error = %q, want it to mention the 4 point minimum", ve.Error())
	}
}

func TestParseRingRejectsOutOfRangeCoordinates(t *testing.T) {
	tests := map[string]struct {
		raw  [][]float64
		want string
	}{
		"latitude above 90": {
			raw:  [][]float64{{137.7849, -122.41}, {37.78, -122.41}, {37.78, -122.40}, {137.7849, -122.41}},
			want: "latitude 137.7849 is outside -90 to 90",
		},
		"longitude below -180": {
			raw:  [][]float64{{37.77, -222.4}, {37.78, -122.41}, {37.78, -122.40}, {37.77, -222.4}},
			want: "longitude -222.4 is outside -180 to 180",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ParseRing(tc.raw)

			ve, ok := AsValidationError(err)
			if !ok {
				t.Fatalf("ParseRing() returned %v, want a *ValidationError", err)
			}
			if !strings.Contains(ve.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", ve.Error(), tc.want)
			}
		})
	}
}

func TestParseRingRejectsDegenerateRing(t *testing.T) {
	// Four points, but only two distinct corners: no enclosed area.
	line := [][]float64{{0, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 0}}

	if _, err := ParseRing(line); err == nil {
		t.Fatal("ParseRing() returned nil, want an error for a zero-area ring")
	}
}

func TestToWKTSwapsToLongitudeFirst(t *testing.T) {
	ring, err := ParseRing(square())
	if err != nil {
		t.Fatalf("ParseRing() returned %v", err)
	}

	got := ring.ToWKT()

	const want = "POLYGON((-122.4194 37.7749, -122.4194 37.7849, " +
		"-122.4094 37.7849, -122.4094 37.7749, -122.4194 37.7749))"
	if got != want {
		t.Errorf("ToWKT() =\n  %s\nwant\n  %s", got, want)
	}
}

func TestContains(t *testing.T) {
	ring, err := ParseRing(square())
	if err != nil {
		t.Fatalf("ParseRing() returned %v", err)
	}

	tests := map[string]struct {
		point Point
		want  bool
	}{
		"centre":                 {Point{37.7799, -122.4144}, true},
		"west of the square":     {Point{37.7799, -122.4294}, false},
		"east of the square":     {Point{37.7799, -122.3994}, false},
		"north of the square":    {Point{37.7949, -122.4144}, false},
		"south of the square":    {Point{37.7649, -122.4144}, false},
		"just inside the corner": {Point{37.77491, -122.41939}, true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := ring.Contains(tc.point); got != tc.want {
				t.Errorf("Contains(%v) = %v, want %v", tc.point, got, tc.want)
			}
		})
	}
}

// A concave shape is where a naive even-odd implementation that mishandles
// shared vertices tends to break, so it gets its own case.
func TestContainsConcavePolygon(t *testing.T) {
	// An L shape occupying the lower-left and lower-right of a 4x4 box.
	ring, err := ParseRing([][]float64{
		{0, 0}, {0, 4}, {2, 4}, {2, 2}, {4, 2}, {4, 0}, {0, 0},
	})
	if err != nil {
		t.Fatalf("ParseRing() returned %v", err)
	}

	if !ring.Contains(Point{Lat: 1, Lng: 1}) {
		t.Error("Contains() = false for a point in the lower arm, want true")
	}
	if ring.Contains(Point{Lat: 3, Lng: 3}) {
		t.Error("Contains() = true for a point in the notch, want false")
	}
}

func TestValidatePosition(t *testing.T) {
	if err := ValidatePosition(37.7849, -122.4194); err != nil {
		t.Errorf("ValidatePosition() returned %v, want nil", err)
	}
	if err := ValidatePosition(91, 0); err == nil {
		t.Error("ValidatePosition(91, 0) returned nil, want an error")
	}
	if err := ValidatePosition(0, 181); err == nil {
		t.Error("ValidatePosition(0, 181) returned nil, want an error")
	}
}
