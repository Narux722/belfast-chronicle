//go:build !core

package gamedata

// The period of a rotation: the stretch of the game's history it stands
// for. The rotations of the file follow one another by the release dates of
// their events (official_start), so a rotation's period runs from the
// release of its first event to the eve of the first event of the rotation
// that comes next. The rotation's shop sells the packs that came out in that
// period (game/local_shopscheme.go).
//
// The windows of the activities don't say it: the client keeps the rows of
// an event's last run, so an event released in 2022 lives in the rows of its
// 2025 rerun, and the rows of the runs the client dropped have no window at
// all.

import (
	"time"
)

// A rotation with no later one ends where its own activities do, and no
// sooner than this long after its last release.
const lastRotationTail = 30 * 24 * time.Hour

// RotationPeriod is the period of rotation among the rotations of config:
// start is the day its first event was released and end the day the next
// rotation's first event was, which is no longer part of it (start <= t <
// end). The next rotation is the one whose first release follows this one's,
// whatever the order of the file. ok is false when the rotation has neither
// a release date nor an activity with a dated window.
func RotationPeriod(config RotationConfig, rotation RotationEntry) (start, end time.Time, ok bool) {
	first, last, dated := rotationReleases(rotation)
	if !dated {
		// no release dates: the stretch its activities' own windows cover
		start, end, ok = rotationWindows(rotation, time.Time{})
		return start, dayAfter(end), ok
	}
	for _, other := range config.Rotations {
		next, _, dated := rotationReleases(other)
		if dated && next.After(first) && (end.IsZero() || next.Before(end)) {
			end = next
		}
	}
	if end.IsZero() {
		end = last.Add(lastRotationTail)
		if _, windows, ok := rotationWindows(rotation, first); ok && windows.After(end) {
			end = windows
		}
		end = dayAfter(end)
	}
	return first, end, true
}

// dayAfter is the start of the day after t's.
func dayAfter(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
}

// rotationReleases are the first and the last release dates of a rotation's
// events; ok false when none has one.
func rotationReleases(rotation RotationEntry) (first, last time.Time, ok bool) {
	for _, event := range rotation.Events {
		if event.OfficialStart == "" {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, event.OfficialStart, Zone())
		if err != nil {
			continue
		}
		if !ok || day.Before(first) {
			first = day
		}
		if !ok || day.After(last) {
			last = day
		}
		ok = true
	}
	return first, last, ok
}

// rotationWindows is the stretch the official windows of a rotation's
// activities cover (the data dir plus the overlay, before the rotation
// reopens them): the earliest start and the latest end among those that
// start on or after from. Windows longer than a year (systems) don't count.
func rotationWindows(rotation RotationEntry, from time.Time) (start, end time.Time, ok bool) {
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
		for _, id := range event.Activities {
			window := official[id].Time
			if window.Start.IsZero() || window.End.IsZero() || window.End.Sub(window.Start) > 365*24*time.Hour || window.Start.Before(from) {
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
	return start, end, ok
}
