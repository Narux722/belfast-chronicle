package game

// Letters from Valley Hospital (5871, activity type 123 BOSSSINGLE_VARIABLE,
// r08): its stages, fought with SYSTEM_BOSS_SINGLE_VARIABLE (17), and the
// clues of the investigation, 5877's hidden sub_type 9006 tasks (static
// audit C).
//
// What the client fixes [client: mod/battle/command/gate/battlegatebosssinglevariable.lua;
// model/vo/activityvos/bosssinglevariableactivity.lua; model/vo/bosssinglevariableenemydata.lua;
// view/activity/clue/cluebuffselectlayer.lua, cluemapscene.lua, cluebooklayer.lua;
// model/vo/drop.lua (virtual_type 101); battle_cost_template[17]]:
//   - the page is BossSingleActivity's without daily counts: config_data the
//     stages (activity_single_enemy, count 0), data2_list the expeditions won
//     (AddPassStage, IsUnlockByEnemyId), data1 the Tenko Group Badges held
//     (65561, virtual_type 101 with the page as link_id: island_draw.go's
//     addDrawTickets adds them);
//   - CS_40001 data is the stage's expedition and data2 the investigation
//     targets chosen (variableBuffList): strategy_data_template ids of the
//     stage's strategy_id, at most its strategy_num, each once
//     (ClueBuffSelectLayer:SetStageID, selectBuff, onStrategyClick);
//   - CS_40003 data is the expedition again, extra_param 1 when a badge is
//     used (data1 > 0 and useVariableTicket, offered on the stages with an
//     enter_cost, the ESP one); on result 0 a win (score above C) adds the
//     expedition to data2_list and takes a badge (data1 - 1, at least 0);
//   - battle_cost_template[17] is [16]'s: the exp, oil and morale are
//     bosssinglebattle.go's;
//   - the clues are 5877's sub_type 9006 tasks (activity_clue task_id):
//     target_id the stages (activity_single_enemy ids), target_id_2 the
//     targets the battle had applied, target_num the wins. The client
//     neither counts them (Task:getProgress) nor reports anything but the
//     battle: ClueMapScene claims the finished ones (CS_20205), which opens
//     their clues (TaskProxy:getFinishTaskById), and the clue pages' and the
//     endings' sub_type 90 tasks follow.
// A 9006 task counts a win on one of its stages whose targets include all of
// its own ([inferred]: the clue texts read "Clear X with A and B applied";
// the 4-target ones are the ESP's whole set). Each task takes its own id as
// target (clueTaskTarget, from loadTaskData), as bossafloat.go's do.
// What a win drops: boss_single_variable_drops.json (wiki EN/CN/JP; the
// client's award_display only lists what can drop).
//
// Kept in commander_activity_key_values: bossSinglePassed (bosssingle.go),
// variableSortieTargets (target -> its place in the list) and
// variableSortieStage (1 -> the expedition those targets were chosen for).

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	systemBossSingleVariable = 17 // SYSTEM_BOSS_SINGLE_VARIABLE (BattleGateBossSingleVariable)

	// taskSubClueStage is task_data_template sub_type 9006: the investigation's
	// clues (5877's 105 hidden tasks)
	taskSubClueStage = 9006

	variableSortieTargets = 0xB0FF7B01 // the last sortie's targets: target -> place
	variableSortieStage   = 0xB0FF7B02 // 1 -> the expedition of those targets

	bossSingleVariableDropsFile = "boss_single_variable_drops.json"
	// bossSingleVariableDesignPercent is the chance a won variable stage
	// drops its Mystery Design: deduced, about the Daily Raids' design
	// chances at a like level (10 to 30 %)
	bossSingleVariableDesignPercent = 20
)

var errVariableTargets = refusal{"investigation targets not of the stage, repeated or too many", resultFailed}

// bossSinglePageType is the page type a boss stage battle's system fights:
// 17 the variable pages' (123), 16 the boss stages' (111).
func bossSinglePageType(system uint32) uint32 {
	if system == systemBossSingleVariable {
		return activityTypeBossSingleVariable
	}
	return activityTypeBossSingle
}

// activity_single_enemy's investigation columns (BossSingleEnemyData doesn't
// read them; ClueBuffSelectLayer does)
type variableEnemy struct {
	StrategyID  []uint32 `json:"strategy_id"`
	StrategyNum uint32   `json:"strategy_num"`
	EnterCost   uint32   `json:"enter_cost"` // the badge a fight can use (the ESP stage)
}

