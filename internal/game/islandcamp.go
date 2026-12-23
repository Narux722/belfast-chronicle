package game

// motor: the base camp of the island of Uncharted Summer: its
// buildings (activity type 97, BUILDING_BUFF_2: 4850), its crafting station
// (type 96, WORKBENCH: 4862) and the gifts made for eight ships (type 99,
// SCULPTURE: 4851). The island's map (95) and flower field (98) are in
// island.go; its materials are a virtual bag (41: 4852, drop type 1002).
//
// What the client fixes [client: model/vo/activityvos/
// buildingbuff2activity.lua, workbenchactivity.lua, sculptureactivity.lua;
// model/vo/workbenchformula.lua; controller/command/activity/
// activityoperationcommand.lua (BUILDING_BUFF, BUILDING_BUFF_2),
// workbenchcompositecommand.lua, sculptureactivityopcommand.lua;
// view/activity/backhills/anniversaryisland2023/ (the scene's mediator and
// the upgrade window); model/vo/activitybuff.lua; view/helper/buffhelper.lua;
// activity_event_building, activity_workbench_recipe,
// activity_giftmake_template, benefit_buff_template]:
//   - buildings: config_data is {the buildings, the squad's daily drops};
//     data1KeyValueList[2] each building's level (1 when absent) and data1
//     when the daily drops were last asked for. CS_11202 cmd 1 raises
//     building arg1 a level, taking material[level] from the bag (the
//     window refuses one above the camp's level, the average rounded down:
//     "you must level all areas equally"); cmd 2 is the scene asking for the
//     daily drops, once a day. The camp's own level is the list's entry of
//     config_id (27), what the buffs of the camp are read by
//     (benefit_condition ["activity", 4850, [27, level]]);
//   - crafting: cmd 1 makes formula arg1, arg2 times: unlocked by the
//     building of recipe_lock at its level, up to item_num times in all (0
//     no limit), its recipe taken from the bag and item_id given;
//     data1KeyValueList[1] counts what was made;
//   - gifts: cmd 1 moves gift arg1 to state arg2, the next of its own (1
//     unlocked, 2 drawn, 3 assembled, 4 finished; data1KeyValueList[1]);
//     unlocking takes consume from the bag, and the reply's award_list is
//     shown.
// From the wiki EN (Uncharted Summer, medium): each level of each building
// adds its buff's effect to the squad's daily drops ("+10%" a level: the
// benefit_effect of the building's buff row, stacking). When the gift's
// reward comes isn't said anywhere: it is given when it is finished (state
// 4, "(After giving gift)").
// The camp's own EXP, dorm and tactical class buffs are applied with every other
// (buildingLevelBuff, playerbuffs.go); the damage one is the client's own.

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeWorkbench     = 96 // ACTIVITY_TYPE_WORKBENCH
	activityTypeBuildingBuff2 = 97 // ACTIVITY_TYPE_BUILDING_BUFF_2
	activityTypeSculpture     = 99 // ACTIVITY_TYPE_SCULPTURE

	workbenchUseList   = 1 // data1KeyValueList[1]: formula -> times made
	sculptureStateList = 1 // data1KeyValueList[1]: gift -> state

	sculptureUnlocked = 1 // SculptureActivity.STATE_UNLOCK
	sculptureFinished = 4 // STATE_FINSIH
)

var (
	errBuildingUneven  = refusal{"building above the camp's level: the others first", resultFailed}
	errWorkbenchRecipe = refusal{"not a recipe, locked, or made as many times as it can be", resultFailed}
	errSculptureState  = refusal{"not a gift of the page, or not its next state", resultFailed}
)

// campRules is a BUILDING_BUFF_2's config_data: its buildings and the
// squad's daily drops.
func campRulesOf(config activityConfig) (buildings []uint32, daily [][]uint32) {
	var data []json.RawMessage
	_ = json.Unmarshal(config.ConfigData, &data)
	if len(data) > 0 {
		_ = json.Unmarshal(data[0], &buildings)
	}
	if len(data) > 1 {
		_ = json.Unmarshal(data[1], &daily)
	}
	return buildings, daily
}

// campLevels are the buildings' levels (1 when absent).
func campLevels(buildings []uint32, list []*protobuf.KEYVALUE_P11) map[uint32]uint32 {
	levels := map[uint32]uint32{}
	for _, id := range buildings {
		levels[id] = 1
	}
	for _, entry := range list {
		if _, ok := levels[entry.GetKey()]; ok && entry.GetValue() > 0 {
			levels[entry.GetKey()] = entry.GetValue()
		}
	}
	return levels
}

