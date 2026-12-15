//go:build !core

package game

import "testing"

// TestLocal_EventPT_ItemPT: the Tempesta events count their PT as a virtual
// item (activity_event_pt type 8: 66111 for the Corridor of Fog, whose maps
// name it through PT_ACT 51607). The formula pays that item like a resource
// PT, by the chapter's place among the event's chapters, and the larger of it
// and the official boss row x table_multiplier is given.
func TestLocal_EventPT_ItemPT(t *testing.T) {
	if !withRotationOf(t, 51601, "2026-11-29") {
		return
	}
	now := dayShop
	settings := eventPTSettings()
	if !settings.on {
		t.Fatal("the real event_pt.json is off")
	}
	first := chapterTemplates[2070001]
	if first == nil {
		t.Fatal("no chapter 2070001 (T1 of Tempesta and the Corridor of Fog)")
	}
	pt, tier := chapterPT(first, now)
	if pt != (eventPT{dropTypeVItem, 66111}) {
		t.Fatalf("T1's PT is %+v, expected the virtual item 66111", pt)
	}
	if tier != 1 {
		t.Errorf("T1's place is %d, expected 1", tier)
	}
	if _, sixth := chapterPT(chapterTemplates[2070006], now); sixth != 6 {
		t.Errorf("T6's place is %d, expected 6", sixth)
	}
	held := func(expedition uint32, boss bool) uint32 {
		for _, drop := range eventPTBattleDrops(first, expedition, boss, now) {
			if drop.GetType() == dropTypeVItem && drop.GetId() == 66111 {
				return drop.GetNumber()
			}
		}
		return 0
	}
	common := uint32(settings.base * settings.multiplier)
	boss := max(uint32(settings.base*settings.multiplier*settings.bossMultiplier), uint32(30*settings.tableMultiplier+0.5))
	if got := held(0, false); got != common {
		t.Errorf("T1 common enemy: %d of 66111, expected %d", got, common)
	}
	if got := held(2070013, true); got != boss {
		t.Errorf("T1 boss: %d of 66111, expected %d", got, boss)
	}
}
