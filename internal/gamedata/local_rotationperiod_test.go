//go:build !core

package gamedata

// A rotation's period: from the premiere of its first event to the eve of
// the premiere of the next rotation's first event. The activities' rows do
// not say it (the client keeps those of the last run).

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/region"
)

func rotationOfTest(id string, events ...RotationEvent) RotationEntry {
	return RotationEntry{ID: id, Events: events}
}

func premiere(day string, activities ...uint32) RotationEvent {
	return RotationEvent{Name: "event of " + day, OfficialStart: day, Activities: activities}
}

func day(t *testing.T, text string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, text, Zone())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// dataWithActivities leaves an activity_template with those rows in a
// temporary data folder.
func dataWithActivities(t *testing.T, rows string) {
	t.Helper()
	dir := t.TempDir()
	tables := filepath.Join(dir, region.Current(), "ShareCfg")
	if err := os.MkdirAll(tables, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tables, "activity_template.json"), []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
}

// TestLocal_PeriodOfTheRotation_UntilTheEveOfTheNext: the period starts on
// the day of the first premiere and ends at the start of the day of the
// first premiere of the rotation that follows, wherever it is in the file.
// Neither the late premiere of an event of the rotation itself nor the rows
// of a rerun years later move it.
func TestLocal_PeriodOfTheRotation_UntilTheEveOfTheNext(t *testing.T) {
	// row 5796 is that of the 2025 rerun of an event the first rotation plays at
	// its 2022 premiere
	dataWithActivities(t, `{"5796": {"id": 5796, "type": 2, "time": ["timer", [[2025, 2, 6], [0, 0, 0]], [[2025, 2, 19], [23, 59, 59]]]}}`)
	config := RotationConfig{Rotations: []RotationEntry{
		rotationOfTest("second", premiere("2022-11-24"), premiere("2023-05-18")),
		rotationOfTest("third", premiere("2023-05-25")),
		rotationOfTest("first", premiere("2022-08-18", 5796), premiere("2022-07-21"), premiere("2022-11-17")),
	}}
	cases := []struct{ id, from, until string }{
		{"first", "2022-07-21", "2022-11-24"},
		{"second", "2022-11-24", "2023-05-25"},
	}
	for _, tc := range cases {
		rotation, _ := config.Find(tc.id)
		from, until, ok := RotationPeriod(config, rotation)
		if !ok || !from.Equal(day(t, tc.from)) || !until.Equal(day(t, tc.until)) {
			t.Errorf("%s: %s to %s (ok %v), wanted %s to %s", tc.id, from.Format(time.DateOnly), until.Format(time.DateOnly), ok, tc.from, tc.until)
		}
	}
	// the edges: the first day goes in whole; the next premiere's no longer does
	first, _ := config.Find("first")
	from, until, _ := RotationPeriod(config, first)
	inside := func(instant time.Time) bool { return !instant.Before(from) && instant.Before(until) }
	for text, wants := range map[string]bool{
		"2022-07-20 23:59:59": false,
		"2022-07-21 00:00:00": true,
		"2022-11-23 23:59:59": true,
		"2022-11-24 00:00:00": false,
		"2025-02-06 00:00:00": false, // the rerun's day
	} {
		instant, err := time.ParseInLocation(time.DateTime, text, Zone())
		if err != nil {
			t.Fatal(err)
		}
		if inside(instant) != wants {
			t.Errorf("%s inside the period: %v, wanted %v", text, inside(instant), wants)
		}
	}
}

