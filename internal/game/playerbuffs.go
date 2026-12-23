package game

// The player's own benefit buffs (Player.buff_list, SC_11015) and the
// backyard's EXP buffs.
//
// What the client fixes [client: model/proxy/playerproxy.lua on(11015);
// model/vo/commonbuff.lua isActivate; model/vo/activitybuff.lua isActivate;
// view/helper/buffhelper.lua GenBuffsForActivity, GetBenefitTypeBuffs,
// GetBackYardExpBuffs; view/backyard/ship/cards/backyardshipcard.lua
// GetBaseExp; controller/command/item/useitemcommand.lua and
// controller/command/backyard/addfoodcommand.lua (usage_food)]:
//   - SC_11015 replaces the player's buff list (id, timestamp). A CommonBuff
//     counts while the server's time is at most its timestamp, whatever its
//     benefit_condition; the backyard's right panel shows the dorm_exp ones
//     (CourtYardRightPanel, GetBackYardPlayerBuffs).
//   - A meal (usage_food) is usage_arg [food, buff, seconds]: on result 0
//     the client adds the food itself (AddFoodCommand) and nothing else, so
//     its buff is the server's to give, through SC_11015.
//   - The backyard EXP of a tick is multiplied by 1 + Σ benefit_effect/100
//     of the dorm_exp buffs active: the player's and the activities' (the
//     buffs an activity earned as drops, GetBuffList; BUFF 30: config_id or
//     config_data; the buildings 67: config_data's buildings, 97: those of
//     config_data[1] and config_id, every buff of each; the PT pages with
//     buffs 74/174: data3_list, the buffs in force). An ActivityBuff counts
//     while its activity runs, the PT pages' only in their buff_time, and
//     while its benefit_condition holds ("activity": that activity runs, and
//     on a building page a third value other than 0; "lv": the commander's
//     level; "chapter" and "dungeon": always; none: always; anything else,
//     never). The Atelier link's buffs (88) are none of them dorm_exp in
//     9.3.397 and are not read.
// A meal eaten again adds its time to what is left, up to the buff's
// max_time from now (24 h for the three meals) [base: 07 §3.3]. Before this
// the login sent an empty SC_11015 and no meal gave its buff: the Dorm's
// +5/10/20% never counted, neither on the server nor in the game.
//
// The activity buffs count for the ticks inside their activity's window, the
// player's up to their timestamp; the conditions are read at the
// settlement. Kept in commander_activity_key_values: the synthetic activity
// playerBuffStore, list playerBuffList, item the buff, value its timestamp
// (expired entries stay: they still count for ticks not settled yet).

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	// playerBuffStore is the synthetic activity holding the player's buffs
	// (eventdailies.go uses 990000002)
	playerBuffStore = 990000003
	playerBuffList  = 1
	// benefitDormExp is BuffUsageConst.DORM_EXP
	benefitDormExp = "dorm_exp"
)

// benefitBuff is a benefit_buff_template row as the backyard reads it.
type benefitBuff struct {
	kind      string // benefit_type
	effect    float64
	maxTime   int64
	condition json.RawMessage
}

var benefitBuffs = sync.OnceValue(func() map[uint32]benefitBuff {
	rows, err := gamedata.Table[struct {
		BenefitType      string          `json:"benefit_type"`
		BenefitEffect    json.RawMessage `json:"benefit_effect"`
		MaxTime          json.RawMessage `json:"max_time"`
		BenefitCondition json.RawMessage `json:"benefit_condition"`
	}]("benefit_buff_template")
	buffs := map[uint32]benefitBuff{}
	if err != nil {
		logger.WithFields("Buffs").Warn("benefit_buff_template: " + err.Error())
		return buffs
	}
	for id, row := range rows {
		buffs[id] = benefitBuff{kind: row.BenefitType, effect: luaNumber(row.BenefitEffect), maxTime: int64(luaNumber(row.MaxTime)), condition: row.BenefitCondition}
	}
	return buffs
})

// playerBuffInfo is SC_11015: the player's buffs active at now.
func playerBuffInfo(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (*protobuf.SC_11015, error) {
	stored, err := queries.ActivityKeyList(ctx, commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return nil, err
	}
	msg := &protobuf.SC_11015{}
	for _, id := range slices.Sorted(maps.Keys(stored)) {
		if int64(stored[id]) >= now.Unix() {
			msg.BuffList = append(msg.BuffList, &protobuf.BENEFITBUFF{Id: proto.Uint32(id), Timestamp: proto.Uint32(stored[id])})
		}
	}
	return msg, nil
}

// addPlayerBuff gives the player a buff for seconds more: from its
// timestamp while it lasts, from now otherwise, at most its max_time from
// now. SC_11015 tells the client.
func (tx *Tx) addPlayerBuff(id uint32, seconds int64, now time.Time) error {
	buff, ok := benefitBuffs()[id]
	if !ok || seconds <= 0 {
		logger.WithFields("Buffs", logger.FieldValue("buff", id)).Warn("player buff unknown or without time: not given")
		return nil
	}
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return err
	}
	until := max(int64(stored[id]), now.Unix()) + seconds
	if buff.maxTime > 0 {
		until = min(until, now.Unix()+buff.maxTime)
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList, id, uint32(min(until, math.MaxUint32))); err != nil {
		return err
	}
	push, err := playerBuffInfo(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return err
	}
	tx.push(push)
	return nil
}

