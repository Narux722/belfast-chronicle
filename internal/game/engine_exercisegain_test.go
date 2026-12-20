package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Exercise_WinAddsWhatTheFormulaGives: without a build that says
// otherwise, an exercise adds to the commander's season score what
// exerciseGain works out for a win, and nothing for a defeat.
func TestEngine_Exercise_WinAddsWhatTheFormulaGives(t *testing.T) {
	defer extDefaults["exerciseDuelExt"]()()
	state := db.CommanderExercise{CommanderID: 1, FightCount: 3}
	for _, gain := range []uint32{1, 13, 25, 50} {
		if got, err := exerciseDuelExt(nil, state, true, gain, time.Now()); err != nil || got != gain {
			t.Errorf("a win worth %d adds %d (%v)", gain, got, err)
		}
	}
	if got, err := exerciseDuelExt(nil, state, false, 0, time.Now()); err != nil || got != 0 {
		t.Errorf("a defeat adds %d (%v)", got, err)
	}
}
