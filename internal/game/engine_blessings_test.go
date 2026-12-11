package game

import "testing"

// TestEngine_Blessings: a statue's blessings open at 10, 30, 70 and 120
// draws of its pool, its fifth with the other four; a commander with no
// draws has none.
func TestEngine_Blessings(t *testing.T) {
	if len(guardianConfigs()) != 15 {
		t.Fatalf("%d blessings in guardian_template, expected 15", len(guardianConfigs()))
	}
	for _, c := range []struct {
		drawn map[uint32]uint32
		want  uint32
	}{
		{nil, 0},
		{map[uint32]uint32{17: 9}, 0},
		{map[uint32]uint32{17: 10}, 1},
		{map[uint32]uint32{17: 119, 18: 30}, 5},
		{map[uint32]uint32{17: 120, 18: 30}, 7},
		{map[uint32]uint32{17: 120, 18: 120, 19: 120}, 15},
	} {
		if got := blessingsUnlocked(c.drawn); got != c.want {
			t.Errorf("draws %v: %d blessings, expected %d", c.drawn, got, c.want)
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	s := &questState{ctx: t.Context(), queries: game.DB.Queries, commanderID: c.ID}
	if got, ok, err := s.blessingsProgress(taskConfigs[19887]); err != nil || !ok || got != 0 {
		t.Errorf("19887 without draws: %d, %v, %v", got, ok, err)
	}
}
