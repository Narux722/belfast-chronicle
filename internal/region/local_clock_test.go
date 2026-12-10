//go:build !core

package region

import (
	"math"
	"testing"
	"time"
)

// "$ day" moves the clock by whole days; the zone it makes keeps the base
// offset plus the shift, and a shift no zone offset can hold stops at the
// largest one (68 years) instead of wrapping around.
func TestLocal_ShiftedZone(t *testing.T) {
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name          string
		offsetMinutes int
		shiftSeconds  int64
		wantOffset    int
	}{
		{"no shift", -60, 0, -3600},
		{"two days", -60, 2 * 86400, -3600 + 2*86400},
		{"back one day", 0, -86400, -86400},
		{"past what an offset holds", 0, math.MaxInt64, math.MaxInt32},
		{"before what an offset holds", 0, math.MinInt64, math.MinInt32},
	}
	for _, c := range cases {
		_, offset := at.In(ShiftedZone("UTC-1", c.offsetMinutes, c.shiftSeconds)).Zone()
		if offset != c.wantOffset {
			t.Errorf("%s: offset %d, want %d", c.name, offset, c.wantOffset)
		}
	}
	if name, _ := at.In(ShiftedZone("UTC-1", -60, 2*86400+3*3600+600)).Zone(); name != "UTC-1 +2d03:10" {
		t.Errorf("zone name %q", name)
	}
}
