//go:build !core

package game

// Easy research ship tasks (local, single-player): the Dev. Dock's tasks
// (blueprintTask: every research ship's unlock_task and the
// unlock_task_open_condition tasks that open them) ask for far less, the
// experience ones count as done, and with remove_all none of them asks for
// anything.
//
// The client has its own task_data_template: a task is finished when the
// progress the server sent reaches ITS target_num (Task:isFinish,
// model/vo/task/task.lua; ShipBluePrint:getTaskStateById for the Dev. Dock).
// So the lowered target (target_num * factor, rounded up) goes into the
// server's task configs and, through the server's tables (clientRows), into
// the game's: both count, show and claim against the same number. The
// "Gather" tasks (1000 items, 1002 coins), which the client checks against
// its own bag and takes from it on claim (SubmitTaskCommand.CheckTaskSub),
// ask for the lowered amount on both sides too. The opening tasks' Fleet
// Technology points (1050, TechnologyNationProxy:getNationPoint, from the
// collection) stay as they are.
//
// A task done at once (target 0: the experience ones with
// complete_exp_tasks, the Library's with "library") keeps its target and is
// stored and sent with the whole target_num as soon as it is accepted, which
// the client takes as finished and the claim (taskClaim) accepts. That is
// applied where a task's progress is set: on accept (acceptTasks: the Dev.
// Dock's CS_20007, the opening tasks of a level), when events count for it
// (applyTaskEvents), when combat data packs are used
// (handleBlueprintSpeedup), and at login for the tasks already open
// (syncBlueprintTasks), before SC_20001 lists them.
//
// remove_all (and the per type "remove" switches) goes past that: the
// research's own tasks are handed in by the server itself, whatever their
// sub type (blueprintRemovedTask). ShipBluePrint:getTaskStateById shows a
// task FINISHED once TaskProxy has it with a submit_time (isReceive), before
// and without looking at its progress, so a "Gather" task claimed by the
// server needs nothing in the bag and costs nothing: the client only checks
// and takes the items in SubmitTaskCommand, which is never sent for it. They
// are claimed when they open: at the start (handleStartBlueprint, the ones
// open by then, pushed as SC_20003 ahead of SC_63201), on CS_20007
// (triggerBlueprintTask, ahead of SC_20008) and at login. "wait" starts the
// research back far enough that every task is open at once, so the research
// is done (STATE_DEV_FINISHED, the build button) as soon as it starts: the
// client checks its tasks right after SC_63201 (setSelectedBluePrint's
// ON_CHECK_TAKES). "cooldown" drops the 24 hours between two researches.
// The first series' opening tasks (1040, ship groups in the Library) are done
// at once ("library").
//
// The opening tasks of the later series (1050, Fleet Technology points) are
// the only ones the client computes from data that isn't the task's:
// TechnologyNationProxy counts the points from CollectionProxy's ship groups
// (SC_17001: pt_get once owned, pt_level at maxLV 120, pt_upgrade at
// max_star), and ShipBluePrint:isFinishPrevTask asks every opening task to be
// finished, claimed or not, before the start button shows. There is no field
// to send the points in, so "fleet_tech" (off unless set, it changes the
// archive) shows the fewest owned ship groups needed at their max_star
// (blueprintTechStar, through archiveStar): pt_upgrade only adds points, no
// attribute bonus (calculateTecBuff looks at owned groups and maxLV only),
// but the archive shows those stars and counts them for its milestones, and
// the Fleet Technology levels the points open can be researched sooner.
//
// <data dir>/<region>/server/blueprint_tasks.json (off without it):
//
//	{"enabled": true, "factor": 0.1, "complete_exp_tasks": true,
//	 "remove_all": true, "remove": {"fleet_tech": false}}
//
// factor is between 0 (every task done at once) and 1 (as the game), 0.1 when
// left out; complete_exp_tasks (true when left out) makes the experience tasks
// done at once whatever the factor. remove_all (false when left out) is the
// default of every "remove" switch but fleet_tech: exp (1041), academy (110),
// items (1000), coins (1002) are handed in by the server, library (1040) done
// at once, wait and cooldown the research's waits.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// blueprintEasySubTypes are the research ship tasks' sub types the rule
// lowers: the Tech Academy projects (110), the first series' ship groups in
// the Library (1040, opening tasks), the sortie exp (1041) and the "Gather"
// ones (1000 items, 1002 coins).
var blueprintEasySubTypes = map[uint32]bool{
	TaskSubResearch:     true,
	TaskSubShipGroups:   true,
	TaskSubSortieExp:    true,
	TaskSubGiveItem:     true,
	TaskSubGiveResource: true,
}

