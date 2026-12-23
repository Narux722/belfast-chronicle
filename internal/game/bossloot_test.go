package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// lootCount is how many of a drop list's items an item_data_statistics
// type (or an id, with kind 0) adds up to.
func lootByType(drops []*protobuf.DROPINFO, itemType uint32) uint32 {
	var n uint32
	for _, d := range drops {
		if d.GetType() == dropTypeItem && itemTypes()[d.GetId()] == itemType {
			n += d.GetNumber()
		}
	}
	return n
}

func lootOf(drops []*protobuf.DROPINFO, id uint32) uint32 {
	var n uint32
	for _, d := range drops {
		if d.GetType() == dropTypeItem && d.GetId() == id {
			n += d.GetNumber()
		}
	}
	return n
}

// TestEngine_BossLoot_EveryPool: a Hard boss draws from every pool of its
// chapter's list by what the pool holds: one tech pack and three gear parts
// (the capture), two retrofit blueprints on an S clear ("Up to Two Retrofit
// Blueprints are awarded on an S-Rank clear", EN wiki: Combat § Hard Mode),
// none below; its Core Data (30 in chapter 13) and its META material.
func TestEngine_BossLoot_EveryPool(t *testing.T) {
	t.Cleanup(extDefaults["bossItemDrawsExt"]())
	closeTestActivity(t, coreDataCampaign) // three times the Core Data while a rotation runs it
	template := chapterTemplates[11304]    // 13-4 Hard: retrofits, META, Core Data, ship, designs, parts, packs
	if template == nil {
		t.Skip("no chapter 11304")
	}
	drops := bossAwardDrops(template, scoreS, nil)
	if n := lootByType(drops, itemTypeEquipBox); n != bossTechPacks {
		t.Errorf("tech packs: %d", n)
	}
	if n := lootByType(drops, itemTypeRetrofit); n != bossRetrofits {
		t.Errorf("retrofit blueprints on S: %d", n)
	}
	if n := lootOf(drops, itemCoreData); n != 30 {
		t.Errorf("Core Data in chapter 13: %d", n)
	}
	if n := lootOf(drops, 21111); n != bossMetaMaterial {
		t.Errorf("META material: %d", n)
	}
	// gear parts are materials too: the META one is apart
	if n := lootByType(drops, itemTypeGearPart) - lootOf(drops, 21111); n != bossGearParts {
		t.Errorf("gear parts: %d", n)
	}
	drops = bossAwardDrops(template, scoreA, nil)
	if n := lootByType(drops, itemTypeRetrofit); n != 0 {
		t.Errorf("retrofit blueprints on A: %d", n)
	}
	designs := uint32(0)
	for range 400 {
		designs += lootByType(bossAwardDrops(template, scoreS, nil), itemTypeDesign)
	}
	if designs < 60 || designs > 140 {
		t.Errorf("designs in 400 bosses: %d, about 100 expected (one boss in four)", designs)
	}
}

// TestEngine_BossLoot_CoreDataCampaign: the 3x Core Data campaign triples a
// Hard boss's, and only that.
func TestEngine_BossLoot_CoreDataCampaign(t *testing.T) {
	loot := func(id uint32) []*protobuf.DROPINFO { return bossAwardDrops(chapterTemplates[id], scoreS, nil) }
	closeTestActivity(t, coreDataCampaign)
	if n := lootOf(loot(11304), itemCoreData); n != 30 {
		t.Errorf("Core Data in chapter 13 with the campaign over: %d", n)
	}
	openTestActivity(t, coreDataCampaign, 0)
	if n := lootOf(loot(11304), itemCoreData); n != 90 {
		t.Errorf("Core Data in chapter 13 with the campaign on: %d", n)
	}
	if n := lootOf(loot(1304), itemCoreData); n != 0 {
		t.Errorf("Core Data on a normal stage: %d", n)
	}
}

// TestEngine_BossLoot_CoreDataByChapter: the Hard chapters' Core Data, 4,
// 8, then 2 more a chapter up to 32 (EN wiki: Combat § Hard Mode).
func TestEngine_BossLoot_CoreDataByChapter(t *testing.T) {
	for chapter, want := range map[uint32]uint32{1: 4, 2: 8, 3: 10, 13: 30, 14: 32} {
		if got := hardCoreData(chapter); got != want {
			t.Errorf("chapter %d: %d, want %d", chapter, got, want)
		}
	}
	if hardChapters()[10101] != 1 || hardChapters()[11404] != 14 || hardChapters()[1304] != 0 {
		t.Errorf("Hard chapters: 10101 %d, 11404 %d, 1304 %d", hardChapters()[10101], hardChapters()[11404], hardChapters()[1304])
	}
}

// TestEngine_BossLoot_NormalStage: a normal stage's boss has no Hard
// items: its tech packs and parts, as before, and a design one boss in four.
func TestEngine_BossLoot_NormalStage(t *testing.T) {
	t.Cleanup(extDefaults["bossItemDrawsExt"]())
	template := chapterTemplates[1304]
	if template == nil {
		t.Skip("no chapter 1304")
	}
	drops := bossAwardDrops(template, scoreS, nil)
	if lootByType(drops, itemTypeEquipBox) != bossTechPacks || lootByType(drops, itemTypeGearPart) != bossGearParts {
		t.Errorf("normal boss: %v", drops)
	}
	if lootByType(drops, itemTypeRetrofit) != 0 || lootOf(drops, itemCoreData) != 0 {
		t.Errorf("Hard items on a normal stage: %v", drops)
	}
}
