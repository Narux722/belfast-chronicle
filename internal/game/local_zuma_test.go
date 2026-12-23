//go:build !core

package game

import (
	"slices"
	"testing"
)

// TestLocal_Zuma_ThatGivesEachRound: zuma.json says what each round of the
// Youkai Resort's Zuma gives (4990): the story ones, the exclusive one, the
// invitation and the score steps.
func TestLocal_Zuma_ThatGivesEachRound(t *testing.T) {
	config := openFrom(t, 4990, activityTypeZuma, 3)
	rules := zumaRulesOf(config)
	for _, id := range append(append(slices.Clone(rules.story), rules.exclusiveDrop, rules.invitation), rules.scores[0][1], rules.scores[7][1]) {
		if len(localZumaDrops(id, zumaDrops()[id])) == 0 {
			t.Errorf("nothing says what drop %d gives", id)
		}
	}
}