// addMealBuff is the buff of count meals (usage_arg [food, buff, seconds]),
// nothing for a meal without one.
func (tx *Tx) addMealBuff(use itemUse, count uint32) error {
	if use.mealBuff == 0 || count == 0 {
		return nil
	}
	return tx.addPlayerBuff(use.mealBuff, use.mealTime*int64(count), time.Now())
}

// dormBuff is a dorm_exp buff of the training: its benefit_effect and the
// span of ticks it counts for, [from, to] (to 0: no end).
type dormBuff struct {
	effect   float64
	from, to int64
}

// dormExpBuffs are the dorm_exp buffs of the commander at now
// (BuffHelper.GetBackYardExpBuffs): the player's, until their timestamp, and
// the running activities', for their window.
func (tx *Tx) dormExpBuffs(commander db.Commander, now time.Time) ([]dormBuff, error) {
	all := benefitBuffs()
	var buffs []dormBuff
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(stored)) {
		if buff := all[id]; buff.kind == benefitDormExp {
			effect := dormMealEffectExt(id, buff.effect) // motor: an extension point (motor_ext.go)
			buffs = append(buffs, dormBuff{effect: effect, to: int64(stored[id])})
		}
	}
	own, err := commanderActivities(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return nil, err
	}
	running := func(id uint32) bool {
		if _, open := openActivity(id, now); open {
			return true
		}
		_, ok := own[id]
		return ok
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	resources, err := resourceMap(tx.ctx, tx.Queries, tx.commanderID) // motor: the "pt" conditions
	if err != nil {
		return nil, err
	}
	configs := openActivities(now)
	for _, id := range slices.Sorted(maps.Keys(own)) {
		if config, ok := activityConfigs[id]; ok && !slices.ContainsFunc(configs, func(c activityConfig) bool { return c.ID == id }) {
			config.Time = gamedata.Window{End: time.Unix(int64(own[id]), 0)}
			if own[id] == 0 {
				config.Time = gamedata.Window{Always: true}
			}
			configs = append(configs, config)
		}
	}
	for _, config := range configs {
		from, to := int64(0), int64(0)
		if !config.Time.Always {
			if !config.Time.Start.IsZero() {
				from = config.Time.Start.Unix()
			}
			if !config.Time.End.IsZero() {
				to = config.Time.End.Unix()
			}
		}
		for _, id := range activityBuffIDs(config, lists[config.ID], now) {
			buff := all[id]
			if buff.kind != benefitDormExp || !benefitConditionHolds(buff.condition, config, commander, running, resources) {
				continue
			}
			buffs = append(buffs, dormBuff{effect: buff.effect, from: from, to: to})
		}
	}
	return buffs, nil
}

// activityBuffIDs are the buffs an activity gives (GenBuffsForActivity): the
// ones earned as drops and its type's own; none from a PT page out of its
// buff_time.
func activityBuffIDs(config activityConfig, lists map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) []uint32 {
	var ids []uint32
	for _, entry := range lists[activityBuffList] {
		ids = append(ids, entry.GetKey())
	}
	switch config.Type {
	case activityTypeBuff:
		if config.ConfigID != 0 {
			ids = append(ids, config.ConfigID)
		} else {
			ids = append(ids, gamedata.IDs(config.ConfigData)...)
		}
	case activityTypeBuildingBuff:
		for _, building := range gamedata.IDs(config.ConfigData) {
			ids = append(ids, buildingLevelBuff(building, lists)...) // motor: its level's buff only (buildingLevelBuff)
		}
	case activityTypeBuildingBuff2:
		var data []json.RawMessage
		var buildings []uint32
		if json.Unmarshal(config.ConfigData, &data) == nil && len(data) > 0 {
			buildings = gamedata.IDs(data[0])
		}
		if config.ConfigID > 0 {
			buildings = append(buildings, config.ConfigID)
		}
		for _, building := range buildings {
			ids = append(ids, buildingLevelBuff(building, lists)...) // motor: its level's buff only (buildingLevelBuff)
		}
	case activityTypePTBuff, activityTypePTBuffMark2:
		row, ok := eventPages().pts[config.ConfigID]
		if !ok || !ptInBuffTime(row, now) {
			return nil // ActivityBuff:isActivate, isInBuffTime
		}
		ids = append(ids, ptBuffsInForce(ptBuffGroups(row), lists[ptBuffLevelList])...)
	}
	return ids
}

