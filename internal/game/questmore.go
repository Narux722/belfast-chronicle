package game

// motor: event missions whose sub_type nothing counted.
// The client computes none of them (Task:getProgress,
// model/vo/task/task.lua, only items, PT, resources, stories, virtual items,
// tech points, the guild and the DAL collab): their progress is the
// server's, and it stayed 0, so the missions never finished. Each is a state
// the server keeps, worked out like questprogress.go's (at login, after any
// transaction with task events, on a claim):
//   - 33 "Limit Break Little Prinz Eugen to 3 Stars", "Fully Limit Break
//     Asuka" (target_id a ship group, target_num the star): the best star of
//     the group, its archive's or an owned ship's (ship_data_template star);
//   - 35 "Fully Limit Break Zuikaku" (target_id the template of her last
//     limit break, or a list of them: Unicorn's and her retrofit's): done with
//     a ship of the group at that template's stars. It is the sixth step of 68
//     of the 127 secretaries' stories, which stopped there; as the next one
//     and the affinity before it, a ship already there does it at once (JP
//     wiki, the character stories' page);
//   - 63 TASK_SUB_TYPE_COLLECT_FURNITURE (const.lua) "Collecting furniture:
//     ...", "Obtain the commemorative event medal" (target_id a furniture):
//     the furniture owned;
//   - 131 "Collect 7 stickers in Toward Tulipa's Seas" (target_id the medal
//     group): the stickers of the group held. A sticker is a virtual item
//     whose album_config is {2, medal} (Task.MEDAL_TYPE_ACT,
//     Task:OwnSpAward) and the medal's group (activity_medal_template) is
//     its id / 100: so are the client's 204 rows;
//   - 99 "Complete 3 days' worth of missions on the Mission Board" (target_id
//     the turntable): the missives done (data3, less the one in course and
//     the final prize, turntable.go);
//   - 9005 "Complete the 3rd request of Help Me, Miss Lala!" (target_id the
//     request's place in the page's config_data): that request connected
//     (puzzleconnect.go);
//   - 9007 "Synthesize 25 recipes in The Alchemist and the Tower of
//     Horizons" (target_id the recipes, as many as target_num): the recipes
//     of the list synthesized at least once (the 9001 counters, by recipe);
//   - 9008 "Raise the Inn to Lv. 10" and 9009 "Raise the Restaurant to Lv. 6"
//     (target_id the place's group): the Springtide Inn's level
//     (TownActivity2:TownLevel) and the place's (town2.go).
//
// The second round, with the same
// rule: nothing the client computes (Task:getProgress has none of them) and
// a state the server keeps:
//   - the base camp of Uncharted Summer (task list 4867; islandcamp.go,
//     island.go): 410 "Upgrade the Crafting Station to Lv. 2" with
//     target_num 1 (target_id the building): the building's level - 1, a
//     building starting at 1 (campLevels); 411 "Lush Jungle Exploration",
//     "Find all the hidden treasure chests" (target_id the island's nodes):
//     the nodes done (event 0, IslandNode:IsCompleted), and the treasure
//     nodes open only once their exploration tasks are claimed
//     (activity_map_event_list open_task, IslandNode:GetUnlock); 412 "Harvest
//     from the Garden 1 time" (a daily, type 36): the flower field harvested
//     this server day (its data1); 413 "Make furniture at the Crafting
//     Station 10 times": the times the recipes whose item_id is furniture
//     were made (the others make materials); 414 "Complete 8 Manjuu
//     Papercraft gifts": the gifts finished, state 4, as the gift page counts
//     them (SculptureActivity:GetAwardProgress);
//   - Reverse Pac-Man (51131; reversepacman.go): 434 "Recruit 7
//     companions": the roles hired; 436 "Clear any 8 stages", "Clear either
//     Stage-1 or Stage-2 once" (target_id the levels): the levels of the list
//     passed;
//   - 1060 "Upgrade the Goldburn equipment to +10" (target_id the +10 to
//     +13 templates of the gear, equip_data_template next/prev): that gear
//     owned, in the depot or on a ship; with no target_id (the manual's
//     23049) it stays as it was;
//   - 109 "Complete 5 laps in Yume's Journey": the laps of the open
//     Monopoly board (data1_list[3] - 1, monopoly.go);
//   - 90 "tasks of target_id claimed" for the tasks TaskProxy holds (a task
//     list's, type 18: the hidden 27033, the 9th anniversary invitation's
//     final reward, AnniversaryNineInvitationPage reads it): the targets
//     claimed (submit_time). The activities' tasks keep theirs
//     (activityTaskProgress).
//
// The third, the missions of the returning player campaign (type 15,
// reflux.go): nine of its thirty never moved, and its last seven milestones
// ask for the points of them all. Those that are a state:
//   - 45 "Upgrade the Type 1 AP Shell to +11" (target_id its templates from
//     +11 up): that gear owned, as 1060;
//   - 152 "Buy one Type 1 AP Shell from the Core Shop" (target_id its drops):
//     bought, or already owned, whatever its enhancement (the notes of
//     November 2022: the ones who had bought it could not complete it, fixed);
//     the Manual's, with no target, any purchase (manualsteps.go);
//   - 201 "Upgrade any Augment Module of Elite or higher rarity to +10"
//     (target_id the rarity, target_id_2 the +N): that augment owned;
//   - 1045 "Raise the Level Cap of Unicorn to 105 or higher" (target_id a
//     ship group): the highest cap of its ships.
//
// And those that happen: 191 a research ship developed (developBlueprint),
// 202 an augment's attributes converted (handleReforgeSpWeapon, target its
// rarity), 310 a zone of Operation Siren secured (worldOp.pressing). 35, 44
// and 151, the other three, are also other missions'.
//
// None of these states comes with a task event of its own: the requests
// that change them call questStateChanged, so the tasks go up at once.

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	taskSubLimitBreak       = 33   // the stars of ship group target_id
	taskSubFullyBroken      = 35   // a ship at the last limit break of template target_id
	taskSubOwnFurniture     = 63   // TASK_SUB_TYPE_COLLECT_FURNITURE: furniture target_id owned
	taskSubTurntableDays    = 99   // missives done on turntable target_id
	taskSubStickers         = 131  // stickers of medal group target_id held
	taskSubPuzzleConnectReq = 9005 // request target_id (its place) of the Lala page connected
	taskSubAtelierRecipes   = 9007 // recipes of target_id synthesized at least once
	taskSubInnLevel         = 9008 // the Springtide Inn's level
	taskSubInnPlace         = 9009 // the level of the inn's place of group target_id

	taskSubCampBuilding  = 410  // building target_id of the camp raised: its level - 1
	taskSubIslandNodes   = 411  // island nodes of target_id done
	taskSubFlowerHarvest = 412  // the flower field harvested this server day
	taskSubFurnitureMade = 413  // furniture made at the crafting station
	taskSubGiftsFinished = 414  // gifts finished (SculptureActivity.STATE_FINSIH)
	taskSubPacmanHired   = 434  // Reverse Pac-Man roles hired
	taskSubPacmanLevels  = 436  // Reverse Pac-Man levels of target_id passed
	taskSubGearOwned     = 1060 // gear of the templates of target_id owned
	taskSubMonopolyLaps  = 109  // laps around the open Monopoly board

	taskSubGearUpgraded     = 45   // gear of the templates of target_id owned
	taskSubBlueprintDevelop = 191  // a research ship developed
	taskSubAugmentUpgraded  = 201  // an augment of rarity target_id at +target_id_2 owned
	taskSubAugmentConverted = 202  // an augment's attributes rerolled (target: its rarity)
	taskSubZoneSecured      = 310  // a zone of Operation Siren secured
	taskSubLevelCap         = 1045 // the level cap of ship group target_id

	medalTypeActivity = 2 // Task.MEDAL_TYPE_ACT: album_config {2, activity_medal_template id}
)