// blueprintLowered are the research ship tasks whose target_num the rule
// lowered in taskConfigs: their official target, to put it back.
var blueprintLowered = map[uint32]uint32{}

// blueprintOfficialTarget is a task's target_num in the game's data, before
// the rule lowered it.
func blueprintOfficialTarget(id uint32) uint32 {
	if official, ok := blueprintLowered[id]; ok {
		return official
	}
	return taskConfigs[id].TargetNum
}

// restoreBlueprintTargets puts back the official target_num of the tasks the
// rule lowered (a reload, or the rule off).
func restoreBlueprintTargets() {
	for id, official := range blueprintLowered {
		if config, ok := taskConfigs[id]; ok {
			config.TargetNum = official
			taskConfigs[id] = config
		}
	}
	clear(blueprintLowered)
}

// lowerBlueprintTargets writes the lowered target_num of every research ship
// task the rule lowers into taskConfigs: the server counts and claims
// against it, and the game gets it with the server's tables (clientRows).
func lowerBlueprintTargets() {
	lower := func(id uint32) {
		target, ok := blueprintEasyTarget(id)
		config, known := taskConfigs[id]
		if !ok || !known || target == 0 || target >= config.TargetNum {
			return
		}
		blueprintLowered[id] = config.TargetNum
		config.TargetNum = target
		taskConfigs[id] = config
	}
	for _, id := range slices.Sorted(maps.Keys(blueprintOfTask)) {
		lower(id)
	}
	for _, id := range blueprintOpenTasks {
		lower(id)
	}
}

// blueprintTargetRows are the lowered target_num rows for the game's
// task_data_template.
func blueprintTargetRows(set func(table string, id uint32, field string, value any)) {
	for _, id := range slices.Sorted(maps.Keys(blueprintLowered)) {
		set("task_data_template", id, "target_num", taskConfigs[id].TargetNum)
	}
}

// blueprintExpSubTypes are the experience ones, done at once with
// complete_exp_tasks: the sortie exp, the client's TASK_SUB_TYPE_BATTLE_EXP
// ("Combat Data Collection", ShipBluePrintScene's isExpTask, the ones combat
// data packs speed up).
var blueprintExpSubTypes = map[uint32]bool{TaskSubSortieExp: true}

// blueprintRemoveSwitches are blueprint_tasks.json's "remove" switches of
// the research's tasks, by the sub type the server hands in itself.
var blueprintRemoveSwitches = map[string]uint32{
	"exp":     TaskSubSortieExp,
	"academy": TaskSubResearch,
	"items":   TaskSubGiveItem,
	"coins":   TaskSubGiveResource,
}

// blueprintRemoveOthers are the other "remove" switches: the first series'
// opening tasks, the research's waits and the Fleet Technology points.
var blueprintRemoveOthers = []string{"library", "wait", "cooldown", "fleet_tech"}

const blueprintEasyDefaultFactor = 0.1

// blueprintWaitMargin is how many seconds before now the last task of a
// research started with "wait" opens, for a client clock a little behind.
const blueprintWaitMargin = 10

