package game

import (
	"slices"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// META Tactical Research tasks. A META ship's studied skill
// gains research EXP from the missions of its level
// (ship_meta_skilltask.skill_levelup_task: [task of task_meta_data_template,
// how many times it counts (0: no limit), EXP each time]): "Conduct 1
// Exercise", "Sortie and obtain 1 victory", "Win 1 battle with Hiryuu META
// in your fleet"... The client lists them with finish_cnt / limit and the
// EXP of each (MetaCharacterTacticsLayer:updateTaskListPanel, SC_63314.tasks)
// and takes the EXP the server gives from SC_63316 (MetaCharacterProxy,
// skill_level, skill_exp, day_exp, add_exp) [cliente:
// view/technology/metacharacter/metacharactertacticslayer.lua,
// controller/command/technology/metacharacter/metacharactertacticsrequestcommand.lua,
// model/proxy/metacharacterproxy.lua].
//
//   - a day gives at most gameset meta_skill_exp_max (30000) per ship, and
//     the first meta_skill_exp_double (9000) of it counts double: the page
//     shows "exp / meta_skill_exp_max" and the double tag while double_exp
//     is below meta_skill_exp_double [cliente: metacharactertacticslayer.lua];
//     a finish whose EXP doesn't fit in what is left at double rate isn't
//     doubled (wiki EN, META § Tactical Research: "this is counted as two
//     ticks", débil);
//   - each mission's count starts over when the skill levels up (wiki EN,
//     META: "this limit is reset upon each level up", débil);
//   - "Lv. N+" asks for an enemy fleet above N; Operation Siren's wins also
//     count for the other battle missions (180); a lost battle's kills count
//     for "Defeat 1 enemy" but not for "Defeat 1 enemy in Operation Siren"
//     (wiki EN, META Lab: "Every level+ listing requires >level", "OpSi
//     victories count for all battle tasks", "Defeat 1 enemy can increment on
//     lost battles, while Defeat 1 enemy in Operation Siren cannot", débil);
//   - which other battles count (Daily Raids, World Boss) and whether a day
//     already at its EXP cap still uses up a mission's count: sin fuente
//     (the campaign's and event maps', Siren's, and counted only while
//     EXP fits).
//
// The counts live in commander_activity_key_values: no activity has an id
// past metaTaskKeyBase, the activity is metaTaskKeyBase + the skill, the list
// the ship and the key the mission.

const metaTaskKeyBase = 0xFFF00000

// task_meta_data_template sub types (the ones TaskEvent carries: 11, 20,
// 27, 80 also count for the regular tasks; the others only for these)
const (
	metaSubWinWithShip   = 180 // a battle won with the ship in the fleet, target_id the enemy level
	metaSubSirenKill     = 300 // an enemy sunk in Operation Siren
	metaSubSirenWin      = 302 // a battle won in Operation Siren (target_id_2: with the ship in the fleet)
	metaSubLogCoordinate = 305 // a META ship's coordinates logged
	metaSubShowdown      = 306 // a META Showdown battle
	metaSubPortMission   = 308 // a port mission of Operation Siren

	// a lost campaign battle's kills: no task_data_template row has this
	// sub type, so only these missions read it ("Defeat 1 enemy", 11)
	metaSubDefeatEnemyLost = 1<<31 | TaskSubDefeatEnemy
)

// metaEventSubTypes are the mission sub types an event counts for: a Siren
// win also for the battle missions with a ship (180), a lost battle's kills
// for "Defeat 1 enemy" (wiki EN, débil; see above).
func metaEventSubTypes(subType uint32) []uint32 {
	switch subType {
	case metaSubSirenWin:
		return []uint32{metaSubSirenWin, metaSubWinWithShip}
	case metaSubDefeatEnemyLost:
		return []uint32{TaskSubDefeatEnemy}
	}
	return []uint32{subType}
}

// sirenMetaEvents are an Operation Siren battle's events for these missions:
// a won one's kills and win; a lost one's, nothing.
func sirenMetaEvents(win bool, kills int, level uint32, fleet []uint32) []TaskEvent {
	if !win {
		return nil
	}
	return []TaskEvent{
		{SubType: metaSubSirenKill, Count: uint32(kills)},
		{SubType: metaSubSirenWin, Target: level, Count: 1, Fleet: fleet},
	}
}

// campaignMetaLossEvent is a lost campaign battle's kills, for "Defeat 1
// enemy" (a won one's count with the tasks' own TaskSubDefeatEnemy).
func campaignMetaLossEvent(kills int) TaskEvent {
	return TaskEvent{SubType: metaSubDefeatEnemyLost, Count: uint32(kills)}
}

// metaTaskConfig is a task_meta_data_template row.
type metaTaskConfig struct {
	SubType   uint32 `json:"sub_type"`
	TargetID  string `json:"target_id"`
	TargetID2 string `json:"target_id_2"`
	TargetNum uint32 `json:"target_num"`
}

var metaTaskConfigs = sync.OnceValue(func() map[uint32]metaTaskConfig {
	rows, err := gamedata.Table[metaTaskConfig]("task_meta_data_template")
	if err != nil {
		logger.WithFields("Meta").Warn("Tactical Research tasks: " + err.Error())
		return map[uint32]metaTaskConfig{}
	}
	return rows
})

// metaTaskSubTypes are the sub types any META mission counts.
var metaTaskSubTypes = sync.OnceValue(func() map[uint32]bool {
	types := map[uint32]bool{}
	for _, config := range metaTaskConfigs() {
		types[config.SubType] = true
	}
	return types
})

// metaSkillExpLimits are gameset meta_skill_exp_max and meta_skill_exp_double.
var metaSkillExpLimits = sync.OnceValue(func() [2]uint32 {
	gameset, err := gamedata.Gameset()
	if err != nil {
		return [2]uint32{}
	}
	return [2]uint32{gameset["meta_skill_exp_max"], gameset["meta_skill_exp_double"]}
})

func metaNumber(s string) uint32 {
	n, _ := strconv.ParseUint(s, 10, 32)
	return uint32(n)
}

// metaTaskFinishes is how many times event counts for task config on ship.
func metaTaskFinishes(config metaTaskConfig, event TaskEvent, ship db.Ship) uint32 {
	if !slices.Contains(metaEventSubTypes(event.SubType), config.SubType) {
		return 0
	}
	switch config.SubType {
	case metaSubWinWithShip, metaSubSirenWin:
		// target_id the enemy fleet's level (above it), target_id_2 the ship to have in the fleet
		if level := metaNumber(config.TargetID); level > 0 && event.Target <= level {
			return 0
		}
		if group := metaNumber(config.TargetID2); group != 0 {
			if shipGroup(ship.TemplateID) != group || !slices.Contains(event.Fleet, ship.ID) {
				return 0
			}
		}
	}
	return event.Count / max(config.TargetNum, 1)
}