// stickerGroups are the stickers (virtual items with album_config {2,
// medal}), by item: their medal group.
var stickerGroups = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		AlbumConfig []uint32 `json:"album_config"`
	}]("item_virtual_data_statistics")
	groups := map[uint32]uint32{}
	if err != nil {
		return groups
	}
	for id, row := range rows {
		if len(row.AlbumConfig) == 2 && row.AlbumConfig[0] == medalTypeActivity {
			groups[id] = row.AlbumConfig[1] / 100
		}
	}
	return groups
})

// moreProgress is questState.progress for this file's sub types.
func (s *questState) moreProgress(config taskConfig) (uint32, bool, error) {
	ids := gamedata.IDs(config.TargetID)
	target := uint32(0)
	if len(ids) > 0 {
		target = ids[0]
	}
	if value, ok, err := s.educateEndProgress(config, target); ok || err != nil { // motor: the nurture games ended (educateendtasks.go)
		return value, ok, err
	}
	if value, ok, err := s.blessingsProgress(config); ok || err != nil { // motor: the blessings unlocked (blessings.go)
		return value, ok, err
	}
	switch config.SubType {
	case taskSubRecruited: // (eventmissionkinds.go)
		return s.recruited(target)
	case taskSubOwnShip: // idem
		return s.ownsShip(ids)
	case taskSubLimitBreak:
		return s.bestStar(target)
	case taskSubFullyBroken:
		return s.fullyBroken(ids)
	case taskSubOwnFurniture:
		rows, err := s.queries.ListFurniture(s.ctx, s.commanderID)
		for _, row := range rows {
			if row.FurnitureID == target {
				return row.Count, true, err
			}
		}
		return 0, true, err
	case taskSubStickers:
		rows, err := s.queries.AdminListVirtualItems(s.ctx, s.commanderID)
		held := uint32(0)
		for _, row := range rows {
			if row.Amount > 0 && target != 0 && stickerGroups()[row.ItemID] == target {
				held++
			}
		}
		return held, true, err
	case taskSubTurntableDays:
		config, ok := activityConfigs[target]
		if !ok || config.Type != activityTypeTurntable {
			return 0, true, nil
		}
		state, err := activityState(s.ctx, s.queries, s.commanderID, config)
		done := state.Data3 - min(state.Data2, state.Data3)
		if state.Data4 != 0 && done > 0 {
			done--
		}
		return done, true, err
	case taskSubPuzzleConnectReq:
		return s.lalaRequest(target)
	case taskSubAtelierRecipes:
		counters, err := listTaskCounters(s.ctx, s.queries, s.commanderID)
		done := uint32(0)
		for _, recipe := range ids {
			if counters[taskCounterKey{TaskSubAtelierComposite, recipe}] > 0 {
				done++
			}
		}
		return done, true, err
	case taskSubInnLevel, taskSubInnPlace:
		return s.innLevel(config.SubType, target)
	case taskSubCampBuilding, taskSubIslandNodes, taskSubFlowerHarvest, taskSubFurnitureMade, taskSubGiftsFinished:
		return s.campProgress(config.SubType, ids, time.Now())
	case taskSubPacmanHired, taskSubPacmanLevels:
		return s.pacmanProgress(config.SubType, ids)
	case taskSubGearUpgraded:
		return s.gearOwned(ids)
	case taskSubManualCoreShop:
		return s.coreShopGearOwned(config)
	case taskSubAugmentUpgraded:
		return s.augmentsAt(target, gamedata.IDs(config.TargetID2))
	case taskSubLevelCap:
		ships, err := s.loadShips()
		best := uint32(0)
		for _, ship := range ships {
			if shipGroup(ship.TemplateID) == target {
				best = max(best, ship.MaxLevel)
			}
		}
		return best, true, err
	case taskSubGearOwned:
		if len(ids) == 0 {
			return 0, false, nil
		}
		return s.gearOwned(ids)
	case taskSubMonopolyLaps:
		return s.monopolyLaps()
	case TaskSubFinishTasks:
		claimed, err := s.submitted()
		done := uint32(0)
		for _, row := range claimed {
			if slices.Contains(ids, row.TaskID) {
				done++
			}
		}
		return done, true, err
	}
	return 0, false, nil
}