var blueprintEasy struct {
	on          bool
	factor      float64
	completeExp bool

	// the research's tasks the server hands in itself, by sub type
	remove map[uint32]bool
	// the first series' opening tasks (1040) done at once
	library bool
	// every task of a research open as soon as it starts
	wait bool
	// no cold time between two researches
	cooldown bool
	// the Fleet Technology points of the opening tasks (1050) from ship
	// groups shown at their max_star
	fleetTech bool
}

// loadBlueprintTasks reads server/blueprint_tasks.json (off without it).
func loadBlueprintTasks() error {
	restoreBlueprintTargets()
	blueprintEasy.on = false
	raw, err := gamedata.ServerFile("blueprint_tasks.json")
	if err != nil || raw == nil {
		return err
	}
	var file struct {
		Enabled          bool             `json:"enabled"`
		Factor           *float64         `json:"factor"`
		CompleteExpTasks *bool            `json:"complete_exp_tasks"`
		RemoveAll        bool             `json:"remove_all"`
		Remove           map[string]*bool `json:"remove"`
	}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("server/blueprint_tasks.json: %w", err)
	}
	factor := blueprintEasyDefaultFactor
	if file.Factor != nil {
		factor = *file.Factor
	}
	if factor < 0 || factor > 1 {
		logger.WithFields("BlueprintTasks", logger.FieldValue("factor", factor)).Warn(fmt.Sprintf("factor must be between 0 and 1, %g used", blueprintEasyDefaultFactor))
		factor = blueprintEasyDefaultFactor
	}
	blueprintEasy.on, blueprintEasy.factor = file.Enabled, factor
	blueprintEasy.completeExp = file.CompleteExpTasks == nil || *file.CompleteExpTasks

	// each switch is remove_all's unless set, fleet_tech off unless set
	removed := func(name string) bool {
		if value := file.Remove[name]; value != nil {
			return *value
		}
		return file.RemoveAll && name != "fleet_tech"
	}
	for name := range file.Remove {
		if _, ok := blueprintRemoveSwitches[name]; !ok && !slices.Contains(blueprintRemoveOthers, name) && !strings.HasPrefix(name, "_") {
			logger.WithFields("BlueprintTasks", logger.FieldValue("switch", name)).Warn("unknown remove switch, ignored")
		}
	}
	blueprintEasy.remove = map[uint32]bool{}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(blueprintRemoveSwitches)) {
		if removed(name) {
			blueprintEasy.remove[blueprintRemoveSwitches[name]] = true
			names = append(names, name)
		}
	}
	blueprintEasy.library, blueprintEasy.wait = removed("library"), removed("wait")
	blueprintEasy.cooldown, blueprintEasy.fleetTech = removed("cooldown"), removed("fleet_tech")
	if !blueprintEasy.on {
		return nil
	}
	var lowered, done, handed int
	count := func(id uint32) {
		if blueprintRemovedTask(id) {
			handed++
		} else if target, ok := blueprintEasyTarget(id); ok && target == 0 {
			done++
		} else if ok {
			lowered++
		}
	}
	for id := range blueprintOfTask {
		count(id)
	}
	for _, id := range blueprintOpenTasks {
		count(id)
	}
	lowerBlueprintTargets()
	logger.WithFields("BlueprintTasks").Info(fmt.Sprintf("on: research ship tasks x%g (%d lowered, for the game too), %d done at once (exp tasks: %v)", factor, lowered, done, blueprintEasy.completeExp))
	if len(names) > 0 || blueprintEasy.library || blueprintEasy.wait || blueprintEasy.cooldown || blueprintEasy.fleetTech {
		logger.WithFields("BlueprintTasks").Info(fmt.Sprintf("removed: %d research tasks handed in by the server (%s), library: %v, wait: %v, cooldown: %v, fleet tech stars: %v",
			handed, strings.Join(names, ", "), blueprintEasy.library, blueprintEasy.wait, blueprintEasy.cooldown, blueprintEasy.fleetTech))
	}
	return nil
}

