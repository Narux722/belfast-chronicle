package game

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// META Tactical Research tasks. A META ship's studied skill
// gains research EXP from the missions of its level
// (ship_meta_skilltask.skill_levelup_task: [task of task_meta_data_template,
// how many times it counts (0: no limit), EXP each time]): "Conduct 1
// Exercise", "Sortie and obtain 1 victory", "Win 1 battle with Hiryuu META
// in your fleet"... The client lists them with finish_cnt / limit and the
// EXP of each (MetaCharacterTacticsLayer:updateTaskListPanel, SC_63314.tasks)
// and takes the EXP the server gives from SC_63316 (MetaCharacterProxy,
// skill_level, skill_exp, day_exp, add_exp) [client:
// view/technology/metacharacter/metacharactertacticslayer.lua,
// controller/command/technology/metacharacter/metacharactertacticsrequestcommand.lua,
// model/proxy/metacharacterproxy.lua].
//
//   - a day gives at most gameset meta_skill_exp_max (30000) per ship, and
//     the first meta_skill_exp_double (9000) of it counts double: the page
//     shows "exp / meta_skill_exp_max" and the double tag while double_exp
//     is below meta_skill_exp_double [client: metacharactertacticslayer.lua];
//     a finish whose EXP doesn't fit in what is left at double rate isn't
//     doubled (wiki EN, META § Tactical Research: "this is counted as two
//     ticks", weak);
//   - each mission's count starts over when the skill levels up (wiki EN,
//     META: "this limit is reset upon each level up", weak);
//   - "Lv. N+" asks for an enemy fleet above N; Operation Siren's wins also
//     count for the other battle missions (180); a lost battle's kills count
//     for "Defeat 1 enemy" but not for "Defeat 1 enemy in Operation Siren"
//     (wiki EN, META Lab: "Every level+ listing requires >level", "OpSi
//     victories count for all battle tasks", "Defeat 1 enemy can increment on
//     lost battles, while Defeat 1 enemy in Operation Siren cannot", weak);
//   - which other battles count (Daily Raids, World Boss) and whether a day
//     already at its EXP cap still uses up a mission's count: no source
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
// for "Defeat 1 enemy" (wiki EN, weak; see above).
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