// campLevel is GetTotalBuildingLevel: the buildings' average level, rounded
// down.
func campLevel(levels map[uint32]uint32) uint32 {
	if len(levels) == 0 {
		return 1
	}
	sum := uint32(0)
	for _, level := range levels {
		sum += level
	}
	return sum / uint32(len(levels))
}

// benefitEffects are benefit_buff_template's benefit_effect, by row, when it
// is a number.
var benefitEffects = sync.OnceValue(func() map[uint32]uint32 {
	effects := map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		BenefitEffect string `json:"benefit_effect"`
	}]("benefit_buff_template")
	if err != nil {
		return effects
	}
	for id, row := range rows {
		if n, err := strconv.ParseUint(row.BenefitEffect, 10, 32); err == nil {
			effects[id] = uint32(n)
		}
	}
	return effects
})

// campInfo is the camp as the client reads it: the buildings' levels and
// the camp's own, under config_id.
func campInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	buildings, _ := campRulesOf(config)
	levels := campLevels(buildings, lists[buildingLevelList])
	var entries []*protobuf.KEYVALUE_P11
	for _, id := range buildings {
		entries = append(entries, &protobuf.KEYVALUE_P11{Key: &id, Value: ptr(levels[id])})
	}
	if config.ConfigID != 0 {
		entries = append(entries, &protobuf.KEYVALUE_P11{Key: ptr(config.ConfigID), Value: ptr(campLevel(levels))})
	}
	info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{
		{Key: ptr(uint32(virtualBagList)), ValueList: lists[virtualBagList]},
		{Key: ptr(uint32(buildingLevelList)), ValueList: entries},
	}
}

func ptr[T any](v T) *T { return &v }

// campOperation is the camp's CS_11202: cmd 1 raises a building, cmd 2 asks
// for the squad's daily drops.
func (game *Game) campOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		switch req.GetCmd() {
		case 1:
			tx.questStateChanged() // motor: the camp's building tasks, 410 (questmore.go)
			return tx.raiseCampBuilding(config, req.GetArg1())
		case 2:
			drops, err := tx.campDailyDrops(config, time.Now())
			if err != nil {
				return err
			}
			reply.AwardList = drops
			return tx.grantDrops(drops)
		}
		return errActivityUnhandled
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// raiseCampBuilding raises a building of the camp one level, taking its
// material: one not above the camp's level.
func (tx *Tx) raiseCampBuilding(config activityConfig, building uint32) error {
	buildings, _ := campRulesOf(config)
	row, ok := buildingConfigs()[building]
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	levels := campLevels(buildings, lists[config.ID][buildingLevelList])
	level, ofCamp := levels[building]
	if !ok || !ofCamp {
		return errBuildingNotOfPage
	}
	if int(level) >= len(row.Buff) || int(level) > len(row.Material) {
		return errBuildingTop
	}
	if level > campLevel(levels) {
		return errBuildingUneven
	}
	for _, cost := range row.Material[level-1] {
		if len(cost) < 3 {
			continue
		}
		owner := config.ID
		if cost[0] > dropTypeUseActivityDrop {
			owner = activityDropTypes[cost[0]].ActivityID
		}
		if err := tx.spendActivityItem(owner, cost[1], cost[2]); err != nil {
			return err
		}
	}
	levels[building] = level + 1
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, buildingLevelList, building, level+1); err != nil {
		return err
	}
	if config.ConfigID == 0 {
		return nil
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, buildingLevelList, config.ConfigID, campLevel(levels))
}