// blueprintRemovedTask tells whether research task id (a research's
// unlock_task, not an opening one) is handed in by the server itself.
func blueprintRemovedTask(id uint32) bool {
	if !blueprintEasy.on {
		return false
	}
	if _, ok := blueprintOfTask[id]; !ok {
		return false
	}
	config, ok := taskConfigs[id]
	return ok && blueprintEasy.remove[config.SubType]
}

// blueprintEasyTarget is the progress a research ship task needs under the
// easy rule (0: done at once), false when the rule leaves it as it is.
func blueprintEasyTarget(id uint32) (uint32, bool) {
	if !blueprintEasy.on || !blueprintTask(id) {
		return 0, false
	}
	config, ok := taskConfigs[id]
	if !ok {
		return 0, false
	}
	if blueprintRemovedTask(id) || (blueprintEasy.library && config.SubType == TaskSubShipGroups) {
		return 0, true
	}
	if !blueprintEasySubTypes[config.SubType] {
		return 0, false
	}
	if blueprintEasy.completeExp && blueprintExpSubTypes[config.SubType] {
		return 0, true
	}
	// the epsilon keeps 1000000 x 0.1 at 100000 and not 100001
	official := blueprintOfficialTarget(id)
	target := uint32(math.Ceil(float64(official)*blueprintEasy.factor - 1e-9))
	return min(target, official), true
}

// blueprintEasyProgress is the progress a research ship task is stored and
// sent with: a task done at once, its whole target_num; a lowered one, at
// most its target (an old progress past it, from before the target was in
// the tables); the others, progress.
func blueprintEasyProgress(id, progress uint32) uint32 {
	target, ok := blueprintEasyTarget(id)
	switch {
	case !ok:
		return progress
	case target == 0:
		return max(progress, taskConfigs[id].TargetNum)
	case progress > target && blueprintLowered[id] != 0:
		return target
	}
	return progress
}

// easeBlueprintTasks brings the commander's open research ship tasks to
// blueprintEasyProgress (login: the tasks accepted before, or under another
// setting), then takes away what the "remove" switches remove
// (removeBlueprintConditions).
func easeBlueprintTasks(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	if !blueprintEasy.on {
		setBlueprintTechStars(commanderID, nil)
		return nil
	}
	tasks, err := queries.ListTasks(ctx, commanderID)
	if err != nil {
		return err
	}
	changed := 0
	for _, task := range tasks {
		progress := blueprintEasyProgress(task.TaskID, task.Progress)
		if progress == task.Progress {
			continue
		}
		if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: progress, CommanderID: commanderID, TaskID: task.TaskID}); err != nil {
			return err
		}
		changed++
	}
	if changed > 0 {
		logger.WithFields("BlueprintTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("%d research ship tasks completed at login", changed))
	}
	return removeBlueprintConditions(ctx, queries, commanderID, time.Now())
}

// pushBlueprintEasyAdded sends the client a research ship task it is
// accepting (CS_20007) with the progress the easy rule gave it, or claimed
// by the server (blueprintRemovedTask). On SC_20008 the client adds the task
// at progress 0 itself (TriggerTaskCommand), and drops the progress of a
// task it doesn't have yet (TaskProxy:updateProgress), so the task goes ahead
// of the reply as SC_20003; the reply's own add then finds it there and is
// set aside (TaskProxy:addTask, addTmpTask, only taken back when the task is
// removed, which a research task never is: SubmitTaskCommand.CheckTaskType
// keeps type 8 ones).
func (tx *Tx) pushBlueprintEasyAdded(task *protobuf.TASK_ADD) {
	if task == nil || (task.GetProgress() == 0 && task.GetSubmitTime() == 0) {
		return
	}
	if task.GetSubmitTime() != 0 && !blueprintRemovedTask(task.GetId()) {
		return
	}
	if _, ok := blueprintEasyTarget(task.GetId()); !ok {
		return
	}
	tx.push(&protobuf.SC_20003{Info: []*protobuf.TASK_ADD{task}})
}

