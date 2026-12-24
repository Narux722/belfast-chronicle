package game

import (
	"slices"
	"testing"
)

// TestEngine_OnceStages_GiveTheirCube: the stages of an event played once give the Wisdom
// Cube they show, and 600 coins; the others, no cube.
func TestEngine_OnceStages_GiveTheirCube(t *testing.T) {
	official(t)
	boss := expeditionTemplate{Type: expeditionTypeBoss}
	once, others := 0, 0
	for id, template := range chapterTemplates {
		shows := slices.Contains(template.awards, uint32(itemWisdomCube))
		if !shows && others >= 50 || chapterOilRules()[id].extra {
			continue
		}
		cubes, coins := uint32(0), uint32(0)
		for _, drop := range scenarioDrops(template, boss, scoreS) {
			switch {
			case drop.GetType() == dropTypeItem && drop.GetId() == itemWisdomCube:
				cubes += drop.GetNumber()
			case drop.GetType() == dropTypeResource && drop.GetId() == ResourceGold:
				coins += drop.GetNumber()
			}
		}
		if shows {
			once++
			if cubes != 1 || coins != 600 {
				t.Errorf("stage %d gives %d cubes and %d coins, want 1 and 600", id, cubes, coins)
			}
			continue
		}
		others++
		if cubes != 0 || coins != scenarioBossGold {
			t.Errorf("stage %d gives %d cubes and %d coins, want 0 and %d", id, cubes, coins, scenarioBossGold)
		}
	}
	if once == 0 {
		t.Fatal("no stage shows a cube")
	}
}
