//go:build !core

package game

// Weeks and months saved as instants: a change of the server clock's zone
// ("$ day" moves whole days) does not start them again.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/region"
)

// TestEngine_PeriodsWithChangeOfZone: the week and the month saved with the
// old zone are still today's after moving a day (a Wednesday in the middle of
// the month), and stop being so a week or a month later.
func TestEngine_PeriodsWithChangeOfZone(t *testing.T) {
	previous := gamedata.Zone()
	t.Cleanup(func() { region.SetZone(previous) })
	base := -60
	region.SetZone(region.ShiftedZone(region.ClockName(base), base, 0))
	now, err := time.Parse(time.RFC3339, "2026-12-16T12:00:00Z") // Wednesday
	if err != nil {
		t.Fatal(err)
	}
	theWeek, month := periodStart(now, week).Unix(), startOfMonth(now).Unix()
	if !sameWeekAs(theWeek, now) || !sameMonthAs(month, now) {
		t.Fatal("without a zone change, the saved week or month are not today's")
	}
	region.SetZone(region.ShiftedZone(region.ClockName(base), base, 86400))
	if !sameWeekAs(theWeek, now) || !sameMonthAs(month, now) {
		t.Error("a moved day started the week or the month again")
	}
	if sameWeekAs(theWeek, now.AddDate(0, 0, 7)) || sameMonthAs(month, now.AddDate(0, 1, 0)) {
		t.Error("a week or a month later they are still the same")
	}
	if sameWeekAs(0, now) || sameMonthAs(0, now) {
		t.Error("never saved counts as this period")
	}
}
