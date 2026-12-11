package game

import (
	"slices"
	"testing"
	"time"
)

// TestEngine_World_DailyWeek: a week deals every task of the daily pool
// once, five a day from Monday to Friday and six at the weekend, the same
// for the same commander and week and another for another week.
func TestEngine_World_DailyWeek(t *testing.T) {
	monday := periodStart(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), week)
	var dealt []uint32
	for d := range 7 {
		day := monday.AddDate(0, 0, d)
		deal := worldDailyDeal(1, day)
		if want := worldTaskSettings.dailyNum[d]; uint32(len(deal)) != want {
			t.Errorf("day %d: %d tasks, expected %d", d+1, len(deal), want)
		}
		for _, entry := range deal {
			dealt = append(dealt, entry.task)
		}
	}
	slices.Sort(dealt)
	var pool []uint32
	for _, entry := range worldTaskSettings.dailyPool {
		pool = append(pool, entry.task)
	}
	slices.Sort(pool)
	if !slices.Equal(dealt, pool) {
		t.Errorf("the week dealt %v, the pool is %v", dealt, pool)
	}
	same := worldDailyDeal(1, monday)
	if again := worldDailyDeal(1, monday); !slices.Equal(again, same) {
		t.Error("the same day dealt another hand")
	}
	if next := worldDailyDeal(1, monday.AddDate(0, 0, 7)); slices.Equal(next, same) {
		t.Error("the next week dealt the same Monday")
	}
}

// TestEngine_World_TaskOnce: a story, research or collection task submitted
// before isn't given again; a daily one is.
func TestEngine_World_TaskOnce(t *testing.T) {
	for kind, want := range map[uint32]bool{0: true, 1: false, 4: false, 5: true, 6: true, 7: false} {
		if worldTaskOnce(kind) != want {
			t.Errorf("type %d: once %v, expected %v", kind, !want, want)
		}
	}
}
