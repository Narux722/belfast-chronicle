//go:build !core

package entrypoint

// Server clock (local, single-player): <data dir>/<region>/server/server_clock.json
// moves the server's day start to another hour by giving the server clock
// another fixed UTC offset:
//
//	{"enabled": true, "utc_offset_minutes": -60}
//
// -60 is UTC-1: the day (daily missions, Daily Raids, every daily count)
// starts at 01:00 UTC, 22:00 in Uruguay (UTC-3); the week on Monday at that
// hour and the month on the 1st. The official EN clock is UTC-7 (-420).
// Read once at start, before anything else, by every command (the server,
// events check...). Moving the clock forward starts the new day at once:
// what was stored for the old day is behind the new one. A missing file or
// "enabled": false keeps the official clock; an unreadable one too, logged.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/region"
)

const serverClockFile = "server_clock.json"

type serverClockConfig struct {
	Enabled          bool `json:"enabled"`
	UTCOffsetMinutes *int `json:"utc_offset_minutes"`
	// DayShiftSeconds is what "$ dia" moved the clock forward, added to
	// the offset (game/local_gmday.go): each "$ dia" starts the next day
	// at once
	DayShiftSeconds int64 `json:"day_shift_seconds,omitempty"`
	// DisplayUTCOffsetMinutes is the zone the client's clock shows; the game
	// package reads it
	DisplayUTCOffsetMinutes *int `json:"display_utc_offset_minutes,omitempty"`
}

// loadServerClock applies server_clock.json to the region's clock.
func loadServerClock() {
	region.SetZone(nil)
	region.ClearBaseOffset()
	path := filepath.Join(gamedata.RegionDir(), "server", serverClockFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	log := logger.WithFields("ServerClock", logger.FieldValue("file", serverClockFile))
	var config serverClockConfig
	if err == nil {
		err = gamedata.DecodeStrict(raw, &config)
	}
	if err == nil && config.Enabled && config.UTCOffsetMinutes == nil {
		err = errors.New("utc_offset_minutes is missing")
	}
	if err == nil && config.UTCOffsetMinutes != nil && (*config.UTCOffsetMinutes < -12*60 || *config.UTCOffsetMinutes > 14*60) {
		err = fmt.Errorf("utc_offset_minutes %d is outside -720..840", *config.UTCOffsetMinutes)
	}
	if err != nil {
		log.Warn(fmt.Sprintf("%v: the official clock stays (%s)", err, region.OfficialZone()))
		return
	}
	if !config.Enabled {
		return
	}
	offset := *config.UTCOffsetMinutes
	// local: a test server can move its own day (BELFAST_CLOCK_OFFSET_MINUTES,
	// prueba\iniciar-prueba.bat) to try a day change now, without touching
	// the shared server_clock.json
	if raw := os.Getenv("BELFAST_CLOCK_OFFSET_MINUTES"); raw != "" {
		if minutes, err := strconv.Atoi(raw); err == nil && minutes >= -12*60 && minutes <= 14*60 {
			log.Warn(fmt.Sprintf("BELFAST_CLOCK_OFFSET_MINUTES %d replaces utc_offset_minutes %d (tests only)", minutes, offset))
			offset = minutes
		}
	}
	zone := time.FixedZone(offsetName(offset), offset*60)
	// local: the days "$ dia" moved forward (game/local_gmday.go)
	if config.DayShiftSeconds != 0 {
		zone = region.ShiftedZone(offsetName(offset), offset, config.DayShiftSeconds)
	}
	region.SetBaseOffset(offset)
	region.SetZone(zone)
	start := time.Date(2000, 1, 1, 0, 0, 0, 0, zone).UTC()
	log.Info(fmt.Sprintf("server clock %s instead of %s: the day starts at %s UTC", zone, region.OfficialZone(), start.Format("15:04")))
}

// offsetName is "UTC-1", "UTC+5:30".
func offsetName(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign, minutes = "-", -minutes
	}
	if minutes%60 == 0 {
		return fmt.Sprintf("UTC%s%d", sign, minutes/60)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, minutes/60, minutes%60)
}

// localServerClock reads server_clock.json once the region is set (the
// root command's hook; err is region.Set's).
func localServerClock(err error) error {
	if err != nil {
		return err
	}
	loadServerClock()
	return nil
}
