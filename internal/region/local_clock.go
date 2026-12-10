//go:build !core

package region

// Local (single-player): the server clock can be moved to another fixed
// offset (entrypoint/clock.go reads server/server_clock.json), so the day,
// the week and the month start at another hour. Everything server-side
// reads the clock from Zone, and the client takes it from the
// monday_0oclock_timestamp it is sent at login (TimeMgr:_SetServerTime_),
// so both move together.
//
// "$ day" (game/local_gmday.go, 2026-12-04) moves it while the server runs:
// the zone is an atomic pointer, read by every request.

import (
	"fmt"
	"math"
	"sync/atomic"
	"time"
)

// SetZone moves the server clock to loc (nil: back to the region's).
func SetZone(loc *time.Location) {
	zoneOverride.Store(loc)
}

// OfficialZone is the region's own clock, whatever SetZone did.
func OfficialZone() *time.Location {
	return zones[current]
}

// baseOffset is server_clock.json's utc_offset_minutes, -1 when the clock
// is the region's own (then "$ day" can't move it).
var baseOffset atomic.Int64

func init() {
	baseOffset.Store(-1 << 40)
}

// SetBaseOffset records server_clock.json's offset, in minutes.
func SetBaseOffset(minutes int) {
	baseOffset.Store(int64(minutes))
}

// ClearBaseOffset forgets it (the official clock runs).
func ClearBaseOffset() {
	baseOffset.Store(-1 << 40)
}

// ClockName is "UTC-1", "UTC+5:30".
func ClockName(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign, minutes = "-", -minutes
	}
	if minutes%60 == 0 {
		return fmt.Sprintf("UTC%s%d", sign, minutes/60)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, minutes/60, minutes%60)
}

// BaseOffset is server_clock.json's offset in minutes; ok is false when the
// official clock runs.
func BaseOffset() (minutes int, ok bool) {
	value := baseOffset.Load()
	return int(value), value != -1<<40
}

// ShiftedZone is the clock at offsetMinutes (named name) moved forward
// shiftSeconds by "$ day": its name says how far ("UTC-1 +2d03:10").
func ShiftedZone(name string, offsetMinutes int, shiftSeconds int64) *time.Location {
	// a zone offset is an int: a shift past 68 years either way stops there
	if shiftSeconds > math.MaxInt32 {
		shiftSeconds = math.MaxInt32
	} else if shiftSeconds < math.MinInt32 {
		shiftSeconds = math.MinInt32
	}
	shift := time.Duration(shiftSeconds) * time.Second
	days := int(shift / (24 * time.Hour))
	rest := shift - time.Duration(days)*24*time.Hour
	label := fmt.Sprintf("%s +%dd%02d:%02d", name, days, int(rest.Hours()), int(rest.Minutes())%60)
	return time.FixedZone(label, offsetMinutes*60+int(shiftSeconds))
}