// countMetaTasks counts events for the Tactical Research missions of the
// commander's META ships and gives the EXP: the SC_63316 entries of the
// skills that gained some.
func countMetaTasks(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent, now time.Time, shared *commanderShips) ([]*protobuf.SKILL_INFO, error) {
	var relevant []TaskEvent
	for _, event := range events {
		if event.Count > 0 && slices.ContainsFunc(metaEventSubTypes(event.SubType), func(s uint32) bool { return metaTaskSubTypes()[s] }) {
			relevant = append(relevant, event)
		}
	}
	if len(relevant) == 0 || len(metaTacticsSkills) == 0 {
		return nil, nil
	}
	ships, err := dockShips(ctx, queries, commanderID, shared)
	if err != nil {
		return nil, err
	}
	var ids []uint32
	for _, ship := range ships {
		if _, meta := metaTacticsSkills[ship.TemplateID]; meta {
			ids = append(ids, ship.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tx := newTx(ctx, queries, commanderID)
	tactics, err := tx.loadMetaTactics(ids, metaDay(now))
	if err != nil {
		return nil, err
	}
	limits := metaSkillExpLimits()
	var updates []*protobuf.SKILL_INFO
	for _, t := range tactics {
		skill := t.state.SkillID
		if skill == 0 || !t.isResearchSkill(skill) {
			continue
		}
		level, top := t.skillLevel(skill), metaSkillMaxLevel(skill)
		row, ok := metaSkillTasksByLevel[skill][level]
		if level == 0 || level >= top || !ok || t.state.DayExp >= limits[0] {
			continue
		}
		counts, err := queries.ActivityKeyList(ctx, commanderID, metaTaskKeyBase+skill, t.ship.ID)
		if err != nil {
			return nil, err
		}
		gained := uint32(0)
		for _, entry := range row.LevelupTasks {
			if len(entry) < 3 {
				continue
			}
			task, limit, exp := entry[0], entry[1], entry[2]
			config, ok := metaTaskConfigs()[task]
			if !ok {
				continue
			}
			finishes := uint32(0)
			for _, event := range relevant {
				finishes += metaTaskFinishes(config, event, t.ship)
			}
			if limit > 0 {
				finishes = min(finishes, limit-min(counts[task], limit))
			}
			counted := uint32(0)
			for range finishes {
				if t.state.DayExp+gained >= limits[0] || limit > 0 && counts[task]+counted >= limit {
					break
				}
				// motor: a finish in the double part counts as two ticks, and
				// isn't doubled when only one is left (the wikis EN and CN:
				// "counted as two ticks", 剩余次数不满2次时不生效; weak)
				add, ticks := exp, uint32(1)
				if t.state.DoubleExp+exp <= limits[1] && (limit == 0 || limit-counts[task]-counted >= 2) {
					add, ticks = 2*exp, 2
					t.state.DoubleExp += exp
				}
				gained += min(add, limits[0]-t.state.DayExp-gained)
				counted += ticks
			}
			if counted > 0 {
				if err := queries.SetActivityKeyValue(ctx, commanderID, metaTaskKeyBase+skill, t.ship.ID, task, counts[task]+counted); err != nil {
					return nil, err
				}
			}
		}
		if gained == 0 {
			continue
		}
		exp := gained
		for _, s := range t.skills {
			if s.SkillID == skill {
				exp += s.Exp
			}
		}
		up := false
		for level < top {
			next, ok := metaSkillTasksByLevel[skill][level]
			if !ok || exp < next.NeedExp {
				break
			}
			exp -= next.NeedExp
			level++
			up = true
		}
		if level >= top {
			exp = 0
		}
		if up {
			// the missions' counts start over with the new level
			if err := queries.DeleteActivityKeyList(ctx, commanderID, metaTaskKeyBase+skill, t.ship.ID); err != nil {
				return nil, err
			}
		}
		t.state.DayExp += gained
		if err := tx.SetShipSkillExp(ctx, db.SetShipSkillExpParams{Level: level, Exp: exp, ShipID: t.ship.ID, SkillID: skill}); err != nil {
			return nil, err
		}
		if err := tx.saveMetaTactics(t.state); err != nil {
			return nil, err
		}
		updates = append(updates, &protobuf.SKILL_INFO{
			ShipId:     proto.Uint32(t.ship.ID),
			SkillId:    proto.Uint32(skill),
			SkillLevel: proto.Uint32(level),
			SkillExp:   proto.Uint32(exp),
			DayExp:     proto.Uint32(t.state.DayExp),
			AddExp:     proto.Uint32(gained),
		})
	}
	return updates, nil
}

// metaTaskList is SC_63314.tasks: the finish counts of the ship's research
// skills' missions.
func metaTaskList(ctx context.Context, queries *db.Queries, commanderID uint32, t metaTactics) ([]*protobuf.FINISH_TASK, error) {
	var list []*protobuf.FINISH_TASK
	for _, skill := range metaTacticsSkills[t.ship.TemplateID] {
		counts, err := queries.ActivityKeyList(ctx, commanderID, metaTaskKeyBase+skill, t.ship.ID)
		if err != nil {
			return nil, err
		}
		for _, task := range slices.Sorted(maps.Keys(counts)) {
			list = append(list, &protobuf.FINISH_TASK{SkillId: proto.Uint32(skill), TaskId: proto.Uint32(task), FinishCnt: proto.Uint32(counts[task])})
		}
	}
	return list, nil
}

// metaTasksAfterEvents counts a request's task events for the META ships'
// missions: SC_63316 when a skill gained EXP (the client adds it,
// MetaCharacterProxy 63316).
func metaTasksAfterEvents(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent, ships *commanderShips) ([]proto.Message, error) {
	updates, err := countMetaTasks(ctx, queries, commanderID, events, time.Now(), ships)
	if err != nil || len(updates) == 0 {
		return nil, err
	}
	return []proto.Message{&protobuf.SC_63316{SkillInfoList: updates}}, nil
}