// campProgress is the base camp's sub types (410 to 414), read from the open
// activities of each part.
func (s *questState) campProgress(subType uint32, ids []uint32, now time.Time) (uint32, bool, error) {
	lists, err := s.keyValues()
	if err != nil {
		return 0, true, err
	}
	value := func(activity, list, key uint32) uint32 {
		for _, entry := range lists[activity][list] {
			if entry.GetKey() == key {
				return entry.GetValue()
			}
		}
		return 0
	}
	progress := uint32(0)
	done := map[uint32]bool{} // the island's nodes done, once each
	for _, config := range s.openNow() {
		switch {
		case subType == taskSubCampBuilding && config.Type == activityTypeBuildingBuff2:
			buildings, _ := campRulesOf(config)
			if len(ids) > 0 && slices.Contains(buildings, ids[0]) {
				progress = max(progress, campLevels(buildings, lists[config.ID][buildingLevelList])[ids[0]]-1)
			}
		case subType == taskSubIslandNodes && config.Type == activityTypeIsland:
			rows, err := s.queries.ListIslandNodes(s.ctx, db.ListIslandNodesParams{CommanderID: s.commanderID, ActivityID: config.ID})
			if err != nil {
				return 0, true, err
			}
			for _, row := range rows {
				if row.EventID == 0 && slices.Contains(ids, row.NodeID) {
					done[row.NodeID] = true
				}
			}
			progress = uint32(len(done))
		case subType == taskSubFlowerHarvest && config.Type == activityTypeFlowerField:
			state, err := activityState(s.ctx, s.queries, s.commanderID, config)
			if err != nil {
				return 0, true, err
			}
			if state.Data1 != 0 && sameServerDay(time.Unix(int64(state.Data1), 0), now) {
				progress = 1
			}
		case subType == taskSubFurnitureMade && config.Type == activityTypeWorkbench:
			for _, entry := range lists[config.ID][workbenchUseList] {
				if item := workbenchRecipes()[entry.GetKey()].ItemID; len(item) > 0 && item[0] == dropTypeFurniture {
					progress += entry.GetValue()
				}
			}
		case subType == taskSubGiftsFinished && config.Type == activityTypeSculpture:
			for _, gift := range gamedata.IDs(config.ConfigData) {
				if value(config.ID, sculptureStateList, gift) == sculptureFinished {
					progress++
				}
			}
		}
	}
	return progress, true, nil
}

