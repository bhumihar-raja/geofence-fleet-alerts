package store

import "testing"

// diffZones is the heart of entry/exit detection: everything else in the
// location path is storage. These cases cover it without a database.

func zones(ids ...string) []zone {
	out := make([]zone, 0, len(ids))
	for _, id := range ids {
		out = append(out, zone{id: id, name: "zone " + id, category: "delivery_zone"})
	}
	return out
}

func idsOf(zs []zone) []string {
	out := make([]string, 0, len(zs))
	for _, z := range zs {
		out = append(out, z.id)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDiffZones(t *testing.T) {
	tests := map[string]struct {
		previous    []zone
		current     []zone
		wantEntered []string
		wantExited  []string
	}{
		"first fix inside a zone": {
			previous:    zones(),
			current:     zones("geo_a"),
			wantEntered: []string{"geo_a"},
			wantExited:  nil,
		},
		"still inside the same zone emits nothing": {
			previous:    zones("geo_a"),
			current:     zones("geo_a"),
			wantEntered: nil,
			wantExited:  nil,
		},
		"leaving a zone": {
			previous:    zones("geo_a"),
			current:     zones(),
			wantEntered: nil,
			wantExited:  []string{"geo_a"},
		},
		"crossing from one zone straight into another": {
			previous:    zones("geo_a"),
			current:     zones("geo_b"),
			wantEntered: []string{"geo_b"},
			wantExited:  []string{"geo_a"},
		},
		"overlapping zones: enter one while staying in another": {
			previous:    zones("geo_a"),
			current:     zones("geo_a", "geo_b"),
			wantEntered: []string{"geo_b"},
			wantExited:  nil,
		},
		"never inside anything": {
			previous:    zones(),
			current:     zones(),
			wantEntered: nil,
			wantExited:  nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			entered, exited := diffZones(tc.previous, tc.current)

			if !equal(idsOf(entered), tc.wantEntered) {
				t.Errorf("entered = %v, want %v", idsOf(entered), tc.wantEntered)
			}
			if !equal(idsOf(exited), tc.wantExited) {
				t.Errorf("exited = %v, want %v", idsOf(exited), tc.wantExited)
			}
		})
	}
}
