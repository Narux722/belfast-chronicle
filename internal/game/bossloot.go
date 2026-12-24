package game

// A campaign boss's loot from the chapter's award list (chapter_template
// awards: virtual items whose item_virtual_data_statistics display_icon is
// the pool the client shows). Every pool of the list is drawn, by what it
// holds (its items' item_data_statistics type):
//   - tech packs (Item.EQUIPMENT_BOX_TYPE_5): one draw; gear parts (type 4):
//     three, as in the capture (one tech pack, three gear parts, one ship);
//   - retrofit blueprints (type 7): two on an S clear, none below ("Up to Two
//     Retrofit Blueprints are awarded on an S-Rank clear", EN wiki: Combat §
//     Hard Mode);
//   - gear designs (Item.DESIGN_TYPE): one draw for one boss in four; any
//     other pool (gear skin boxes): one draw. No source gives these two: the
//     client only lists the pools;
//   - ships: the ship drop (chapterships.go).
//
// The list's plain items: a Hard stage's Core Data, 4 in the first Hard
// chapter, 8 in the second and 2 more a chapter, 32 in the fourteenth ("Core
// Data is awarded on clear", EN wiki: Combat § Hard Mode), three times that
// while the 3x Core Data campaign is on ("clear Hard Mode maps daily to earn
// triple the Core Data", official notes, EN and JP); its META
// material (a plain material, type 4), one (the wiki doesn't give it); and the Wisdom
// Cube of the stages of an event played once (AS1, TS1…: the map hides them once
// cleared), one, with 600 coins: "a total of 8 cubes, 4800 coins" for the eight of
// Ashen Simulacrum, and the same each in Empyreal Tragicomedy and Dreamwaker's
// Butterfly (EN wiki). Coins are the boss's gold; other plain items aren't given.

