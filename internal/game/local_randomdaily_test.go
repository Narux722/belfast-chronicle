//go:build !core

package game

import "testing"

// TestLocal_Missions_OnRandomPerDay: off, the layer leaves the engine's one
// random mission per day; on (random_daily_tasks.json), it gives per_day.
func TestLocal_Missions_OnRandomPerDay(t *testing.T) {
	withValue(t, &randomDailySettings, randomDailyConfig{})
	if got := localRandomDailyPerDay(randomDailyPerDay); got != 1 {
		t.Errorf("layer off: %d per day, the engine gives 1", got)
	}
	withValue(t, &randomDailySettings, randomDailyConfig{on: true, perDay: 3})
	if got := localRandomDailyPerDay(randomDailyPerDay); got != 3 {
		t.Errorf("layer on: %d per day, expected 3", got)
	}
}
