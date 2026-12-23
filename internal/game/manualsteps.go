package game

// The Commander's Manual's steps (task type 17) that nothing counted (the local layer took them as done).
//
// What each step asks is its task_data_template name ("Limit Break any
// shipgirl 1 time.", "Perform requisition 1 time.", "Reduce the threat level
// of any stage to Safe."...; the Rookie Missions' are in the wiki EN
// Commander Handbook). The official server counts them; the client only
// works out its own sub types (Task:getProgress) and reports 2001-2999
// (CS_20016). Here:
//   - the actions record their sub type where they happen (tx.event):
//     manualEvent and its hooks in the handlers, and the events the engine
//     already records (an Operation Siren battle won counts for 304);
//   - the states are worked out from the commander's (manualProgress, at
//     login and on a claim): gear owned (44, 1060 "any"), gear skins (47),
//     the dorm's comfort (65), medals (162), ships fully enhanced (194), the
//     blueprint ships' Dev. Level (212), a stage at Safe (1025) and the
//     Shipyard's development missions done (99, the Manual's: the event
//     missions' 99 is the turntable, questmore.go).

import (
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

const (
	taskSubManualLimitBreak    = 32   // Limit Break any shipgirl
	taskSubManualGear          = 44   // gear of rarity target_id or more; target_id 1: enhanced to target_id_2
	taskSubManualGearLab       = 46   // develop gear in the Gear Lab
	taskSubManualGearSkin      = 47   // obtain any gear skin
	taskSubManualDormShip      = 62   // a shipgirl to train or rest in the dorms
	taskSubManualDormComfort   = 65   // the dorm's comfort
	taskSubManualProficiency   = 83   // Lecture Hall proficiency accumulated
	taskSubManualShipyardTasks = 99   // Shipyard development missions done (type 17 only)
	taskSubManualResearchStart = 111  // a research project begun
	taskSubManualResearchFocus = 112  // the Research Focus changed
	taskSubManualExtremeHard   = 113  // an Extreme Challenge on Hard attempted
	taskSubManualDataKey       = 134  // a Data Key obtained
	taskSubManualMailClaim     = 136  // mail claimed
	taskSubManualArcadeTickets = 137  // Game Tickets earned in the Arcade
	taskSubManualArchiveBattle = 142  // battles in War Archives stages
	taskSubManualSupplyShop    = 150  // an item bought in the Supply Shop
	taskSubManualGuildShop     = 151  // an item bought in the Guild Shop
	taskSubManualCoreShop      = 152  // an item bought in the Core Shop (Mo.)
	taskSubManualFreePack      = 154  // the Free Supplies Pack collected (target: shop id)
	taskSubManualMeritShop     = 155  // an item bought in the Merit shop
	taskSubManualMedals        = 162  // medals obtained
	taskSubManualCatteryClean  = 171  // the Comf-Fort cleaned
	taskSubManualSubSortie     = 184  // a sortie with a Sub Fleet
	taskSubManualRequisition   = 192  // requisition
	taskSubManualURExchange    = 193  // a permanent UR ship exchanged
	taskSubManualFullEnhance   = 194  // ships with every stat enhanced to the max
	taskSubManualAugmentCraft  = 200  // an Augment Module crafted (target: its rarity)
	taskSubManualBlueprintDev  = 210  // a blueprint ship's development begun
	taskSubManualBlueprintLv   = 212  // a blueprint ship's Dev. Level
	taskSubManualSirenBattle   = 304  // battles completed in Operation Siren
	taskSubManualMetaSupport   = 309  // support for another commander's META boss
	taskSubManualMetaBattle    = 311  // a seasonal META boss battle
	taskSubManualPortShop      = 312  // an item bought in a port resupply shop
	taskSubManualMerchant      = 313  // an item bought from a Mysterious Merchant
	taskSubManualSirenExchange = 314  // an item bought in the Operation Siren exchange shop
	taskSubManualCatSalvage    = 315  // a salvage from a Meowfficer search point
	taskSubManualMetaCoords    = 316  // META Coordinates collected
	taskSubManualSirenDaily    = 317  // an Operation Siren daily mission done
	taskSubManualGuildBoss     = 401  // a guild operation's boss battle
	taskSubManualMiniEvent     = 420  // a permanent mini-event replayed
	taskSubManualRetrofit      = 1018 // retrofit upgrades
	taskSubManualClearingMode  = 1024 // stages completed in Clearing Mode
	taskSubManualSafeStage     = 1025 // a stage at the Safe threat level
)

// manualEvent is a Manual step's action: count of it, on target.
func manualEvent(subType, target, count uint32) TaskEvent {
	return TaskEvent{SubType: subType, Target: target, Count: count}
}

// manualDerivedEvents are the Manual's events the engine's own events stand
// for: an Operation Siren battle won (304), a META ship's coordinates logged
// (316 counts what the summon took: the Siren battles' META coordinates).
func manualDerivedEvents(event TaskEvent) []TaskEvent {
	switch event.SubType {
	case metaSubSirenWin:
		return []TaskEvent{manualEvent(taskSubManualSirenBattle, 0, event.Count)}
	case metaSubShowdown: // a META Showdown battle: the seasonal META boss's
		return []TaskEvent{manualEvent(taskSubManualMetaBattle, 0, event.Count)}
	case metaSubPortMission: // an Operation Siren daily mission submitted
		return []TaskEvent{manualEvent(taskSubManualSirenDaily, 0, event.Count)}
	}
	return nil
}

// manualProgress works out the Manual's steps that are a state; false when
// config isn't one of them.
func (s *questState) manualProgress(config taskConfig) (uint32, bool, error) {
	ids := gamedata.IDs(config.TargetID)
	if config.SubType == taskSubManualGear { // the Manual's and the returning player campaign's (questmore.go)
		return s.manualGear(ids, gamedata.IDs(config.TargetID2))
	}
	if config.Type != taskTypeManual {
		return 0, false, nil
	}
	switch config.SubType {
	case taskSubGearOwned:
		if len(ids) > 0 {
			return 0, false, nil // the event missions' templates (questmore.go)
		}
		return s.manualGear(nil, nil)
	case taskSubManualGearSkin:
		skins, err := s.queries.ListEquipSkins(s.ctx, s.commanderID)
		count := uint32(0)
		for _, row := range skins {
			count += row.Count
		}
		return count, true, err
	case taskSubManualDormComfort:
		dorm, err := s.queries.GetDorm(s.ctx, s.commanderID)
		if err != nil {
			return 0, true, nil
		}
		owned, err := s.queries.ListFurniture(s.ctx, s.commanderID)
		return dormComfort(dorm, owned), true, err
	case taskSubManualMedals:
		trophies, err := s.queries.ListTrophies(s.ctx, s.commanderID)
		count := uint32(0)
		for _, row := range trophies {
			if row.Timestamp != 0 {
				count++
			}
		}
		return count, true, err
	case taskSubManualFullEnhance:
		return s.manualFullEnhance()
	case taskSubManualBlueprintLv:
		return s.manualBlueprintLevel()
	case taskSubManualSafeStage:
		return s.manualSafeStages()
	case taskSubManualShipyardTasks:
		return s.manualShipyardTasks(config.TargetNum)
	}
	return 0, false, nil
}

var manualEquipData = sync.OnceValue(func() map[uint32][2]uint32 {
	// an enhanced piece's row only has what differs from its base's, which
	// holds the rarity
	stats, _ := gamedata.Table[struct {
		Base   uint32 `json:"base"`
		Rarity uint32 `json:"rarity"`
	}]("equip_data_statistics")
	templates, _ := gamedata.Table[struct {
		Level uint32 `json:"level"`
	}]("equip_data_template")
	data := make(map[uint32][2]uint32, len(stats))
	for id, row := range stats {
		data[id] = [2]uint32{max(row.Rarity, stats[row.Base].Rarity), templates[id].Level}
	}
	return data
})

// manualGear counts the gear owned (depot and equipped) of rarity rarity[0]
// or more ("Possess 3 pieces of gear of Elite rarity or higher") enhanced to
// level[0] or more ("6 pieces of gear enhanced to Level 8 or higher", of any
// rarity; "3 pieces of Elite or higher gear upgraded to +6"); all with
// neither. A gear's level is one more than the one the game shows
// (EquipUpgradeLayer: equip_enhancement_lvx with level - 1).
func (s *questState) manualGear(rarity, level []uint32) (uint32, bool, error) {
	data := manualEquipData()
	counts := func(id uint32) bool {
		row := data[id]
		return (len(rarity) == 0 || row[0] >= rarity[0]) && (len(level) == 0 || level[0] == 0 || row[1] > level[0])
	}
	depot, err := s.queries.ListEquipments(s.ctx, s.commanderID)
	if err != nil {
		return 0, true, err
	}
	owned := uint32(0)
	for _, row := range depot {
		if counts(row.EquipID) {
			owned += row.Count
		}
	}
	equipped, err := s.queries.ListShipEquipmentsByCommander(s.ctx, s.commanderID)
	for _, row := range equipped {
		if row.EquipID != 0 && counts(row.EquipID) {
			owned++
		}
	}
	return owned, true, err
}

// manualFullEnhance counts the ships with every stat they can be enhanced
// in at its top (Ship:getModAttrTopLimit, the exp it takes).
func (s *questState) manualFullEnhance() (uint32, bool, error) {
	ships, err := s.loadShips()
	if err != nil {
		return 0, true, err
	}
	rows, err := s.queries.ListShipStrengthsByCommander(s.ctx, s.commanderID)
	if err != nil {
		return 0, true, err
	}
	exp := map[[2]uint32]uint32{}
	for _, row := range rows {
		exp[[2]uint32{row.ShipID, row.AttrID}] = row.Exp
	}
	count := uint32(0)
	for _, ship := range ships {
		strengthen, ok := strengthens[ownableShips[ship.TemplateID].StrengthenID]
		if !ok || specialShip(ship.TemplateID) {
			continue
		}
		full, any := true, false
		for i, attr := range shipModAttrs {
			limit := shipModTopLimit(ship, strengthen, i)
			if limit == 0 {
				continue
			}
			any = true
			if exp[[2]uint32{ship.ID, attr.id}] < limit*shipModExpRatio(ship, strengthen, i) {
				full = false
				break
			}
		}
		if any && full {
			count++
		}
	}
	return count, true, nil
}

// manualBlueprintLevel is the highest Dev. Level of the blueprint ships.
func (s *questState) manualBlueprintLevel() (uint32, bool, error) {
	rows, err := s.queries.ListBlueprints(s.ctx, s.commanderID)
	if err != nil {
		return 0, true, err
	}
	best := uint32(0)
	for _, row := range rows {
		config, ok := blueprintConfigs[row.BlueprintID]
		if !ok || row.ShipID == 0 {
			continue
		}
		progress, err := shipBlueprintProgress(s.ctx, s.queries, config, row.ShipID)
		if err != nil {
			return 0, true, err
		}
		best = max(best, progress.level)
	}
	return best, true, nil
}

var manualRiskLevels = sync.OnceValue(func() map[uint32][][]uint32 {
	rows, _ := gamedata.Table[struct {
		RiskLevels [][]uint32 `json:"risk_levels"`
	}]("chapter_template")
	levels := make(map[uint32][][]uint32, len(rows))
	for id, row := range rows {
		if len(row.RiskLevels) > 0 {
			levels[id] = row.RiskLevels
		}
	}
	return levels
})

// manualSafeStages counts the stages at the Safe threat level
// (Chapter:getRiskLevel 4: the passes left, risk_levels[1][1] - pass_count,
// in the fourth range).
func (s *questState) manualSafeStages() (uint32, bool, error) {
	chapters, err := s.loadChapters()
	if err != nil {
		return 0, true, err
	}
	risks := manualRiskLevels()
	count := uint32(0)
	for id, row := range chapters {
		levels := risks[id]
		if len(levels) < 4 || len(levels[0]) < 1 || len(levels[3]) < 2 {
			continue
		}
		left := uint32(0)
		if levels[0][0] > row.PassCount {
			left = levels[0][0] - row.PassCount
		}
		if left <= levels[3][0] && left >= levels[3][1] {
			count++
		}
	}
	return count, true, nil
}

// manualShipyardTasks counts the blueprint ships' development missions
// claimed (ship_data_blueprint unlock_task), up to target.
func (s *questState) manualShipyardTasks(target uint32) (uint32, bool, error) {
	count := uint32(0)
	for _, id := range manualBlueprintTasks() {
		if count >= target {
			break
		}
		row, err := s.queries.GetTask(s.ctx, db.GetTaskParams{CommanderID: s.commanderID, TaskID: id})
		if err != nil {
			continue
		}
		if row.SubmitTime != 0 {
			count++
		}
	}
	return count, true, nil
}

var manualBlueprintTasks = sync.OnceValue(func() []uint32 {
	var ids []uint32
	for _, config := range blueprintConfigs {
		for _, entry := range config.UnlockTask {
			if len(entry) > 0 {
				ids = append(ids, entry[0])
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
})

// manualShopEvents are the Manual's steps a purchase in the shops of
// CS_16001 is: the Supply Shop (shopping_street), the Merit shop
// (arena_shop), a pack (gift_package: the Free Supplies Pack is 60000) and
// the Operation Siren exchange shop.
func manualShopEvents(id uint32) []TaskEvent {
	goods, ok := shopTemplate[id]
	if !ok {
		return nil
	}
	switch {
	case goods.Genre == genreShoppingStreet:
		return []TaskEvent{manualEvent(taskSubManualSupplyShop, 0, 1)}
	case goods.Genre == genreArenaShop:
		return []TaskEvent{manualEvent(taskSubManualMeritShop, 0, 1)}
	case goods.Genre == genreGiftPackage:
		return []TaskEvent{manualEvent(taskSubManualFreePack, id, 1)}
	case worldShopGenre(goods.Genre):
		return []TaskEvent{manualEvent(taskSubManualSirenExchange, 0, 1)}
	}
	return nil
}

// manualPortShopStep is the Manual's step a purchase in Operation Siren's
// port shops is: a port's resupply shop where the fleet is docked, else
// the zone's Mysterious Merchant.
func manualPortShopStep(state *worldState, portID uint32) uint32 {
	if state.activePort() == portID {
		return taskSubManualPortShop
	}
	return taskSubManualMerchant
}

// manualScenarioEvents are a won campaign battle's Manual steps: a battle in
// a War Archives stage (142), a stage completed (its boss beaten) in
// Clearing Mode (1024).
func manualScenarioEvents(session *chapterSession, boss bool) []TaskEvent {
	var events []TaskEvent
	if session == nil || session.template == nil {
		return nil
	}
	if isRemasterChapter(session.template.id) {
		events = append(events, manualEvent(taskSubManualArchiveBattle, 0, 1))
	}
	if boss && session.info.GetLoopFlag() == 1 {
		events = append(events, manualEvent(taskSubManualClearingMode, 0, 1))
	}
	return events
}

// manualHardChallenge tells whether a limit challenge (Extreme Challenge)
// is of this month's Hard level or above: the second of
// constellation_challenge_month stage (LimitChallengeConst.GetChallengeIDByLevel;
// the levels Normal, Hard, Extreme [inferred from their order]).
func manualHardChallenge(id uint32) bool {
	levels := limitChallengeMonths[uint32(serverNow().Month())].Stage
	return slices.Index(levels, id) >= 1
}
