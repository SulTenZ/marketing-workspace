package events

import (
	"testing"
	"time"
)

// Vektor berasal dari kalender islamic-civil ICU (Unicode CLDR), bukan dari kode ini.
func TestHijriVectors(t *testing.T) {
	for day, want := range map[string][3]int{
		"2000-01-01": {1420, 9, 24},
		"2024-02-29": {1445, 8, 19},
		"2026-06-16": {1447, 12, 30},
		"2026-06-17": {1448, 1, 1},
		"2026-12-31": {1448, 7, 21},
		"2027-01-01": {1448, 7, 22},
		"2027-02-07": {1448, 8, 29},
		"2027-02-08": {1448, 9, 1},
		"2027-06-06": {1449, 1, 1},
	} {
		at, _ := time.Parse(time.DateOnly, day)
		if y, m, d := hijri(at); [3]int{y, m, d} != want {
			t.Errorf("%s: %d-%d-%d, ingin %v", day, y, m, d, want)
		}
	}
}