// pacmanProgress is Reverse Pac-Man's sub types: the roles hired (434) or
// the levels of ids passed (436) on the open pages.
func (s *questState) pacmanProgress(subType uint32, ids []uint32) (uint32, bool, error) {
	lists, err := s.keyValues()
	if err != nil {
		return 0, true, err
	}
	progress := uint32(0)
	for _, config := range s.openNow() {
		if config.Type != activityTypeReversePacman {
			continue
		}
		if subType == taskSubPacmanHired {
			progress = max(progress, uint32(len(lists[config.ID][pacmanFavorabilityList])))
			continue
		}
		passed := uint32(0)
		for _, entry := range lists[config.ID][pacmanStageList] {
			if entry.GetValue() != 0 && slices.Contains(ids, entry.GetKey()) {
				passed++
			}
		}
		progress = max(progress, passed)
	}
	return progress, true, nil
}

// gearOwned is how many pieces of gear of the templates ids the commander
// has, in the depot or on a ship.
func (s *questState) gearOwned(ids []uint32) (uint32, bool, error) {
	depot, err := s.queries.ListEquipments(s.ctx, s.commanderID)
	if err != nil {
		return 0, true, err
	}
	owned := uint32(0)
	for _, row := range depot {
		if slices.Contains(ids, row.EquipID) {
			owned += row.Count
		}
	}
	equipped, err := s.queries.ListShipEquipmentsByCommander(s.ctx, s.commanderID)
	for _, row := range equipped {
		if slices.Contains(ids, row.EquipID) {
			owned++
		}
	}
	return owned, true, err
}

// coreShopGearOwned is, for a mission that names the gear to buy in the Core
// Shop ([type, id] drops), how many pieces of it the commander has at any
// enhancement. The ones that name nothing count the purchases alone.
func (s *questState) coreShopGearOwned(config taskConfig) (uint32, bool, error) {
	var templates []uint32
	for _, id := range dropTargets(config.TargetID, dropTypeEquip) {
		for id != 0 && !slices.Contains(templates, id) {
			templates = append(templates, id)
			id = equipUpgrades[id].Next
		}
	}
	if len(templates) == 0 {
		return 0, false, nil
	}
	return s.gearOwned(templates)
}

// dropTargets are the ids of the drops of dropType a target_id names as
// [type, id] pairs.
func dropTargets(raw json.RawMessage, dropType uint32) []uint32 {
	var drops [][]uint32
	if json.Unmarshal(raw, &drops) != nil {
		return nil
	}
	var ids []uint32
	for _, drop := range drops {
		if len(drop) == 2 && drop[0] == dropType {
			ids = append(ids, drop[1])
		}
	}
	return ids
}

// augmentsAt is how many augments of rarity or more the commander has at
// +level[0] or more, in the bag or on a ship. Their level is one more than
// the +N the game shows (SpWeaponInfoLayer: GetLevel() - 1).
func (s *questState) augmentsAt(rarity uint32, level []uint32) (uint32, bool, error) {
	if len(level) == 0 {
		return 0, true, nil
	}
	rows, err := s.queries.AdminListSpWeapons(s.ctx, s.commanderID)
	owned := uint32(0)
	for _, row := range rows {
		if config := spweapons[row.TemplateID]; config.Rarity >= rarity && config.Level > level[0] {
			owned++
		}
	}
	return owned, true, err
}

// monopolyLaps is the laps around the open Monopoly boards (the most of
// them).
func (s *questState) monopolyLaps() (uint32, bool, error) {
	lists, err := s.keyValues()
	if err != nil {
		return 0, true, err
	}
	laps := uint32(0)
	for _, config := range s.openNow() {
		if config.Type != activityTypeMonopoly {
			continue
		}
		state, err := activityState(s.ctx, s.queries, s.commanderID, config)
		if err != nil {
			return 0, true, err
		}
		board := monopolyStateOf(state, config, lists[config.ID])
		laps = max(laps, board.Data1List[monopolyLaps]-1)
	}
	return laps, true, nil
}

