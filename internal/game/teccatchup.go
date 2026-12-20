package game

// Research catch-up (local): ActivityConst.ACTIVITY_TYPE_FRESH_TEC_CATCHUP
// (71), the "always" activity 30445, the Commander Manual's Research tab
// (CommanderManualLayer:UpdateTechActivity / ShowTechPage /
// SetTechDisplayPage, view/commandermanual/commandermanuallayer.lua; the old
// TrainingCampScene, view/main/trainingcampscene.lua, reads it the same way).
// Belfast refused its CS_11202 before (no handler), so no series could be
// started.
//
// config_data is [chapter, n, stages]: the chapter to have cleared for the
// tab to show (101, TechnologyConst.isTecActOn), then per research series a
// [tasks, final task] pair: 19 TaskProxy tasks (task_data_template type 26,
// claimed with CS_20005) and the one that ends the series ("Finish building
// any Series N PR ship"), which the page only asks for once the 19 are
// claimed. The page has one phase more than series: phases 0 and 1 are both
// Series 1 (tec_catchup_0 and _1, the same tasks), phase N > 1 is Series N.
// The state is the client's (ActivityOperationCommand:updateActivityData):
// data1 the series being done (0: none yet, the page's "ready"), data2 1
// once phase 1 started (data1 1 with data2 0 is phase 0), data1_list the
// series left behind.
//
//   - cmd 1 arg1 N starts series N (phase 0 for N = 1): data1 goes to
//     data1_list, data1 = N, and its tasks are handed out.
//   - cmd 3 starts phase 1, Series 1 once more: data1 goes to data1_list,
//     data1 = data2 = 1, and the client forgets the claimed final task
//     (TaskProxy:removeFinishTaskById): it is handed out again, its 19 tasks
//     stay claimed.
//   - cmd 2 is sent when the series' 19 tasks are claimed and its final task
//     isn't there: it is handed out.
//
// A series starts once the one being done is finished (its final task
// claimed, the page's unlock button), phase 1 once phase 0 is done. The
// tasks go out as SC_20003 ahead of the reply, which carries nothing else.
// data1_list never gets the 0 the client adds on the first start (its
// updateActivityData appends data1 whatever it is): isTecActOn counts the
// list to tell when everything is done.
//
// The tasks' claimed rows are listed in SC_20001 (taskList, tecCatchupTasks):
// the page reads them back after a login (the final's isReceive unlocks the
// next series, the 19 make the final's cmd 2). Their progress:
//   - most sub types were counted already (daily challenges 186,
//     commissions 80, research 110, builds 30, stage clears 1020);
//   - 185, non-event Hard Mode stages cleared, wasn't recorded at all: the
//     chapter retreat records TaskSubHardStage now (hardStageClears);
//   - 1013 (a ship's level), 1014 (research ship built), 1015 (oath) and
//     1020 again are worked out from the commander's ships, archives, Dev.
//     Dock and stage progress (tecCatchupProgress): when the tasks are
//     handed out, at login, and after every request that recorded task
//     events (Game.commit). As the stage clears and builds of
//     taskInheritedSubTypes, what the commander did before counts. Phase
//     1's final task needs one research ship of the series more than
//     phase 0's (the same task, done again).

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// activityTypeTecCatchup is ActivityConst.ACTIVITY_TYPE_FRESH_TEC_CATCHUP.
const activityTypeTecCatchup = 71

// task_data_template sub types of the research catch-up's tasks nothing
// counted (local)
const (
	TaskSubHardStage     = 185  // non-event Hard Mode stages cleared (hardStageClears)
	TaskSubShipLevel     = 1013 // a ship's level, target_id ship groups or any (worked out)
	TaskSubResearchBuilt = 1014 // research ships built, target_id their groups (worked out)
	TaskSubPropose       = 1015 // ships oathed (worked out)
)

// tecCatchupWorkedOut are the catch-up tasks' sub types tecCatchupProgress
// works out. A stage clear (1020) is counted, and a task accepted starts
// from the counter, but a stage cleared before the counters were kept has
// none: its chapter progress says it.
var tecCatchupWorkedOut = map[uint32]bool{
	TaskSubShipLevel:     true,
	TaskSubResearchBuilt: true,
	TaskSubPropose:       true,
	TaskSubClearStage:    true,
}