var variableEnemies = sync.OnceValue(func() map[uint32]variableEnemy {
	rows, err := gamedata.Table[variableEnemy]("activity_single_enemy")
	if err != nil {
		return map[uint32]variableEnemy{}
	}
	return rows
})

// checkVariableTargets refuses targets the stage of a variable page doesn't
// offer, repeated, or more than its strategy_num; other pages send none.
func checkVariableTargets(stage bossSingleStage, targets []uint32) error {
	if stage.page.Type != activityTypeBossSingleVariable {
		return nil
	}
	enemy := variableEnemies()[stage.id]
	if uint32(len(targets)) > enemy.StrategyNum {
		return errVariableTargets
	}
	for i, target := range targets {
		if !slices.Contains(enemy.StrategyID, target) || slices.Contains(targets[:i], target) {
			return errVariableTargets
		}
	}
	return nil
}

// keepVariableTargets keeps the targets a variable page's sortie chose, for
// its CS_40003 (which doesn't repeat them).
func (tx *Tx) keepVariableTargets(stage bossSingleStage, targets []uint32) error {
	if stage.page.Type != activityTypeBossSingleVariable {
		return nil
	}
	if err := tx.DeleteActivityKeyValueList(tx.ctx, tx.commanderID, stage.page.ID, variableSortieTargets); err != nil {
		return err
	}
	for i, target := range targets {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, stage.page.ID, variableSortieTargets, target, uint32(i)+1); err != nil {
			return err
		}
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, stage.page.ID, variableSortieStage, 1, stage.enemy.ExpeditionID)
}

// variableSortieTargetsOf are the targets kept for a sortie on expedition, in
// the order chosen (none if the last sortie was on another stage).
func variableSortieTargetsOf(lists map[uint32][]*protobuf.KEYVALUE_P11, expedition uint32) []uint32 {
	if !slices.ContainsFunc(lists[variableSortieStage], func(entry *protobuf.KEYVALUE_P11) bool {
		return entry.GetKey() == 1 && entry.GetValue() == expedition
	}) {
		return nil
	}
	entries := slices.Clone(lists[variableSortieTargets])
	slices.SortFunc(entries, func(a, b *protobuf.KEYVALUE_P11) int { return int(a.GetValue()) - int(b.GetValue()) })
	targets := make([]uint32, 0, len(entries))
	for _, entry := range entries {
		targets = append(targets, entry.GetKey())
	}
	return targets
}

// winBossSingleVariable is what a won battle of a variable page adds to
// bosssinglebattle.go's: a badge spent when extra_param asks for one and the
// page holds one, the clues it counts, and its drops.
func (tx *Tx) winBossSingleVariable(stage bossSingleStage, extraParam uint32) ([]*protobuf.DROPINFO, error) {
	if stage.page.Type != activityTypeBossSingleVariable {
		return nil, nil
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	targets := variableSortieTargetsOf(lists[stage.page.ID], stage.enemy.ExpeditionID)
	badge := false
	if extraParam == 1 && variableEnemies()[stage.id].EnterCost != 0 {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, stage.page)
		if err != nil {
			return nil, err
		}
		if state.Data1 > 0 {
			state.Data1--
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return nil, err
			}
			badge = true
		}
	}
	tx.event(clueTaskEvents(stage.id, targets)...)
	logger.WithFields("BossSingle", logger.FieldValue("activity", stage.page.ID), logger.FieldValue("targets", targets),
		logger.FieldValue("badge", badge)).Info("investigation settled")
	drops := bossSingleVariableDrops(stage.enemy.ExpeditionID, len(targets), badge)
	return append(drops, bossSingleVariableLoot(stage.enemy.ExpeditionID)...), nil
}

// bossSingleVariableLoot is what a won variable stage drops besides its PT,
// from its award_display, which lists the coins, a Mystery Design and a
// Mystery Gear Part without amounts; no source gives them (the EN, CN and
// JP wikis list the PT only). Deduced: a campaign boss battle's coins
// (scenarioBossGold), one or two of the gear part and the design at
// bossSingleVariableDesignPercent.
func bossSingleVariableLoot(expedition uint32) []*protobuf.DROPINFO {
	var display [][]uint32
	if json.Unmarshal(expeditionTemplates[expedition].AwardDisplay, &display) != nil {
		return nil
	}
	var drops []*protobuf.DROPINFO
	for _, entry := range display {
		if len(entry) < 2 || entry[0] != dropTypeItem {
			continue
		}
		pool := dropPools[entry[1]]
		switch {
		case entry[1] == itemCoinsDisplay:
			drops = mergeDrop(drops, dropTypeResource, ResourceGold, scenarioBossGold)
		case len(pool) == 0:
		case researchItems[pool[0].id].Type == itemTypeDesign:
			if rand.IntN(100) < bossSingleVariableDesignPercent {
				drops = resolveContent(drops, entry[0], entry[1], 1)
			}
		default:
			drops = resolveContent(drops, entry[0], entry[1], 1+rand.Uint32N(2))
		}
	}
	return drops
}

