package game

import "testing"

// TestEngine_DropSupport: with the Campaign Drop Support Plan on, the SRs of
// its stages come about twice as often from the boss; the other stages, and
// those with it over, as always.
func TestEngine_DropSupport(t *testing.T) {
	t.Cleanup(extDefaults["enemyShipPickExt"]())
	const plan = 7000
	// the stages of the notes and the SRs they name: every one of their lists
	named := map[uint32][]uint32{
		304: {307011, 307021}, 604: {301141}, 804: {303131}, 1204: {303141}, 1304: {107171}, 1404: {103121}, 1504: {102311}, 1604: {301941},
	}
	for chapter, ships := range named {
		for _, id := range []uint32{chapter, 10000 + chapter} {
			template := chapterTemplates[id]
			if template == nil {
				continue // 15 and 16 have no Hard maps
			}
			if len(dropSupportStages()[id]) == 0 {
				t.Errorf("%d isn't in the plan", id)
			}
			found := 0
			for _, ref := range stageShips(template, rarityOfSR) {
				if shipTemplateOf(ref.id).Rarity != rarityOfSR {
					continue
				}
				if ref.id != ships[0] && ref.id != ships[len(ships)-1] {
					t.Errorf("%d drops the SR %d, which the notes don't name", id, ref.id)
				}
				found++
			}
			if found != len(ships) {
				t.Errorf("%d: %d SRs of %d", id, found, len(ships))
			}
		}
	}

	boss := expeditionTemplates[304000]
	if !boss.isBoss() {
		t.Fatalf("304000 isn't 3-4's boss: %+v", boss)
	}
	const battles = 80000 // some 1 200 SRs without the plan: the ratio is out of the range below once in tens of thousands
	srs := func(chapter uint32) (n int) {
		for range battles {
			for _, drop := range scenarioShipDrop(chapterTemplates[chapter], boss, scoreS) {
				if shipTemplateOf(drop.GetId()).Rarity == rarityOfSR {
					n++
				}
			}
		}
		return n
	}
	closeTestActivity(t, plan)
	before, other := srs(304), srs(404)
	openTestActivity(t, plan, 0)
	after, otherAfter := srs(304), srs(404)
	if ratio := float64(after) / float64(before); ratio < 1.7 || ratio > 2.3 {
		t.Errorf("3-4's SRs in %d battles: %d, and %d with the plan (x%.2f)", battles, before, after, ratio)
	}
	if ratio := float64(otherAfter) / float64(max(other, 1)); other > 0 && (ratio < 0.8 || ratio > 1.25) {
		t.Errorf("4-4, out of the plan: %d and %d", other, otherAfter)
	}
}
