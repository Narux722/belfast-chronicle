//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_ClockDisplay_OnlyWithTheClock: the zone a modified game shows
// its clock in reaches it only with server_clock.json on; off, the game
// keeps its own clock whatever the file holds.
func TestLocal_ClockDisplay_OnlyWithTheClock(t *testing.T) {
	display := func(contents string) (any, bool) {
		t.Helper()
		if err := withConfig(t, "server_clock.json", text(contents), func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		var value any
		found := false
		clientSyncRaidsAndMeta(func(table, key, field string, v any) {
			if table == "gameset" && key == "mod_display_utc_offset" {
				value, found = v, true
			}
		}, time.Now())
		return value, found
	}
	if value, found := display(`{"enabled": true, "utc_offset_minutes": -60, "display_utc_offset_minutes": -180}`); !found || value != -180 {
		t.Errorf("clock on: %v %v, expected -180", value, found)
	}
	if value, found := display(`{"enabled": false, "utc_offset_minutes": -60, "display_utc_offset_minutes": -180}`); found {
		t.Errorf("clock off: the game still gets %v", value)
	}
}