// tecCatchupStage is a research series of the catch-up: its tasks and the
// final task given once they are claimed.
type tecCatchupStage struct {
	tasks []uint32
	final uint32
}

// tecCatchupStages reads config_data[3]; nil when it isn't a stage list.
func tecCatchupStages(config activityConfig) []tecCatchupStage {
	var data []json.RawMessage
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 3 {
		return nil
	}
	var rows [][]json.RawMessage
	if json.Unmarshal(data[2], &rows) != nil {
		return nil
	}
	stages := make([]tecCatchupStage, 0, len(rows))
	for _, row := range rows {
		var stage tecCatchupStage
		if len(row) > 0 {
			stage.tasks = gamedata.IDs(row[0])
		}
		if len(row) > 1 {
			if ids := gamedata.IDs(row[1]); len(ids) > 0 {
				stage.final = ids[0]
			}
		}
		stages = append(stages, stage)
	}
	return stages
}

// tecCatchupActivities are the research catch-ups running at now.
func tecCatchupActivities(now time.Time) []activityConfig {
	var configs []activityConfig
	for _, config := range activityConfigs {
		if config.Type == activityTypeTecCatchup && config.Time.Open(now) {
			configs = append(configs, config)
		}
	}
	slices.SortFunc(configs, func(a, b activityConfig) int { return cmp.Compare(a.ID, b.ID) })
	return configs
}

// tecCatchupTasks are the tasks of the research catch-ups running at now,
// which taskList keeps once claimed.
func tecCatchupTasks(now time.Time) map[uint32]bool {
	ids := map[uint32]bool{}
	for _, config := range tecCatchupActivities(now) {
		for _, stage := range tecCatchupStages(config) {
			for _, id := range stage.tasks {
				ids[id] = true
			}
			if stage.final != 0 {
				ids[stage.final] = true
			}
		}
	}
	return ids
}

// tecCatchupRefused turns a catch-up operation down, saying why (the log).
func tecCatchupRefused(format string, args ...any) error {
	return refusal{"research catch-up: " + fmt.Sprintf(format, args...), resultFailed}
}

// tecCatchupOperation answers the research catch-up's CS_11202 (cmd 1, 2,
// 3, see the top of the file).
func (game *Game) tecCatchupOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	stages := tecCatchupStages(config)
	var given []uint32
	err := game.tx(ctx, client, func(tx *Tx) error {
		if len(stages) == 0 {
			return tecCatchupRefused("config_data has no stages")
		}
		state, err := activityState(ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		switch req.GetCmd() {
		case 1:
			given, err = tx.startTecCatchup(stages, state, req.GetArg1(), now)
		case 2:
			given, err = tx.tecCatchupFinal(stages, state, now)
		case 3:
			given, err = tx.restartTecCatchup(stages, state, now)
		default:
			err = tecCatchupRefused("unknown cmd %d", req.GetCmd())
		}
		return err
	})
	if refused(err) {
		logActivityRefusal(req, config, true, err)
		return client.Send(&protobuf.SC_11203{Result: result(err)})
	}
	if err != nil {
		return err
	}
	logger.WithFields("TecCatchup", logger.FieldValue("act_id", config.ID), logger.FieldValue("cmd", req.GetCmd()), logger.FieldValue("arg1", req.GetArg1()), logger.FieldValue("tasks", fmt.Sprint(given))).Info("activity op done")
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}

// startTecCatchup is cmd 1: series n starts (phase 0 for n 1).
func (tx *Tx) startTecCatchup(stages []tecCatchupStage, state db.CommanderActivity, n uint32, now time.Time) ([]uint32, error) {
	if n < 1 || int(n) > len(stages) {
		return nil, tecCatchupRefused("no series %d", n)
	}
	if n == state.Data1 || slices.Contains(state.Data1List, n) {
		return nil, tecCatchupRefused("series %d already done", n)
	}
	if err := tx.tecCatchupCurrentDone(stages, state); err != nil {
		return nil, err
	}
	state = tecCatchupLeave(state)
	state.Data1 = n
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	return tx.giveTecCatchupStage(stages[n-1], now)
}