// blueprintWaitStart is the start of a research started at start with
// "wait": far enough back for its last task to be open now
// (getTaskOpenTimeStamp is start + delay + 1), start without it.
func blueprintWaitStart(config blueprintConfig, start, now int64) int64 {
	if !blueprintEasy.on || !blueprintEasy.wait {
		return start
	}
	var last int64
	for _, task := range config.UnlockTask {
		last = max(last, int64(task[1]))
	}
	return min(start, now-last-1-blueprintWaitMargin)
}

// blueprintEasyColdTime is the Dev. Dock's cold time after a research starts
// now, cold without "cooldown" and now with it.
func blueprintEasyColdTime(cold, now int64) int64 {
	if blueprintNoCooldown() {
		return now
	}
	return cold
}

// blueprintNoCooldown tells whether "cooldown" drops the cold time.
func blueprintNoCooldown() bool {
	return blueprintEasy.on && blueprintEasy.cooldown
}

// claimBlueprintTasks hands in the research's tasks the server hands in
// itself (blueprintRemovedTask) for a research started at start: the ones
// accepted and not claimed yet, and, when it runs (start not 0), the ones
// open at now whose open_need tasks are claimed, accepted first. In order, so
// a task's open_need claimed just before counts. It returns the tasks
// claimed, and which of them the commander had accepted before (the client
// has those already, unclaimed).
func claimBlueprintTasks(ctx context.Context, queries *db.Queries, commanderID uint32, config blueprintConfig, start, now int64) ([]*protobuf.TASK_ADD, []uint32, error) {
	var claimed []*protobuf.TASK_ADD
	var before []uint32
	claimedTask := func(id uint32) (bool, error) {
		task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return err == nil && task.SubmitTime != 0, err
	}
	for _, entry := range config.UnlockTask {
		id := entry[0]
		if !blueprintRemovedTask(id) {
			continue
		}
		task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
		switch {
		case err == nil && task.SubmitTime != 0:
			continue
		case err == nil:
			before = append(before, id)
		case !errors.Is(err, sql.ErrNoRows):
			return nil, nil, err
		default:
			if start == 0 || start+int64(entry[1])+1 > now {
				continue
			}
			ready := true
			for _, need := range gamedata.IDs(taskConfigs[id].OpenNeed) {
				done, err := claimedTask(need)
				if err != nil {
					return nil, nil, err
				}
				ready = ready && done
			}
			if !ready {
				continue
			}
			if _, err := acceptTasks(ctx, queries, commanderID, []uint32{id}, uint32(now)); err != nil {
				return nil, nil, err
			}
		}
		added, err := claimBlueprintTask(ctx, queries, commanderID, id, uint32(now))
		if err != nil {
			return nil, nil, err
		}
		claimed = append(claimed, added)
	}
	return claimed, before, nil
}

// claimBlueprintStarted hands in the tasks of the research just started at
// start (handleStartBlueprint) and pushes them ahead of SC_63201: SC_20004
// takes back those the client had unclaimed (TaskProxy:addTask sets aside a
// task it has), then SC_20003 adds them claimed. TaskProxy has them when the
// reply starts the research, and the scene finds them all FINISHED when it
// checks (ON_CHECK_TAKES).
func (tx *Tx) claimBlueprintStarted(config blueprintConfig, start int64, now time.Time) error {
	if !blueprintEasy.on || len(blueprintEasy.remove) == 0 {
		return nil
	}
	claimed, before, err := claimBlueprintTasks(tx.ctx, tx.Queries, tx.commanderID, config, start, now.Unix())
	if err != nil {
		return err
	}
	if len(before) > 0 {
		tx.push(&protobuf.SC_20004{IdList: before})
	}
	if len(claimed) > 0 {
		tx.push(&protobuf.SC_20003{Info: claimed})
	}
	return nil
}

