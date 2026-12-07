//go:build !core

package gamedata

// The period of a rotation (local, 2026-11-30): from
// the start of its first event to the end of its last one, by the official
// windows of its activities (the data dir plus the overlay, before the
// rotation reopens them). The rotation's shop sells the packs of that whole
// period (game/shopscheme.go).

import (
	"time"
)

// RotationPeriod is a rotation's official period; ok false when none of its
// activities has a dated window. Windows longer than a year (systems) don't
// count.
func RotationPeriod(rotation RotationEntry) (start, end time.Time, ok bool) {
	raw, err := rawFile("activity_template")
	if err != nil {
		return start, end, false
	}
	if overlay := overlayRule("activity_template"); overlay != nil {
		if raw, _, _, err = applyRules("activity_template", raw, []Rule{*overlay}); err != nil {
			return start, end, false
		}
	}
	official, err := decodeWindows(raw)
	if err != nil {
		return start, end, false
	}
	for _, event := range rotation.Events {
		if event.OfficialStart != "" {
			if day, err := time.ParseInLocation(time.DateOnly, event.OfficialStart, Zone()); err == nil && (!ok || day.Before(start)) {
				start, ok = day, true
			}
		}
		for _, id := range event.Activities {
			window := official[id].Time
			if window.Start.IsZero() || window.End.IsZero() || window.End.Sub(window.Start) > 365*24*time.Hour {
				continue
			}
			if !ok || window.Start.Before(start) {
				start = window.Start
			}
			if window.End.After(end) {
				end = window.End
			}
			ok = true
		}
	}
	if ok && end.Before(start) {
		end = start
	}
	return start, end, ok
}
