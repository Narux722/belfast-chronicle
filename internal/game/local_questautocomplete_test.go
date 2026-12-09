//go:build !core

package game

import "testing"

func questsJSON(lax bool) *string {
	if lax {
		return text(`{"enabled": true, "live_counters": true, "derived": true, "manual_autocomplete": true, "lax_counts": true}`)
	}
	return text(`{"enabled": true, "live_counters": true, "derived": true, "manual_autocomplete": true, "lax_counts": false}`)
}

// TestLocal_Missions_LaxCount: with lax_counts, 1026 counts the stars of
// every map and 1027 the ships with any Limit Break; without the option,
// like the engine (TestEngine_Missions_StarsAndLimitBreak).
func TestLocal_Missions_LaxCount(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"quests.json": questsJSON(false)}) {
			return
		}
		got := missionsM10(t)
		if got != [4]uint32{3, 2, 1, 1} {
			t.Errorf("1026, 1027 x3: %v; the official game counts [3 2 1 1] (normal campaign stars; LB1+, LB2+, LB3)", got)
		}
	})
	t.Run("on", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"quests.json": questsJSON(true)}) {
			return
		}
		got := missionsM10(t)
		if got[0] != 6 || got[1] != 2 || got[2] != 2 || got[3] != 2 {
			t.Errorf("lax_counts: %v; as before, [6 2 2 2]", got)
		}
	})
}
