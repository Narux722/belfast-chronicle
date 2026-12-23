package game

import "testing"

// TestEngine_BattleGold: a small common fleet drops 14 coins and a large one 21,
// whatever its kind, a medium one 17 or 18; a large cargo fleet 42, a medium one
// 38 or 39, an elite 25.
func TestEngine_BattleGold(t *testing.T) {
	for kind := range uint32(3) {
		small, medium, large := battleGold(expeditionTemplate{Type: 3*kind + 1}), battleGold(expeditionTemplate{Type: 3*kind + 2}), battleGold(expeditionTemplate{Type: 3*kind + 3})
		if small != 14 || medium != 17 && medium != 18 || large != 21 {
			t.Errorf("types %d to %d dropped %d, %d and %d coins", 3*kind+1, 3*kind+3, small, medium, large)
		}
	}
	if got := battleGold(expeditionTemplate{Type: expeditionTypeCargoLarge}); got != 42 {
		t.Errorf("a large cargo fleet dropped %d coins, expected 42", got)
	}
	if got := battleGold(expeditionTemplate{Type: expeditionTypeElite}); got != 25 {
		t.Errorf("an elite fleet dropped %d coins, expected 25", got)
	}
	for range 50 {
		if got := battleGold(expeditionTemplate{Type: expeditionTypeCargoMedium}); got != 38 && got != 39 {
			t.Fatalf("a medium cargo fleet dropped %d coins, expected 38 or 39", got)
		}
	}
}
