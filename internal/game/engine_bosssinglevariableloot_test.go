package game

import "testing"

// TestEngine_BossSingleVariable_Loot: a won Valley Hospital stage drops a
// campaign boss battle's coins and one or two gear parts, and at times its
// design.
func TestEngine_BossSingleVariable_Loot(t *testing.T) {
	designs := 0
	for range 400 {
		drops := bossSingleVariableLoot(1901001)
		gold, parts := uint32(0), uint32(0)
		for _, drop := range drops {
			switch {
			case drop.GetType() == dropTypeResource && drop.GetId() == ResourceGold:
				gold += drop.GetNumber()
			case researchItems[drop.GetId()].Type == itemTypeDesign:
				designs++
			default:
				parts += drop.GetNumber()
			}
		}
		if gold != scenarioBossGold || parts < 1 || parts > 2 {
			t.Fatalf("drops %v: %d coins and %d parts", drops, gold, parts)
		}
	}
	if designs < 40 || designs > 130 {
		t.Errorf("a design in %d of 400 wins, expected about 80", designs)
	}
}