// bossSingleVariableInfo is a variable page as the client reads it
// (SC_11200): the expeditions won; data1, the badges, is the stored one.
func bossSingleVariableInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	if config.Type == activityTypeBossSingleVariable {
		bossSingleInfo(info, lists)
	}
}

// clueTask is a sub_type 9006 task's condition.
type clueTask struct {
	id      uint32
	stages  []uint32 // activity_single_enemy ids
	targets []uint32 // strategy_data_template ids the battle must have had
}

// clueTasks are the sub_type 9006 tasks, by id, read once.
var clueTasks = sync.OnceValue(func() []clueTask {
	var tasks []clueTask
	for _, id := range taskIDsBySubType[taskSubClueStage] {
		config := taskConfigs[id]
		tasks = append(tasks, clueTask{id: id, stages: gamedata.IDs(config.TargetID), targets: gamedata.IDs(config.TargetID2)})
	}
	slices.SortFunc(tasks, func(a, b clueTask) int { return int(a.id) - int(b.id) })
	return tasks
})

// clueTaskTarget is the target a task counts: for sub_type 9006, its own id.
func clueTaskTarget(id uint32, config taskConfig) taskTarget {
	if config.SubType != taskSubClueStage {
		return config.target
	}
	return taskTarget{ids: []uint32{id}}
}

// clueTaskEvents are a won battle's sub_type 9006 events: one per task of
// the stage (an activity_single_enemy id) whose targets it had applied.
func clueTaskEvents(stage uint32, applied []uint32) []TaskEvent {
	var events []TaskEvent
	for _, task := range clueTasks() {
		if !slices.Contains(task.stages, stage) {
			continue
		}
		if slices.ContainsFunc(task.targets, func(target uint32) bool { return !slices.Contains(applied, target) }) {
			continue
		}
		events = append(events, TaskEvent{SubType: taskSubClueStage, Target: task.id, Count: 1})
	}
	return events
}

// bossSingleVariableDropFile is boss_single_variable_drops.json: the PT
// resource, its bonus per target and per badge, and each stage's PT.
type bossSingleVariableDropFile struct {
	PT              uint32 `json:"pt"`
	StrategyPercent uint32 `json:"strategy_percent"`
	BadgePT         uint32 `json:"badge_pt"`
	Stages          map[uint32]struct {
		PT uint32 `json:"pt"`
	} `json:"stages"`
}

var bossSingleVariableDropRows = sync.OnceValue(func() bossSingleVariableDropFile {
	var file bossSingleVariableDropFile
	raw, err := gamedata.ServerFile(bossSingleVariableDropsFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("BossSingle").Warn(bossSingleVariableDropsFile + ": " + err.Error())
		}
		return file
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("BossSingle").Warn(bossSingleVariableDropsFile + ": " + err.Error())
		return bossSingleVariableDropFile{}
	}
	return file
})

// bossSingleVariableDrops is a won variable stage's PT: the stage's, plus
// strategy_percent per target applied (the "+5N%" the client shows on the PT
// of the stage's award_display, ClueBuffSelectLayer:updateBuffView), plus
// badge_pt with a badge spent.
// unverified: rounded half up, as eventPTTableDrops; whether the targets'
// bonus also counts the badge's PT
func bossSingleVariableDrops(expedition uint32, targets int, badge bool) []*protobuf.DROPINFO {
	file := bossSingleVariableDropRows()
	row, ok := file.Stages[expedition]
	if !ok || file.PT == 0 {
		return nil
	}
	pt := uint32(float64(row.PT)*float64(100+file.StrategyPercent*uint32(targets))/100 + 0.5)
	if badge {
		pt += file.BadgePT
	}
	if pt == 0 {
		return nil
	}
	return []*protobuf.DROPINFO{dropInfo(dropTypeResource, file.PT, pt)}
}
