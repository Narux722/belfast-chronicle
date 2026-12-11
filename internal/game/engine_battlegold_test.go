package game

import "testing"

// TestEngine_BattleGold: a common fleet drops scenarioGold coins, a large
// cargo fleet 42, a medium one 38 or 39, an elite 13.
func TestEngine_BattleGold(t *testing.T) {
	if got := battleGold(expeditionTemplate{Type: 1}); got != scenarioGold {
		t.Errorf("a small fleet dropped %d coins, expected %d", got, scenarioGold)
	}
	if got := battleGold(expeditionTemplate{Type: expeditionTypeCargoLarge}); got != 42 {
		t.Errorf("a large cargo fleet dropped %d coins, expected 42", got)
	}
	if got := battleGold(expeditionTemplate{Type: expeditionTypeElite}); got != 13 {
		t.Errorf("an elite fleet dropped %d coins, expected 13", got)
	}
	for range 50 {
		if got := battleGold(expeditionTemplate{Type: expeditionTypeCargoMedium}); got != 38 && got != 39 {
			t.Fatalf("a medium cargo fleet dropped %d coins, expected 38 or 39", got)
		}
	}
}