// claimBlueprintTriggered hands in the research task the client just
// opened (CS_20007, triggerBlueprintTask) when the server hands it in
// itself, task as it is otherwise.
func (tx *Tx) claimBlueprintTriggered(task *protobuf.TASK_ADD, now time.Time) (*protobuf.TASK_ADD, error) {
	if task == nil || task.GetSubmitTime() != 0 || !blueprintRemovedTask(task.GetId()) {
		return task, nil
	}
	return claimBlueprintTask(tx.ctx, tx.Queries, tx.commanderID, task.GetId(), uint32(now.Unix()))
}

// removeBlueprintConditions takes away at login what the "remove" switches
// remove from the researches the commander has: a running one starts back
// so its tasks are all open (wait), the tasks handed in by the server are
// (those accepted, and a running research's open ones: SC_20001 then lists
// them claimed and TechnologyProxy:updateBlueprintStates shows the research
// done), the cold time ends (cooldown) and the Fleet Technology stars are
// chosen (fleet_tech).
func removeBlueprintConditions(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) error {
	unix := now.Unix()
	rows, err := queries.ListBlueprints(ctx, commanderID)
	if err != nil {
		return err
	}
	claimed, built := 0, 0
	for _, row := range rows {
		config, ok := blueprintConfigs[row.BlueprintID]
		if !ok {
			continue
		}
		if row.ShipID != 0 {
			tasks, err := claimBuiltBlueprint(ctx, queries, commanderID, config, uint32(unix))
			if err != nil {
				return err
			}
			built += len(tasks)
			continue
		}
		if row.StartTime != 0 {
			if start := blueprintWaitStart(config, row.StartTime, unix); start < row.StartTime {
				row.StartTime = start
				if err := queries.SaveBlueprint(ctx, db.SaveBlueprintParams{
					CommanderID: commanderID, BlueprintID: row.BlueprintID, ShipID: row.ShipID, StartTime: row.StartTime, Duration: row.Duration,
				}); err != nil {
					return err
				}
			}
		}
		if len(blueprintEasy.remove) == 0 {
			continue
		}
		tasks, _, err := claimBlueprintTasks(ctx, queries, commanderID, config, row.StartTime, unix)
		if err != nil {
			return err
		}
		claimed += len(tasks)
	}
	if claimed > 0 {
		logger.WithFields("BlueprintTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("%d research ship tasks handed in at login", claimed))
	}
	if built > 0 {
		logger.WithFields("BlueprintTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("%d tasks of built researches recorded claimed at login", built))
	}
	if blueprintEasy.cooldown {
		state, err := blueprintState(ctx, queries, commanderID, now)
		if err != nil {
			return err
		}
		if state.ColdTime > unix {
			state.ColdTime = unix
			if err := queries.SaveBlueprintState(ctx, db.SaveBlueprintStateParams{
				CommanderID: commanderID, ColdTime: state.ColdTime, PursueDay: state.PursueDay, Pursued: state.Pursued, PursuedUr: state.PursuedUr,
			}); err != nil {
				return err
			}
		}
	}
	if !blueprintEasy.fleetTech {
		setBlueprintTechStars(commanderID, nil)
		return nil
	}
	stars, err := blueprintTechStars(ctx, queries, commanderID)
	if err != nil {
		return err
	}
	setBlueprintTechStars(commanderID, stars)
	return nil
}

// blueprintStars are the ship groups shown at their max_star for the
// Fleet Technology points (fleet_tech), by commander then group: the star
// shown. Chosen at login (removeBlueprintConditions), before anything reads
// the archive.
var blueprintStars = struct {
	sync.RWMutex
	byCommander map[uint32]map[uint32]uint32
}{byCommander: map[uint32]map[uint32]uint32{}}

func setBlueprintTechStars(commanderID uint32, stars map[uint32]uint32) {
	blueprintStars.Lock()
	defer blueprintStars.Unlock()
	if len(stars) == 0 {
		delete(blueprintStars.byCommander, commanderID)
		return
	}
	blueprintStars.byCommander[commanderID] = stars
}

// blueprintTechStar is the star the archive shows for group, its own star
// unless fleet_tech shows it at its max_star (archiveStar: SC_17001, the
// Fleet Technology points and the archive's milestones all read it).
func blueprintTechStar(group db.CommanderShipGroup, star uint32) uint32 {
	blueprintStars.RLock()
	shown := blueprintStars.byCommander[group.CommanderID][group.GroupID]
	blueprintStars.RUnlock()
	return max(star, shown)
}

// blueprintTechStars chooses the fewest of the commander's ship groups to
// show at their max_star for the points of every opening task 1050 of a
// research ship not built yet to be reached: by nation, the groups whose
// pt_upgrade gives the most first (then the lowest group), as
// TechnologyNationProxy.nationPointFilter counts the archive (SC_17001's
// groups of fleet_tech_ship_template). A task of target 0 (all the nations)
// takes groups of any nation after. A nation still short is logged.
func blueprintTechStars(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]uint32, error) {
	rows, err := queries.ListBlueprints(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	built := map[uint32]bool{}
	for _, row := range rows {
		built[row.BlueprintID] = row.ShipID != 0
	}
	need := map[uint32]uint32{} // by nation, 0 for all of them
	for id, config := range blueprintConfigs {
		if built[id] {
			continue
		}
		for _, task := range config.OpenCondition {
			config, ok := taskConfigs[task]
			if !ok || config.SubType != TaskSubTechPoints {
				continue
			}
			var nation uint32
			if ids := gamedata.IDs(config.TargetID); len(ids) > 0 {
				nation = ids[0]
			}
			need[nation] = max(need[nation], config.TargetNum)
		}
	}
	if len(need) == 0 {
		return nil, nil
	}
	if err := raiseShipGroups(ctx, queries, commanderID); err != nil {
		return nil, err
	}
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	type candidate struct{ group, nation, gain, star uint32 }
	var candidates []candidate
	points := map[uint32]uint32{}
	var total uint32
	for _, group := range groups {
		tech, ok := fleetTechShips[group.GroupID]
		if !ok || !archiveGroups[group.GroupID] {
			continue
		}
		nation := shipTemplates[group.GroupID*10+1].Nationality
		value := tech.PtGet
		if group.LvMax >= techShipLevel {
			value += tech.PtLevel
		}
		if ownArchiveStar(group) >= tech.MaxStar {
			value += tech.PtUpgrade
		} else if tech.PtUpgrade > 0 {
			candidates = append(candidates, candidate{group.GroupID, nation, tech.PtUpgrade, tech.MaxStar})
		}
		points[nation] += value
		total += value
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.gain, a.gain), cmp.Compare(a.group, b.group))
	})
	stars := map[uint32]uint32{}
	for _, c := range candidates {
		if c.nation != 0 && points[c.nation] < need[c.nation] {
			stars[c.group] = c.star
			points[c.nation] += c.gain
			total += c.gain
		}
	}
	for _, c := range candidates {
		if total >= need[0] {
			break
		}
		if _, ok := stars[c.group]; !ok {
			stars[c.group] = c.star
			total += c.gain
		}
	}
	for _, nation := range slices.Sorted(maps.Keys(need)) {
		have := points[nation]
		if nation == 0 {
			have = total
		}
		if have < need[nation] {
			logger.WithFields("BlueprintTasks", logger.FieldValue("commander", commanderID), logger.FieldValue("nation", nation)).
				Warn(fmt.Sprintf("Fleet Technology points %d of %d even with every ship group at its max stars", have, need[nation]))
		}
	}
	if len(stars) > 0 {
		logger.WithFields("BlueprintTasks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("%d ship groups shown at their max stars for the research ships' Fleet Technology points", len(stars)))
	}
	return stars, nil
}