import (
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// awardClass is what an award pool holds.
type awardClass int

const (
	awardShips awardClass = iota
	awardTechPacks
	awardGearParts
	awardRetrofits
	awardDesigns
	awardOthers
)

// item_data_statistics types the pools are told apart by, with
// itemTypeEquipBox and itemTypeDesign (model/vo/item.lua names those two)
const (
	itemTypeGearPart = 4 // gear parts, and the META materials
	itemTypeRetrofit = 7 // retrofit blueprints
)

const (
	bossRetrofits     = 2  // on an S clear
	bossOtherPools    = 1  // a pool of another kind (gear skin boxes)
	bossDesignPercent = 25 // the chance of a design pool's draw
	bossMetaMaterial  = 1
	itemCoreData      = 59900
	itemCoins         = 59001 // the coins' display item, which gives gold

	// ActivityConst.ELITE_AWARD_ACTIVITY_ID: while it is open the client marks
	// the Hard Mode button (LevelScene:updateDifficultyBtns)
	coreDataCampaign     = 30117
	coreDataCampaignRate = 3
)

// itemTypes are item_data_statistics' types, by item.
var itemTypes = sync.OnceValue(func() map[uint32]uint32 {
	var rows map[uint32]struct {
		Type uint32 `json:"type"`
	}
	if err := gamedata.Load("item_data_statistics", &rows)(); err != nil {
		logger.WithFields("Battle").Warn("boss loot: " + err.Error())
		return nil
	}
	types := make(map[uint32]uint32, len(rows))
	for id, row := range rows {
		types[id] = row.Type
	}
	return types
})

// hardChapters is each Hard chapter's place among the Hard maps (1 for the
// first), by chapter_template id.
var hardChapters = sync.OnceValue(func() map[uint32]uint32 {
	var mapRows map[uint32]struct {
		Type uint32 `json:"type"`
	}
	var chapters map[uint32]struct {
		Map uint32 `json:"map"`
	}
	if err := gamedata.LoadAll(
		gamedata.Load("expedition_data_by_map", &mapRows),
		gamedata.Load("chapter_template", &chapters),
	); err != nil {
		logger.WithFields("Battle").Warn("boss loot: " + err.Error())
		return nil
	}
	place := map[uint32]uint32{}
	for _, id := range slices.Sorted(maps.Keys(mapRows)) {
		if mapRows[id].Type == mapTypeElite {
			place[id] = uint32(len(place)) + 1
		}
	}
	out := map[uint32]uint32{}
	for id, row := range chapters {
		if n := place[row.Map]; n > 0 {
			out[id] = n
		}
	}
	return out
})

// campaignCoreData is hardCoreData with the 3x campaign, if it is on at now.
func campaignCoreData(chapter uint32, now time.Time) uint32 {
	if _, open := openActivity(coreDataCampaign, now); open {
		return hardCoreData(chapter) * coreDataCampaignRate
	}
	return hardCoreData(chapter)
}

// hardCoreData is the Core Data of a Hard chapter's boss.
func hardCoreData(chapter uint32) uint32 {
	if chapter <= 1 {
		return 4
	}
	return 8 + 2*(chapter-2)
}

// classOf is what a pool holds.
func classOf(pool []dropRef) awardClass {
	first := pool[0]
	if first.kind == dropTypeShip {
		return awardShips
	}
	if first.kind != dropTypeItem {
		return awardOthers
	}
	switch itemTypes()[first.id] {
	case itemTypeEquipBox:
		return awardTechPacks
	case itemTypeGearPart:
		return awardGearParts
	case itemTypeRetrofit:
		return awardRetrofits
	case itemTypeDesign:
		return awardDesigns
	}
	return awardOthers
}

// chapterAwardPools are the chapter's award pools of each kind, in the
// list's order.
func chapterAwardPools(template *chapterTemplate) map[awardClass][][]dropRef {
	pools := map[awardClass][][]dropRef{}
	for _, award := range template.awards {
		if pool := dropPools[award]; len(pool) > 0 {
			class := classOf(pool)
			pools[class] = append(pools[class], pool)
		}
	}
	return pools
}

// bossAwardDrops are a boss's draws from every pool of the chapter's list
// and its plain items.
func bossAwardDrops(template *chapterTemplate, score uint32, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	pools := chapterAwardPools(template)
	for _, class := range []awardClass{awardTechPacks, awardGearParts, awardDesigns, awardOthers} {
		for _, pool := range pools[class] {
			drops = appendDraws(drops, pool, bossPoolDraws(class))
		}
	}
	if score >= scoreS {
		for _, pool := range pools[awardRetrofits] {
			drops = appendDraws(drops, pool, bossRetrofits)
		}
	}
	chapter := hardChapters()[template.id]
	for _, award := range template.awards {
		switch {
		case len(dropPools[award]) > 0 || award == itemCoins:
		case award == itemCoreData && chapter > 0:
			drops = mergeDrop(drops, dropTypeItem, award, campaignCoreData(chapter, time.Now()))
		case award == itemWisdomCube:
			drops = mergeDrop(drops, dropTypeItem, award, 1)
		case itemTypes()[award] == itemTypeGearPart:
			drops = mergeDrop(drops, dropTypeItem, award, bossMetaMaterial)
		}
	}
	return drops
}

// stageBossGold is the coins of a stage's boss: scenarioBossGold, and what the stages
// played once give.
func stageBossGold(template *chapterTemplate) uint32 {
	if slices.Contains(template.awards, uint32(itemWisdomCube)) {
		return onceStageGold
	}
	return scenarioBossGold
}

const onceStageGold = 600

// bossPoolDraws is how many times a boss draws from a pool of a kind.
func bossPoolDraws(class awardClass) int {
	switch class {
	case awardTechPacks:
		return bossItemDrawsExt(bossTechPacks) // motor: an extension point (motor_ext.go)
	case awardGearParts:
		return bossItemDrawsExt(bossGearParts) // motor: an extension point (motor_ext.go)
	case awardDesigns:
		n := 0
		for range bossItemDrawsExt(1) { // motor: an extension point (motor_ext.go)
			if rand.IntN(100) < bossDesignPercent {
				n++
			}
		}
		return n
	}
	return bossItemDrawsExt(bossOtherPools) // motor: an extension point (motor_ext.go)
}
