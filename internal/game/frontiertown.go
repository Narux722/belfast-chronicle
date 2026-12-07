package game

// motor: the frontier town (activity type 116, TOWN): 5523, the
// "Wild West Vacation Log" of the 2024-08 anniversary (Windborne Steel Wings).
//
// What the client fixes [cliente: model/vo/activityvos/townactivity.lua;
// model/vo/town/townworkplace.lua, townbubbleslot.lua; controller/command/
// activity/activitytownopcommand.lua; view/activity/town/townmediator.lua,
// towninfopage.lua; view/activity/sixyearustaskscene.lua and its mediator;
// controller/command/task/submitactivetaskcommand.lua (updateTaskBagData);
// model/vo/task/task.lua (isCircle); model/vo/drop.lua (virtual_type 27 and
// 28); gametip town_help; activity_town_level, activity_town_work_level;
// gameset activity_town_bubble, activity_town_favor]:
//   - data1 is the Prosperity (exp), data2 the town's level (from 1);
//     date1_key_value_list: 1 the worksites (key the level row, value when it
//     started producing), 2 the pioneers' slots in order (key the ship, value
//     when its bubbles started), 3 the ingots settled (units, millions,
//     billions);
//   - a producing worksite (type 1) gives gold_gain a second since its start,
//     raised by the summed gold_gain of the type 2 ones (ten thousandths);
//     the ingots usable are the settled ones plus that, up to the level's
//     gold_max;
//   - CS_11202 cmd 1 raises the town: its level's exp and gold reached, the
//     gold paid, the worksites of the new level's unlock_work[1] open at
//     number[1], when every worksite's ingots were settled; cmd 2 raises a
//     worksite (arg1 its row): the row's town_level reached and its gold
//     paid, the next row of its group starting at number[1], and its
//     exp_display in Prosperity in award_list (the page shows it as what the
//     next level gives, and the scene shows the reply's awards); cmd 3 sets
//     pioneers (kvargs1 {slot, ship}; a slot's clock starts with its first
//     ship); cmd 4 claims the bubbles of the slots of arg_list (one every
//     activity_town_bubble[1][1] seconds up to [2][1]; their clocks start
//     again at number); cmd 5 settles every worksite's ingots at number[2];
//   - a drop of Prosperity (virtual_type 27) adds to data1; one of Ingots
//     (virtual_type 28) to the ingots settled, a thousand each
//     (TownActivity:IsOverGold; the drop's own case adds the bare count, so
//     the town is pushed after one);
//   - the tasks (5534 and 5536, ActivityConst.SIX_YEAR_US_TASK_ACT_ID and
//     _2): "Reach Town Level N" (sub type 9002) and "Reach <worksite> Lv. N"
//     (9003, target_id its group) show the progress the server sends;
//     "Submit 1,000,000 ingots" (type 16, sub type 1006) shows the ingots
//     usable and takes target_num of them when claimed (the scene settles
//     first), open again after.
// Pioneers gain more affinity from sorties (town_help): activity_town_favor,
// a gameset the client doesn't read, a win.
// What a bubble gives has no source ("a small amount of ingots"): the
// layer's. The stories the town's level asks for (story) only
// the client knows whether they were read: not checked.

import (
	"maps"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	activityTypeFrontierTown = 116 // ACTIVITY_TYPE_TOWN

	frontierPlaceProduce = 1 // TownWorkplace.TYPE.NUMBER
	frontierPlaceRatio   = 2 // TYPE.RATIO

	vitemTypeTownExp  = 27 // item_virtual_data_statistics.virtual_type
	vitemTypeTownGold = 28
	// an Ingots drop is a thousand of the town's gold (TownActivity:IsOverGold)
	frontierIngot = 1000

	// TaskSubTownLevel and TaskSubTownPlace are task_data_template sub types
	// 9002 and 9003: the town's level and a worksite's (target_id its group)
	TaskSubTownLevel = 9002
	TaskSubTownPlace = 9003
	// taskSubVitem is sub type 1006, TASK_SUB_TYPE_VITEM: an activity's item
	// held (target_id its drop type, target_id_2 the item)
	taskSubVitem = 1006

	// the town's state, kept as key-value lists (not sent as such)
	frontierPlaces     = 0xB0FF7401 // group -> level row
	frontierPlaceStart = 0xB0FF7402 // group -> start
	frontierSlotShip   = 0xB0FF7403 // slot -> ship
	frontierSlotStart  = 0xB0FF7404 // slot -> start
	frontierGold       = 0xB0FF7405 // 1, 2: settled (low 9 digits, high)
)

var (
	errFrontierTown  = refusal{"the town is at its top level", resultFailed}
	errFrontierPlace = refusal{"not a worksite of the town, at its top, or the town's level too low", resultFailed}
	errFrontierSlot  = refusal{"not a pioneer's slot, a ship of the commander's, or a ship in two slots", resultFailed}
)

// itemOf is the town's item of a kind (exp or gold).
func frontierItemOf(items map[uint32]uint32, town uint32) uint32 {
	for _, id := range slices.Sorted(maps.Keys(items)) {
		if items[id] == town {
			return id
		}
	}
	return 0
}

// frontierState is a commander's town.
type frontierState struct {
	exp, level     uint32
	places, starts map[uint32]uint32 // by group
	ships, clocks  map[uint32]uint32 // by slot
	gold           uint64            // settled
}

// saveFrontier stores the town.
func (tx *Tx) saveFrontier(config activityConfig, state db.CommanderActivity, s frontierState) error {
	state.Data1, state.Data2 = s.exp, s.level
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	set := func(list, key, value uint32) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, list, key, value)
	}
	for group, id := range s.places {
		if err := set(frontierPlaces, group, id); err != nil {
			return err
		}
		if err := set(frontierPlaceStart, group, s.starts[group]); err != nil {
			return err
		}
	}
	for slot, ship := range s.ships {
		if err := set(frontierSlotShip, slot, ship); err != nil {
			return err
		}
		if err := set(frontierSlotStart, slot, s.clocks[slot]); err != nil {
			return err
		}
	}
	if err := set(frontierGold, 1, uint32(s.gold%townBillion)); err != nil {
		return err
	}
	return set(frontierGold, 2, uint32(s.gold/townBillion))
}

// taskRepeats is Task:isCircle for an activity's task: claimed, it is open
// again.
func taskRepeats(config taskConfig) bool {
	if config.Type != taskTypeActivityRepeat {
		return false
	}
	switch config.SubType {
	case taskSubVitem, taskSubVitems, 20, 122:
		return true
	}
	return false
}