// localBlueprintStart is a research's start when it starts (handleStartBlueprint's
// hook): far enough back for fast timers' cold research (local_fasttimers.go)
// and, with "wait", for its last task to be open now.
func localBlueprintStart(config blueprintConfig, start int64, now time.Time) int64 {
	start = min(start, now.Unix()-blueprintShift(config))
	return blueprintWaitStart(config, start, now.Unix())
}

// localStartedBlueprint is what a research starting does besides
// (handleStartBlueprint's hook): the tasks the server hands in itself,
// claimed, and the Dev. Dock's cold time, shortened (local_fasttimers.go) or
// none ("cooldown"). Both off, the official cold time.
func (tx *Tx) localStartedBlueprint(config blueprintConfig, start int64, state *db.CommanderBlueprintState, now time.Time) error {
	if err := tx.claimBlueprintStarted(config, start, now); err != nil {
		return err
	}
	state.ColdTime = blueprintEasyColdTime(now.Unix()+fastTime64(timerBlueprintCold, blueprintColdSeconds), now.Unix())
	return nil
}

// localSendStartBlueprint sends CS_63200's reply (handleStartBlueprint's
// hook) and, on result 0 with fast timers or no cooldown, the research ships
// again behind it (SC_63100): the client sets the cold time a day later
// itself (TechnologyProxy:updateColdTime), the list brings the server's.
func (game *Game) localSendStartBlueprint(client *connection.Client, reply *protobuf.SC_63201, err error, now time.Time) error {
	if err := client.Send(reply); err != nil {
		return err
	}
	if err == nil && (fastOn(timerBlueprintCold) || blueprintNoCooldown()) {
		list, err := blueprintList(context.Background(), game.DB.Queries, client.CommanderID, now)
		if err != nil {
			return err
		}
		return client.PushAfterReply(list)
	}
	return nil
}

