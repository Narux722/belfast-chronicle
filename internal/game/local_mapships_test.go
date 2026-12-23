//go:build !core

package game

import (
	"testing"
)

// TestLocal_Map_ShipsOfLayer: with map_ships.json as it comes, the boss drops
// a ship with any rank and the common ones by the engine's, which is more than
// its 20 %; the rarities follow
// their weights (the SR only from the boss).
func TestLocal_Map_ShipsOfLayer(t *testing.T) {
	closeTestActivity(t, 7000) // the plan that doubles 3-4's SRs, while its rotation runs
	template := chapterTemplates[304]
	boss := expeditionTemplates[template.bosses[0]]
	common := expeditionTemplates[template.enemies[0].id]
	if got := released(template, boss, scoreA, 300); got != 300 {
		t.Errorf("boss with A: %d ships in 300 (any rank)", got)
	}
	n := 4000
	want := int(shipChance(common, scoreS))
	if got := released(template, common, scoreS, n); got < n*(want-5)/100 || got > n*(want+5)/100 {
		t.Errorf("common fleet: %d ships in %d (%d %%)", got, n, want)
	}
	byRarity := map[uint32]int{}
	for range n {
		for _, d := range scenarioShipDrop(template, boss, scoreS) {
			byRarity[shipTemplateOf(d.GetId()).Rarity]++
		}
	}
	if byRarity[5] == 0 || byRarity[5] > n*10/100 || byRarity[2] < n*35/100 {
		t.Errorf("the boss's rarities in %d: %v (weights N 45 / R 35 / E 15 / SR 5)", n, byRarity)
	}
}
