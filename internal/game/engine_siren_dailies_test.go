package game

import (
	"testing"
	"time"
)

// TestEngine_Siren_DailiesTheDayAfter: the daily tasks open with 4-6 (2305) and
// the first ones come the day after, not the days before it nor that same day,
// whether or not the world was asked before; a world without that task in its
// list gets them as before.
func TestEngine_Siren_DailiesTheDayAfter(t *testing.T) {
	official(t)
	day := startOfDay(time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)) // a Wednesday
	hour := func(n, h int) time.Time { return day.AddDate(0, 0, n).Add(time.Duration(h) * time.Hour) }
	const last = 2305
	if worldTasks[last].CompleteStage == 0 || !worldSystemOpen(worldSystemDailyTask, worldTasks[last].CompleteStage) || worldSystemOpen(worldSystemDailyTask, worldTasks[last].CompleteStage-1) {
		t.Fatalf("the dailies don't open with task %d", last)
	}
	for _, askedBefore := range []bool{true, false} {
		state := &worldState{MapID: 2, ActivateTime: 1, Count: worldCountInfo{Activations: 1, Progress: 90}}
		if askedBefore {
			state.dailyOffer(1, hour(-3, 10))
		}
		state.Count.Progress = 100
		state.Tasks = []worldTask{{ID: 2304, AcceptTime: 1, SubmitTime: uint32(hour(-2, 10).Unix()), Progress: 1}, {ID: last, AcceptTime: 1, SubmitTime: uint32(hour(0, 15).Unix()), Progress: 1}}
		state.dailyOffer(1, hour(0, 16))
		if n := len(state.Daily.Tasks); n != 0 {
			t.Errorf("asked before %v: %d dailies the day 4-6 is finished", askedBefore, n)
		}
		state.dailyOffer(1, hour(1, 1))
		if n, want := len(state.Daily.Tasks), len(worldDailyDeal(1, hour(1, 1))); n == 0 || n > want {
			t.Errorf("asked before %v: %d dailies the day after, at most %d are dealt", askedBefore, n, want)
		}
	}
	state := &worldState{MapID: 2, ActivateTime: 1, Count: worldCountInfo{Activations: 1, Progress: 100}}
	state.dailyOffer(1, hour(0, 16))
	if len(state.Daily.Tasks) == 0 {
		t.Error("a world without the task has no dailies")
	}
}
