package game

import (
	"slices"
	"testing"
)

// TestEngine_WeeklyBonus_LeftOut: the random weekly missions never draw
// 7308 "Complete 1 Research Project", which the wiki's list doesn't have.
func TestEngine_WeeklyBonus_LeftOut(t *testing.T) {
	for range 200 {
		if slices.Contains(weeklyBonusDraw(120), 7308) {
			t.Fatal("the weekly draw gave 7308")
		}
	}
}