// TestLocal_PeriodOfTheRotation_Last: the rotation without another after it
// ends with its own activities' windows, and never before 30 days after its
// last premiere. A window that starts before the period does not count, nor
// one of more than a year (a system).
func TestLocal_PeriodOfTheRotation_Last(t *testing.T) {
	dataWithActivities(t, `{
		"1": {"id": 1, "type": 2, "time": ["timer", [[2026, 11, 24], [0, 0, 0]], [[2027, 1, 6], [23, 59, 59]]]},
		"2": {"id": 2, "type": 54, "time": ["timer", [[2026, 8, 1], [0, 0, 0]], [[2027, 3, 31], [23, 59, 59]]]},
		"3": {"id": 3, "type": 2, "time": ["timer", [[2026, 9, 1], [0, 0, 0]], [[2028, 9, 1], [0, 0, 0]]]},
		"4": {"id": 4, "type": 2, "time": "stop"}
	}`)
	previous := rotationOfTest("anterior", premiere("2026-04-17"))
	last := rotationOfTest("ultima", premiere("2026-08-13", 2, 3, 4), premiere("2026-11-24", 1))
	config := RotationConfig{Rotations: []RotationEntry{previous, last}}
	from, until, ok := RotationPeriod(config, last)
	if !ok || !from.Equal(day(t, "2026-08-13")) || !until.Equal(day(t, "2027-01-07")) {
		t.Errorf("with windows: %s to %s (ok %v), wanted 2026-08-13 to 2027-01-07", from.Format(time.DateOnly), until.Format(time.DateOnly), ok)
	}
	// without windows of its own: 30 days after the last premiere, that whole day
	single := rotationOfTest("ultima", premiere("2026-08-13", 4), premiere("2026-11-24"))
	config = RotationConfig{Rotations: []RotationEntry{previous, single}}
	if _, until, ok := RotationPeriod(config, single); !ok || !until.Equal(day(t, "2026-12-25")) {
		t.Errorf("without windows: until %s (ok %v), wanted 2026-12-25", until.Format(time.DateOnly), ok)
	}
}

// TestLocal_PeriodOfTheRotation_WithoutPremieres: a rotation without premiere
// dates takes what its activities' windows cover; without either it has no
// period.
func TestLocal_PeriodOfTheRotation_WithoutPremieres(t *testing.T) {
	dataWithActivities(t, `{
		"1": {"id": 1, "type": 2, "time": ["timer", [[2024, 5, 16], [0, 0, 0]], [[2024, 6, 12], [23, 59, 59]]]},
		"2": {"id": 2, "type": 2, "time": ["timer", [[2024, 7, 25], [0, 0, 0]], [[2024, 8, 28], [23, 59, 59]]]},
		"3": {"id": 3, "type": 2, "time": "stop"}
	}`)
	withoutDates := rotationOfTest("a", RotationEvent{Name: "one", Activities: []uint32{1, 2, 3}})
	config := RotationConfig{Rotations: []RotationEntry{withoutDates, rotationOfTest("b", premiere("2030-01-01"))}}
	from, until, ok := RotationPeriod(config, withoutDates)
	if !ok || !from.Equal(day(t, "2024-05-16")) || !until.Equal(day(t, "2024-08-29")) {
		t.Errorf("by windows: %s to %s (ok %v), wanted 2024-05-16 to 2024-08-29", from.Format(time.DateOnly), until.Format(time.DateOnly), ok)
	}
	empty := rotationOfTest("c", RotationEvent{Name: "nothing", Activities: []uint32{3}})
	if _, _, ok := RotationPeriod(config, empty); ok {
		t.Error("a rotation without premieres or windows has no period")
	}
}

// TestLocal_PeriodOfTheRotation_PremieresEqual: two rotations that start on
// the same day do not take each other as the next one.
func TestLocal_PeriodOfTheRotation_PremieresEqual(t *testing.T) {
	dataWithActivities(t, `{}`)
	a := rotationOfTest("a", premiere("2024-05-21"))
	b := rotationOfTest("b", premiere("2024-05-21"))
	c := rotationOfTest("c", premiere("2024-08-29"))
	config := RotationConfig{Rotations: []RotationEntry{a, b, c}}
	for _, rotation := range []RotationEntry{a, b} {
		if _, until, ok := RotationPeriod(config, rotation); !ok || !until.Equal(day(t, "2024-08-29")) {
			t.Errorf("%s: until %s (ok %v), wanted 2024-08-29", rotation.ID, until.Format(time.DateOnly), ok)
		}
	}
}