// localTriggeredTask is a research task CS_20007 hands the client
// (triggerBlueprintTask's hook): handed in by the server when it removes
// its condition (claimBlueprintTriggered), pushed with the progress the
// easy rule gives it (pushBlueprintEasyAdded).
func (tx *Tx) localTriggeredTask(task *protobuf.TASK_ADD, now time.Time) (*protobuf.TASK_ADD, error) {
	task, err := tx.claimBlueprintTriggered(task, now)
	if err != nil {
		return nil, err
	}
	tx.pushBlueprintEasyAdded(task)
	return task, nil
}

// localResearchTaskDone answers a research task claimed again from a client
// copy that missed that it was handed in (handleSubmitTask's hook): the
// Dev. Dock then waits on it and the research never shows done, so it is
// answered done, without an award. It tells whether it answered.
func localResearchTaskDone(client *connection.Client, id uint32, claim taskClaimed, claimable bool) (bool, error) {
	if claimable || claim.task.SubmitTime == 0 || !blueprintTask(id) {
		return false, nil
	}
	logger.WithFields("Task", logger.FieldValue("id", id)).Info("research task claimed already: answered done")
	return true, client.Send(&protobuf.SC_20006{Result: result(nil)})
}

// The layer comes in through the engine's extension points.
func init() {
	blueprintNoCooldownExt = blueprintNoCooldown
	blueprintStartExt = localBlueprintStart
	blueprintStartedExt = (*Tx).localStartedBlueprint
	blueprintStartReplyExt = (*Game).localSendStartBlueprint
	researchTaskProgressExt = blueprintEasyProgress
	blueprintTaskTriggeredExt = (*Tx).localTriggeredTask
	blueprintTasksAtLoginExt = easeBlueprintTasks
	archiveStarExt = blueprintTechStar
	researchTaskClaimedExt = localResearchTaskDone
}