// questStateChanged works the derived tasks out again once the request's
// task events are applied, and pushes those that went up (SC_20002,
// SC_20202): for a state they read that changed without a task event of its
// own (a camp building raised, an island node done, a lap, a skill a lesson
// raised, a ship built or given...).
func (tx *Tx) questStateChanged() {
	tx.questState = true
}

// bestStar is the best star of a ship group: its archive's (the best a ship
// of it reached) or an owned ship's.
func (s *questState) bestStar(group uint32) (uint32, bool, error) {
	groups, err := s.loadShipGroups()
	if err != nil {
		return 0, true, err
	}
	best := uint32(0)
	for _, row := range groups {
		if row.GroupID == group {
			best = ownArchiveStar(row)
		}
	}
	ships, err := s.loadShips()
	for _, ship := range ships {
		if shipGroup(ship.TemplateID) == group {
			best = max(best, ownableShips[ship.TemplateID].Star)
		}
	}
	return best, true, err
}

// fullyBroken is 1 when the group of one of templates, each the last limit
// break of its ship, has reached its stars (bestStar).
func (s *questState) fullyBroken(templates []uint32) (uint32, bool, error) {
	for _, id := range templates {
		template, known := ownableShips[id]
		if !known {
			continue
		}
		star, _, err := s.bestStar(shipGroup(id))
		if err != nil {
			return 0, true, err
		}
		if star >= template.Star {
			return 1, true, nil
		}
	}
	return 0, true, nil
}

// lalaRequest is 1 when the request at place (1-based) of an open "Help me,
// Miss Lala!" page is connected.
func (s *questState) lalaRequest(place uint32) (uint32, bool, error) {
	for _, config := range s.openNow() {
		requests := gamedata.IDs(config.ConfigData)
		if config.Type != activityTypePuzzleConnect || place == 0 || uint64(place) > uint64(len(requests)) {
			continue
		}
		lists, err := s.keyValues()
		if err != nil {
			return 0, true, err
		}
		if slices.Contains(keyValueKeys(lists[config.ID][puzzleConnectConnected]), requests[place-1]) {
			return 1, true, nil
		}
	}
	return 0, true, nil
}

// innLevel is the open Springtide Inn's level (9008) or its place's of group
// (9009).
func (s *questState) innLevel(subType, group uint32) (uint32, bool, error) {
	tables, err := townTables()
	if err != nil {
		return 0, true, err
	}
	for _, config := range s.openNow() {
		if config.Type != activityTypeTown2 {
			continue
		}
		lists, err := s.keyValues()
		if err != nil {
			return 0, true, err
		}
		state := townStateOf(config, lists[config.ID], tables.places)
		if subType == taskSubInnPlace {
			row, ok := state.places[group]
			if !ok {
				return 0, true, nil
			}
			return tables.places[row].Level, true, nil
		}
		return tables.configs[config.ConfigID].townLevel(state.earned), true, nil
	}
	return 0, true, nil
}

// What follows is read once for all the tasks a state works out: each task
// of these sub types read it again, and a pass goes over hundreds of tasks.
// A pass only writes the progress of tasks, none of this.

// submitted are the tasks the commander claimed.
func (s *questState) submitted() ([]db.ListSubmittedTasksRow, error) {
	if !s.read["submitted"] {
		rows, err := s.queries.ListSubmittedTasks(s.ctx, s.commanderID)
		if err != nil {
			return nil, err
		}
		s.claimed, s.read["submitted"] = rows, true
	}
	return s.claimed, nil
}

// activityLists are the lists the commander's activities keep, by activity
// and list (activityKeyValues).
type activityLists = map[uint32]map[uint32][]*protobuf.KEYVALUE_P11

// keyValues are the lists the commander's activities keep.
func (s *questState) keyValues() (activityLists, error) {
	if !s.read["lists"] {
		lists, err := activityKeyValues(s.ctx, s.queries, s.commanderID)
		if err != nil {
			return nil, err
		}
		s.lists, s.read["lists"] = lists, true
	}
	return s.lists, nil
}

// openNow are the activities running when the state first asked.
func (s *questState) openNow() []activityConfig {
	if !s.read["open"] {
		s.open, s.read["open"] = openActivities(time.Now()), true
	}
	return s.open
}
