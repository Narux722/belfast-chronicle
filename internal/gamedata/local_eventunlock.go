//go:build !core

package gamedata

// Events unlocked from the first day (local, 2026-12-04: to claim
// everything in every event):
// server/event_unlock.json
//
//	{"enabled": true, "days": 60}
//
// moves the start of every window the active rotation opens that many days
// back, its end unchanged (local_rotation.go). The client counts an event's
// day from its table's start (Activity:getDayIndex / getNDay,
// model/vo/activity.lua: DiffDay(start, server time) + 1), and so does the
// server (activityDayIndex): what an event unlocks day by day (login days,
// task phases, "2 rewards a day", minigame stages, the cruise pass' weekly
// tasks) is all there on the first day, to be played and claimed by hand.
// Nothing is handed out. The client gets the windows from `client-tables`:
// regenerate it after changing this file. A missing file
// or "enabled": false keeps the rotation's windows as they were.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ggmolly/belfast/internal/logger"
)

// EventUnlockFile is the file in <region>/server.
const EventUnlockFile = "event_unlock.json"

// EventUnlockDays is eventUnlockDays for the game's stored starts
// (game/local_eventunlockstate.go).
func EventUnlockDays() int { return eventUnlockDays() }

// eventUnlockDays is how many days the rotation's windows start before the
// rotation (0: off).
func eventUnlockDays() int {
	raw, err := os.ReadFile(filepath.Join(RegionDir(), "server", EventUnlockFile))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	var file struct {
		Enabled bool `json:"enabled"`
		Days    int  `json:"days"`
	}
	if err == nil {
		err = DecodeStrict(raw, &file)
	}
	if err == nil && file.Enabled && (file.Days < 0 || file.Days > 3650) {
		err = fmt.Errorf("days %d is outside 0..3650", file.Days)
	}
	if err != nil {
		logOverride("EventUnlock", fmt.Sprintf("%s: %v: this feature stays off", EventUnlockFile, err), logger.LOG_LEVEL_WARN)
		return 0
	}
	if !file.Enabled {
		return 0
	}
	return file.Days
}