// restartTecCatchup is cmd 3: phase 1, Series 1 once more, its final task
// to do again.
func (tx *Tx) restartTecCatchup(stages []tecCatchupStage, state db.CommanderActivity, now time.Time) ([]uint32, error) {
	if state.Data2 != 0 {
		return nil, tecCatchupRefused("phase 1 already started")
	}
	if state.Data1 != 1 && !slices.Contains(state.Data1List, 1) {
		return nil, tecCatchupRefused("phase 0 not done")
	}
	if err := tx.tecCatchupCurrentDone(stages, state); err != nil {
		return nil, err
	}
	state = tecCatchupLeave(state)
	state.Data1, state.Data2 = 1, 1
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	// the claimed one goes, as the client's removeFinishTaskById
	if final := stages[0].final; final != 0 {
		if err := tx.DeleteCommanderTask(tx.ctx, db.DeleteCommanderTaskParams{CommanderID: tx.commanderID, TaskID: final}); err != nil {
			return nil, err
		}
	}
	return tx.giveTecCatchupStage(stages[0], now)
}

// tecCatchupFinal is cmd 2: the series' final task, once its tasks are
// claimed.
func (tx *Tx) tecCatchupFinal(stages []tecCatchupStage, state db.CommanderActivity, now time.Time) ([]uint32, error) {
	if state.Data1 == 0 || int(state.Data1) > len(stages) {
		return nil, tecCatchupRefused("no series started")
	}
	stage := stages[state.Data1-1]
	if _, held, err := tx.tecCatchupTask(stage.final); err != nil || held {
		return nil, cmp.Or(err, tecCatchupRefused("final task %d already given", stage.final))
	}
	claimed, err := tx.tecCatchupClaimed(stage.tasks)
	if err != nil || !claimed {
		return nil, cmp.Or(err, tecCatchupRefused("series %d's tasks not all claimed", state.Data1))
	}
	return tx.giveTecCatchupStage(stage, now)
}

// tecCatchupLeave moves the series being done to data1_list.
func tecCatchupLeave(state db.CommanderActivity) db.CommanderActivity {
	if state.Data1 != 0 && !slices.Contains(state.Data1List, state.Data1) {
		state.Data1List = append(slices.Clone(state.Data1List), state.Data1)
	}
	return state
}

// tecCatchupCurrentDone refuses while the series being done isn't finished
// (its final task claimed).
func (tx *Tx) tecCatchupCurrentDone(stages []tecCatchupStage, state db.CommanderActivity) error {
	if state.Data1 == 0 {
		return nil
	}
	if int(state.Data1) > len(stages) {
		return tecCatchupRefused("series %d unknown", state.Data1)
	}
	final := stages[state.Data1-1].final
	task, held, err := tx.tecCatchupTask(final)
	if err != nil {
		return err
	}
	if !held || task.SubmitTime == 0 {
		return tecCatchupRefused("series %d not finished (final task %d)", state.Data1, final)
	}
	return nil
}