// campDailyDrops are the squad's drops of the day, raised by the buildings'
// levels, once a server day (data1 when); nil the second time.
func (tx *Tx) campDailyDrops(config activityConfig, now time.Time) ([]*protobuf.DROPINFO, error) {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	if state.Data1 != 0 && sameServerDay(time.Unix(int64(state.Data1), 0), now) {
		return nil, nil
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	buildings, daily := campRulesOf(config)
	bonus := uint32(0)
	for id, level := range campLevels(buildings, lists[config.ID][buildingLevelList]) {
		if buffs := buildingConfigs()[id].Buff; level >= 1 && int(level) <= len(buffs) {
			bonus += benefitEffects()[buffs[level-1]]
		}
	}
	var drops []*protobuf.DROPINFO
	for _, drop := range daily {
		if len(drop) >= 3 {
			drops = append(drops, dropInfo(drop[0], drop[1], drop[2]*(100+bonus)/100))
		}
	}
	state.Data1 = uint32(now.Unix())
	return drops, tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// activity_workbench_recipe row
type workbenchRecipe struct {
	Recipe     [][]uint32      `json:"recipe"`      // [[type, item, count], ...]
	ItemNum    uint32          `json:"item_num"`    // times it can be made, 0 no limit
	ItemID     []uint32        `json:"item_id"`     // [type, id, count]
	RecipeLock json.RawMessage `json:"recipe_lock"` // [1, building, level] or ""
}

var workbenchRecipes = sync.OnceValue(func() map[uint32]workbenchRecipe {
	rows, err := gamedata.Table[workbenchRecipe]("activity_workbench_recipe")
	if err != nil {
		return map[uint32]workbenchRecipe{}
	}
	return rows
})

// workbenchOperation is the crafting station's CS_11202: cmd 1 makes a
// formula arg2 times.
func (game *Game) workbenchOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		drops, err := tx.craftFormula(config, req.GetArg1(), req.GetArg2(), time.Now())
		if err != nil {
			return err
		}
		tx.questStateChanged() // motor: the camp's furniture tasks, 413 (questmore.go)
		reply.AwardList = drops
		return tx.grantDrops(drops)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// craftFormula makes a formula repeats times: what it gives.
func (tx *Tx) craftFormula(config activityConfig, formula, repeats uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	row, ok := workbenchRecipes()[formula]
	if !ok || repeats == 0 || len(row.ItemID) < 3 {
		return nil, errWorkbenchRecipe
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	var lock []uint32
	if json.Unmarshal(row.RecipeLock, &lock) == nil && len(lock) >= 3 && lock[0] == 1 {
		level := uint32(1)
		for _, camp := range openActivities(now) {
			if camp.Type != activityTypeBuildingBuff2 {
				continue
			}
			for _, entry := range lists[camp.ID][buildingLevelList] {
				if entry.GetKey() == lock[1] && entry.GetValue() > 0 {
					level = entry.GetValue()
				}
			}
		}
		if level < lock[2] {
			return nil, errWorkbenchRecipe
		}
	}
	made := uint32(0)
	for _, entry := range lists[config.ID][workbenchUseList] {
		if entry.GetKey() == formula {
			made = entry.GetValue()
		}
	}
	if row.ItemNum > 0 && repeats > row.ItemNum-min(row.ItemNum, made) {
		return nil, errWorkbenchRecipe
	}
	for _, cost := range row.Recipe {
		if len(cost) < 3 {
			continue
		}
		owner, ok := activityItemDrop(cost[0])
		if !ok {
			return nil, errWorkbenchRecipe
		}
		if err := tx.spendActivityItem(owner, cost[1], cost[2]*repeats); err != nil {
			return nil, err
		}
	}
	if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{
		CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: workbenchUseList, ItemKey: formula, Value: repeats,
	}); err != nil {
		return nil, err
	}
	return []*protobuf.DROPINFO{dropInfo(row.ItemID[0], row.ItemID[1], row.ItemID[2]*repeats)}, nil
}

// activity_giftmake_template row
type sculptureGift struct {
	Consume       []uint32   `json:"consume"`        // [type, item, count]
	RewardDisplay [][]uint32 `json:"reward_display"` // [[type, id, count], ...]
}

var sculptureGifts = sync.OnceValue(func() map[uint32]sculptureGift {
	rows, err := gamedata.Table[sculptureGift]("activity_giftmake_template")
	if err != nil {
		return map[uint32]sculptureGift{}
	}
	return rows
})

// sculptureOperation is the gifts' CS_11202: cmd 1 moves a gift to its next
// state.
func (game *Game) sculptureOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		gift, state := req.GetArg1(), req.GetArg2()
		row, ok := sculptureGifts()[gift]
		if !ok || !containsID(config.ConfigData, gift) || state > sculptureFinished {
			return errSculptureState
		}
		lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		current := uint32(0)
		for _, entry := range lists[config.ID][sculptureStateList] {
			if entry.GetKey() == gift {
				current = entry.GetValue()
			}
		}
		if state != current+1 {
			return errSculptureState
		}
		if state == sculptureUnlocked && len(row.Consume) >= 3 {
			owner, ok := activityItemDrop(row.Consume[0])
			if !ok {
				return errSculptureState
			}
			if err := tx.spendActivityItem(owner, row.Consume[1], row.Consume[2]); err != nil {
				return err
			}
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, sculptureStateList, gift, state); err != nil {
			return err
		}
		tx.questStateChanged() // motor: the camp's gift tasks, 414 (questmore.go)
		if state == sculptureFinished {
			reply.AwardList = configDrops(row.RewardDisplay)
			return tx.grantDrops(reply.AwardList)
		}
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
