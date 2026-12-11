//go:build !core

package game

// The boss rush collaboration for a single player (layer, local_collabbossrush.go).

import "testing"

// TestLocal_CollabDAL_FallsInThreeVictories: with collab_boss_rush.json on
// (clears_per_sector 3) a 7000 HP sector boss falls in 3 of one's own wins
// and not before; off, each win takes 1 HP from it, like the engine.
func TestLocal_CollabDAL_FallsInThreeVictories(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		three  uint32 // the HP left (bossHpRate) after 3 wins
	}{
		{"on", `{"enabled": true, "clears_per_sector": 3}`, 0},
		{"off", `{"enabled": false, "clears_per_sector": 3}`, bossHpRate(7000, 3)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !inProcessApart(t, map[string]*string{"collab_boss_rush.json": text(tc.config)}) {
				return
			}
			if got := bossHpRate(7000, localCollabClears(7000, 3)); got != tc.three {
				t.Errorf("after 3 wins %d is left, expected %d", got, tc.three)
			}
			if tc.three == 0 {
				if got := bossHpRate(7000, localCollabClears(7000, 2)); got == 0 {
					t.Error("with 2 wins the boss already fell")
				}
			}
			if got := localCollabClears(300, 0); got != 0 {
				t.Errorf("without wins it counts %d", got)
			}
		})
	}
}