// tecCatchupTask is the commander's row of task id, false when they never
// had it.
func (tx *Tx) tecCatchupTask(id uint32) (db.CommanderTask, bool, error) {
	task, err := tx.GetTask(tx.ctx, db.GetTaskParams{CommanderID: tx.commanderID, TaskID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return task, false, nil
	}
	return task, err == nil, err
}

// tecCatchupClaimed tells whether every task of ids is claimed (the ones
// task_data_template doesn't have left out: they are never handed out).
func (tx *Tx) tecCatchupClaimed(ids []uint32) (bool, error) {
	for _, id := range ids {
		if _, ok := taskConfigs[id]; !ok {
			continue
		}
		task, held, err := tx.tecCatchupTask(id)
		if err != nil || !held || task.SubmitTime == 0 {
			return false, err
		}
	}
	return true, nil
}

// giveTecCatchupStage hands out what the commander hasn't got of a series:
// its tasks, then its final task when they are all claimed. The progress
// worked out (tecCatchupProgress) goes in the SC_20003 for the new ones, in
// a SC_20002 for the others. It returns the tasks given.
func (tx *Tx) giveTecCatchupStage(stage tecCatchupStage, now time.Time) ([]uint32, error) {
	ids := slices.Clone(stage.tasks)
	claimed, err := tx.tecCatchupClaimed(stage.tasks)
	if err != nil {
		return nil, err
	}
	if claimed && stage.final != 0 {
		ids = append(ids, stage.final)
	}
	added, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, ids, uint32(now.Unix()))
	if err != nil {
		return nil, err
	}
	updated, err := tecCatchupProgress(tx.ctx, tx.Queries, tx.commanderID, now, nil)
	if err != nil {
		return nil, err
	}
	var given []uint32
	if added != nil {
		for _, info := range added.Info {
			if progress, ok := updated[info.GetId()]; ok {
				info.Progress = proto.Uint32(progress)
				delete(updated, info.GetId())
			}
			given = append(given, info.GetId())
		}
		tx.push(added)
	}
	if push := tecCatchupProgressPush(updated); push != nil {
		tx.push(push)
	}
	return given, nil
}

// tecCatchupProgressPush is progress as SC_20002, nil when empty.
func tecCatchupProgressPush(progress map[uint32]uint32) *protobuf.SC_20002 {
	if len(progress) == 0 {
		return nil
	}
	push := &protobuf.SC_20002{}
	for _, id := range slices.Sorted(maps.Keys(progress)) {
		push.Info = append(push.Info, &protobuf.TASK_PROGRESS{Id: proto.Uint32(id), Progress: proto.Uint32(progress[id])})
	}
	return push
}

// tecCatchupProgress brings the research catch-up tasks the commander holds
// whose sub type tecCatchupWorkedOut lists to what the commander's state
// says, never lowering one, and returns the progress it stored by task id.
// Only the series being done is looked at: the others' tasks are claimed
// (a series starts once the one before is finished, its final task after
// its tasks).
func tecCatchupProgress(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time, ships *commanderShips) (map[uint32]uint32, error) {
	updated := map[uint32]uint32{}
	var facts *tecCatchupFacts
	for _, config := range tecCatchupActivities(now) {
		state, err := activityState(ctx, queries, commanderID, config)
		if err != nil {
			return nil, err
		}
		stages := tecCatchupStages(config)
		if state.Data1 == 0 || int(state.Data1) > len(stages) {
			continue
		}
		stage := stages[state.Data1-1]
		for _, id := range append(slices.Clone(stage.tasks), stage.final) {
			taskConfig, ok := taskConfigs[id]
			if !ok || !tecCatchupWorkedOut[taskConfig.SubType] {
				continue
			}
			task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if task.SubmitTime != 0 || task.Progress >= taskConfig.TargetNum {
				continue
			}
			if facts == nil {
				if facts, err = loadTecCatchupFacts(ctx, queries, commanderID, ships); err != nil {
					return nil, err
				}
			}
			value, err := facts.value(ctx, queries, commanderID, taskConfig)
			if err != nil {
				return nil, err
			}
			// phase 1: Series 1's final task once more, one research ship
			// of the series more than phase 0
			if id == stage.final && state.Data1 == 1 && state.Data2 == 1 && taskConfig.SubType == TaskSubResearchBuilt {
				value = max(value, 1) - 1
			}
			value = min(value, taskConfig.TargetNum)
			if value <= task.Progress {
				continue
			}
			if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: value, CommanderID: commanderID, TaskID: id}); err != nil {
				return nil, err
			}
			updated[id] = value
		}
	}
	return updated, nil
}

// tecCatchupFacts is what tecCatchupProgress works the progress out from.
type tecCatchupFacts struct {
	levels   map[uint32]uint32 // best level by ship group: ships owned, archives (lv_max)
	proposed map[uint32]bool   // ship groups oathed: ships owned, archives (marry_flag)
	built    map[uint32]bool   // research ships built: the Dev. Dock's, and the groups owned
	research uint32            // research ships built in the Dev. Dock
}