// buildingLevelBuff is the buff of a building at its level (motor, buff audit
// of 2026-12-06): activity_event_building.buff has one per level (Manjuu
// Café: Combat Insight I, II, III) and a building is at
// data1KeyValueList[2]'s level, 1 when absent. The client's
// ActivityBuff:isActivate holds for every level's (a list condition returns
// true before its level check), so they were all added
// up; the wiki gives one per level (Manjuu Campus: "Level 1 3%, Level 2 4%,
// Level 3 5%").
//
// The Base Camp of Uncharted Summer (27) has four kinds, each with its four
// levels one after another: the EXP of the sorties, their damage (the client's),
// the Tactical Class and the Dorm. All four count, as the game's page and the wiki
// list them for each level. Every one of those says its level (benefit_condition
// ["activity", 4850, [27, level]]), and so do others by their place.
func buildingLevelBuff(building uint32, lists map[uint32][]*protobuf.KEYVALUE_P11) []uint32 {
	buffs := buildingConfigs()[building].Buff
	level := uint32(1)
	for _, entry := range lists[buildingLevelList] {
		if entry.GetKey() == building && entry.GetValue() > 0 {
			level = entry.GetValue()
		}
	}
	if len(buffs) == 0 {
		return nil
	}
	if own := buildingOwnLevels(building); len(own) == len(buffs) {
		level = min(level, slices.Max(own))
		var held []uint32
		for i, buff := range buffs {
			if own[i] == level {
				held = append(held, buff)
			}
		}
		return held
	}
	return buffs[min(int(level), len(buffs))-1 : min(int(level), len(buffs))]
}

// buildingOwnLevels are the levels a building's buffs say they are of, in their
// order; fewer than its buffs when some are of another building (the ones most
// share, whose condition names the first event's) or say none.
func buildingOwnLevels(building uint32) []uint32 {
	var levels []uint32
	for _, id := range buildingConfigs()[building].Buff {
		var condition []json.RawMessage
		var at []uint32
		if json.Unmarshal(benefitBuffs()[id].condition, &condition) == nil && len(condition) >= 3 && json.Unmarshal(condition[2], &at) == nil && len(at) == 2 && at[0] == building {
			levels = append(levels, at[1])
		}
	}
	return levels
}

// benefitConditionHolds is ActivityBuff:isActivate's benefit_condition for a
// buff of config's activity.
func benefitConditionHolds(raw json.RawMessage, config activityConfig, commander db.Commander, running func(uint32) bool, resources map[uint32]uint32) bool {
	var text string
	if len(raw) == 0 || string(raw) == "null" || (json.Unmarshal(raw, &text) == nil && text == "") {
		return true // noEmptyStr: no condition
	}
	if text != "" {
		return false // a string is {"item", id}: no case
	}
	var parts []json.RawMessage
	var kind string
	if json.Unmarshal(raw, &parts) != nil || len(parts) == 0 || json.Unmarshal(parts[0], &kind) != nil {
		return false
	}
	switch kind {
	case "chapter", "dungeon":
		return true
	case "lv":
		var op string
		if len(parts) < 3 || json.Unmarshal(parts[1], &op) != nil {
			return false
		}
		level, n := float64(commander.Level), luaNumber(parts[2])
		switch op {
		case "<=":
			return level <= n
		case "<":
			return level < n
		case "==":
			return level == n
		case ">=":
			return level >= n
		case ">":
			return level > n
		}
		return false
	case "pt": // motor: a player resource in [min, max) (ActivityBuff:isActivate, buff audit)
		if len(parts) < 4 {
			return false
		}
		value := float64(resources[uint32(luaNumber(parts[1]))])
		return luaNumber(parts[2]) <= value && value < luaNumber(parts[3])
	case "activity":
		if len(parts) < 2 || !running(uint32(luaNumber(parts[1]))) {
			return false
		}
		if config.Type == activityTypeBuildingBuff || config.Type == activityTypeBuildingBuff2 {
			// the client: true when the third value isn't 0 (the building
			// level check after it is never reached with a list)
			return len(parts) >= 3 && string(parts[2]) != "0"
		}
		return true
	}
	return false
}

// dormBuffTicks is Σ benefit_effect/100 over the ticks first..last each buff
// covers: tick i ends at load + i*period and counts when that is inside the
// buff's span.
func dormBuffTicks(buffs []dormBuff, load, period, first, last int64) float64 {
	if period <= 0 || last < first {
		return 0
	}
	total := 0.0
	for _, buff := range buffs {
		from, to := first, last
		if buff.from > load {
			from = max(from, (buff.from-load+period-1)/period)
		}
		if buff.to > 0 {
			if buff.to < load {
				continue
			}
			to = min(to, (buff.to-load)/period)
		}
		if to >= from {
			total += buff.effect / 100 * float64(to-from+1)
		}
	}
	return total
}