func loadTecCatchupFacts(ctx context.Context, queries *db.Queries, commanderID uint32, shared *commanderShips) (*tecCatchupFacts, error) {
	facts := &tecCatchupFacts{levels: map[uint32]uint32{}, proposed: map[uint32]bool{}, built: map[uint32]bool{}}
	ships, err := dockShips(ctx, queries, commanderID, shared)
	if err != nil {
		return nil, err
	}
	for _, ship := range ships {
		group := shipGroup(ship.TemplateID)
		facts.levels[group] = max(facts.levels[group], ship.Level)
		facts.proposed[group] = facts.proposed[group] || ship.Propose != 0
		facts.built[group] = true
	}
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		facts.levels[group.GroupID] = max(facts.levels[group.GroupID], group.LvMax)
		facts.proposed[group.GroupID] = facts.proposed[group.GroupID] || group.MarryFlag != 0
		facts.built[group.GroupID] = true
	}
	blueprints, err := queries.ListBlueprints(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	for _, blueprint := range blueprints {
		if blueprint.ShipID != 0 {
			facts.built[blueprint.BlueprintID] = true
			facts.research++
		}
	}
	return facts, nil
}

// value is the progress the commander's state gives a task of
// tecCatchupWorkedOut, before its target_num cap.
func (facts *tecCatchupFacts) value(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig) (uint32, error) {
	target := config.target
	switch config.SubType {
	case TaskSubShipLevel:
		var best uint32
		for group, level := range facts.levels {
			if target.matches(group) {
				best = max(best, level)
			}
		}
		return best, nil
	case TaskSubPropose:
		var count uint32
		for group, proposed := range facts.proposed {
			if proposed && target.matches(group) {
				count++
			}
		}
		return count, nil
	case TaskSubResearchBuilt:
		if target.any {
			return facts.research, nil
		}
		var count uint32
		for _, group := range target.ids {
			if facts.built[group] {
				count++
			}
		}
		return count, nil
	case TaskSubClearStage:
		var count uint32
		for _, chapter := range target.ids {
			progress, err := queries.GetChapterProgress(ctx, db.GetChapterProgressParams{CommanderID: commanderID, ChapterID: chapter})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return 0, err
			}
			if progress.Progress >= 100 {
				count++
			}
		}
		return count, nil
	}
	return 0, nil
}

// tecCatchupAfterEvents is the SC_20002 of the catch-up tasks a request's
// events may have moved (Game.commit, in its transaction): a ship levelled
// in battle, a ring given, a research ship built. Nothing without events.
func tecCatchupAfterEvents(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent, ships *commanderShips) ([]proto.Message, error) {
	if len(events) == 0 {
		return nil, nil
	}
	updated, err := tecCatchupProgress(ctx, queries, commanderID, time.Now(), ships)
	if err != nil {
		return nil, err
	}
	if push := tecCatchupProgressPush(updated); push != nil {
		return []proto.Message{push}, nil
	}
	return nil, nil
}

// syncTecCatchup brings the catch-up tasks to the commander's state at
// login, before SC_20001 lists them (the login burst carries the progress).
func (game *Game) syncTecCatchup(ctx context.Context, commanderID uint32, now time.Time) error {
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		_, err := tecCatchupProgress(ctx, queries, commanderID, now, nil)
		return err
	})
}

// hardStageClears are the task events a won sortie of template counts for
// the Hard Mode tasks (TaskSubHardStage, "Sortie and clear 3 non-event Hard
// Mode stages", also the daily "Sortie and clear 1 Hard Mode Stage"): one
// for a main campaign Hard Mode stage, chapter_template type 2 on maps
// 201-299 (every chapter of those maps is one, with act_id 0; the events'
// hard stages are on their own maps).
func hardStageClears(template *chapterTemplate) []TaskEvent {
	if template == nil || template.fleetType != chapterCustomFleet || template.mapID < 200 || template.mapID >= 300 {
		return nil
	}
	return []TaskEvent{{SubType: TaskSubHardStage, Count: 1}}
}
