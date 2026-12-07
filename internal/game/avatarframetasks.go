package game

// The avatar frames' tasks (activity type 87, PT_OTHER): the
// points a frame page counts (data1, against activity_event_avatarframe's
// target) come from its own tasks, not from task_data_template.
//
// What the client fixes [cliente: model/proxy/totaltaskproxy.lua,
// avatarframeproxy.lua; model/vo/task/avatarframetask.lua;
// controller/command/task/submitactivetaskcommand.lua; view/task/
// taskscene.lua, taskcommonpage.lua; gametip avatar_task_level,
// avatar_upgrad_1..3, avatar_task_ship_1/2]:
//   - the tasks of a type 87 activity come as activity tasks: SC_20201 (its
//     tasks with their progress, the claimed ones in finish_ids), SC_20202
//     (progress), SC_20204 (removed); AvatarFrameProxy holds them, the task
//     scene lists only the unclaimed ones;
//   - a task's id is its row's first number in the frame's task_level or
//     task_ship (getTypeData), not a task_data_template id;
//   - task_level [id, ship group, limit break, chapters, target, points]:
//     "Defeat the Boss Fleet of <chapters> <target> times with <Limit Break
//     1 / 2 / max Limit Break> <ship> in your fleet. <ship> must remain
//     afloat." (0: no limit break asked);
//   - task_ship [id, ship group, 1 or 2, points], target 1: "Obtain <ship>."
//     (1), "Fully Limit Break <ship>." (2, Ship:isMaxStar);
//   - CS_20205 claims them: on result 0 the client adds the tasks' points to
//     the page's data1 itself and shows them (award_display's item with
//     their sum), without reading award_list.
//
// What the server decides: when "Obtain" and "Fully Limit Break" are met.
// The texts don't date them; the archives (commander_ship_groups: a group
// once obtained, the best star a ship of it reached) answer both, so a ship
// obtained or limit broken before the event counts. The boss battles count
// from when the task runs.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// frameTaskShipObtain and frameTaskShipLimitBroken are task_ship's kinds.
const (
	frameTaskShipObtain      = 1
	frameTaskShipLimitBroken = 2
	frameMaxLimitBreak       = 3 // avatar_upgrad_3, "max Limit Break"
)

// frameLevelTask is a task_level row: [id, ship group, limit break,
// [chapters], target, points].
type frameLevelTask struct {
	ID         uint32
	Group      uint32
	LimitBreak uint32
	Chapters   []uint32
	Target     uint32
	Points     uint32
}

func (task *frameLevelTask) UnmarshalJSON(data []byte) error {
	var row []json.RawMessage
	if err := json.Unmarshal(data, &row); err != nil {
		return err
	}
	if len(row) < 6 {
		return fmt.Errorf("task_level row %s: 6 values", data)
	}
	for i, to := range []any{&task.ID, &task.Group, &task.LimitBreak, &task.Chapters, &task.Target, &task.Points} {
		if err := json.Unmarshal(row[i], to); err != nil {
			return fmt.Errorf("task_level row %s: %w", data, err)
		}
	}
	return nil
}

// frameTask is one of a frame's tasks, task_level or task_ship.
type frameTask struct {
	id     uint32
	group  uint32
	points uint32
	target uint32

	level      bool     // task_level, else task_ship
	limitBreak uint32   // task_level: the limit break asked (0 none)
	chapters   []uint32 // task_level: the chapters whose boss counts
	kind       uint32   // task_ship: frameTaskShipObtain or frameTaskShipLimitBroken
}

// tasks are the frame's tasks, task_level's then task_ship's
// (AvatarFrameTask.fillter_task_type).
func (frame avatarFrame) tasks() []frameTask {
	var tasks []frameTask
	for _, row := range frame.TaskLevel {
		tasks = append(tasks, frameTask{id: row.ID, group: row.Group, points: row.Points, target: max(row.Target, 1), level: true, limitBreak: row.LimitBreak, chapters: row.Chapters})
	}
	for _, row := range frame.TaskShip {
		if len(row) < 4 {
			continue
		}
		tasks = append(tasks, frameTask{id: row[0], group: row[1], kind: row[2], points: row[3], target: 1})
	}
	return tasks
}

// frameActivity is a frame page the commander runs, with its tasks.
type frameActivity struct {
	config activityConfig
	tasks  []frameTask
}

func (activity frameActivity) task(id uint32) (frameTask, bool) {
	i := slices.IndexFunc(activity.tasks, func(task frameTask) bool { return task.id == id })
	if i < 0 {
		return frameTask{}, false
	}
	return activity.tasks[i], true
}

// frameActivities are the type 87 activities running at now, or that the
// commander runs at its own time (commanderActivities, as
// commanderTaskActivities), whose frame has tasks; by id.
func frameActivities(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) ([]frameActivity, error) {
	tables := eventPages()
	if tables == nil {
		return nil, nil
	}
	var own map[uint32]uint32
	var activities []frameActivity
	for _, config := range activityConfigs {
		if config.Type != activityTypePTOther {
			continue
		}
		tasks := tables.frames[config.ConfigID].tasks()
		if len(tasks) == 0 {
			continue
		}
		if !config.Time.Open(now) {
			if own == nil {
				var err error
				if own, err = commanderActivities(ctx, queries, commanderID, now); err != nil {
					return nil, err
				}
				if own == nil {
					own = map[uint32]uint32{}
				}
			}
			if _, runs := own[config.ID]; !runs {
				continue
			}
		}
		activities = append(activities, frameActivity{config: config, tasks: tasks})
	}
	slices.SortFunc(activities, func(a, b frameActivity) int { return int(a.config.ID) - int(b.config.ID) })
	return activities, nil
}

// frameProgress is the commander's progress on frame tasks: the stored rows
// (commander_activity_tasks, by activity and task) and the archives.
type frameProgress struct {
	rows   map[[2]uint32]db.ListActivityTasksRow
	groups map[uint32]db.CommanderShipGroup
}

func loadFrameProgress(ctx context.Context, queries *db.Queries, commanderID uint32) (frameProgress, error) {
	rows, err := queries.ListActivityTasks(ctx, commanderID)
	if err != nil {
		return frameProgress{}, err
	}
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return frameProgress{}, err
	}
	progress := frameProgress{rows: map[[2]uint32]db.ListActivityTasksRow{}, groups: map[uint32]db.CommanderShipGroup{}}
	for _, row := range rows {
		progress.rows[[2]uint32{row.ActID, row.TaskID}] = row
	}
	for _, group := range groups {
		progress.groups[group.GroupID] = group
	}
	return progress, nil
}

// of is a task's progress (up to its target) and whether it was claimed: a
// task_level's stored boss wins, a task_ship's from the archives.
func (progress frameProgress) of(actID uint32, task frameTask) (uint32, bool) {
	row := progress.rows[[2]uint32{actID, task.id}]
	if row.Finished {
		return task.target, true
	}
	if task.level {
		return min(row.Progress, task.target), false
	}
	group, obtained := progress.groups[task.group]
	switch {
	case !obtained:
		return 0, false
	case task.kind == frameTaskShipObtain:
		return 1, false
	case task.kind == frameTaskShipLimitBroken:
		if base := shipTemplates[task.group*10+1]; base.StarMax > 0 && ownArchiveStar(group) >= base.StarMax {
			return 1, false
		}
	}
	return 0, false
}

// frameLimitBroken tells whether a ship of template is at the limit break a
// task_level asks (0 any): that many stars above its group's first template,
// or its max star (Ship:isMaxStar; "max Limit Break" is 3, three stars above
// the first template for every group but the Bulins').
func frameLimitBroken(templateID, limitBreak uint32) bool {
	if limitBreak == 0 {
		return true
	}
	template, ok := ownableShips[templateID]
	if !ok {
		return false
	}
	if template.StarMax > 0 && template.Star >= template.StarMax {
		return true
	}
	base, ok := shipTemplates[shipGroup(templateID)*10+1]
	return ok && template.Star >= base.Star+limitBreak
}

// frameTaskLists are SC_20201's entries for the frame pages (TotalTaskProxy
// gives them to AvatarFrameProxy:initListData).
func frameTaskLists(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) ([]*protobuf.ACT_TASK_INIT_LIST, error) {
	activities, err := frameActivities(ctx, queries, commanderID, now)
	if err != nil || len(activities) == 0 {
		return nil, err
	}
	progress, err := loadFrameProgress(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	var lists []*protobuf.ACT_TASK_INIT_LIST
	for _, activity := range activities {
		list := &protobuf.ACT_TASK_INIT_LIST{ActId: proto.Uint32(activity.config.ID)}
		for _, task := range activity.tasks {
			value, claimed := progress.of(activity.config.ID, task)
			if claimed {
				list.FinishIds = append(list.FinishIds, task.id)
				continue
			}
			list.Tasks = append(list.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.id), Progress: proto.Uint32(value)})
		}
		lists = append(lists, list)
	}
	return lists, nil
}

// frameTasksAfterEvents counts a transaction's boss wins for the frames'
// task_level (TaskSubDefeatBoss with the ships afloat: battle.go) and, when
// the archives changed (techPointsChanged: a ship obtained or limit broken),
// works out their task_ship again; the SC_20202 of the tasks that moved.
func (tx *Tx) frameTasksAfterEvents() ([]proto.Message, error) {
	var bosses []TaskEvent
	for _, event := range tx.events {
		if event.SubType == TaskSubDefeatBoss && len(event.Afloat) > 0 {
			bosses = append(bosses, event)
		}
	}
	if len(bosses) == 0 && !tx.techPoints {
		return nil, nil
	}
	activities, err := frameActivities(tx.ctx, tx.Queries, tx.commanderID, time.Now())
	if err != nil || len(activities) == 0 {
		return nil, err
	}
	progress, err := loadFrameProgress(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	var afloat []uint32
	for _, event := range bosses {
		afloat = append(afloat, event.Afloat...)
	}
	ships := map[uint32]db.Ship{}
	if len(afloat) > 0 {
		if ships, err = shipsByID(tx.ctx, tx.Queries, tx.commanderID, afloat); err != nil {
			return nil, err
		}
	}
	// wins is how many of the boss wins count for a task_level
	wins := func(task frameTask) uint32 {
		count := uint32(0)
		for _, event := range bosses {
			if !slices.Contains(task.chapters, event.Target) {
				continue
			}
			if slices.ContainsFunc(event.Afloat, func(id uint32) bool {
				ship, ok := ships[id]
				return ok && shipGroup(ship.TemplateID) == task.group && frameLimitBroken(ship.TemplateID, task.limitBreak)
			}) {
				count += event.Count
			}
		}
		return count
	}
	push := &protobuf.SC_20202{}
	for _, activity := range activities {
		actID := activity.config.ID
		list := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(actID)}
		for _, task := range activity.tasks {
			value, claimed := progress.of(actID, task)
			if claimed {
				continue
			}
			if task.level {
				value = min(value+wins(task), task.target)
			}
			// a task_ship's progress is stored too, to tell when it moves
			if value == progress.rows[[2]uint32{actID, task.id}].Progress {
				continue
			}
			if err := tx.SetActivityTaskProgress(tx.ctx, db.SetActivityTaskProgressParams{CommanderID: tx.commanderID, ActID: actID, TaskID: task.id, Progress: value}); err != nil {
				return nil, err
			}
			list.Tasks = append(list.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(task.id), Progress: proto.Uint32(value)})
		}
		if len(list.Tasks) > 0 {
			push.Info = append(push.Info, list)
		}
	}
	if len(push.Info) == 0 {
		return nil, nil
	}
	return []proto.Message{push}, nil
}

// shipsAfloat are the ships of a battle's statistics with hp left.
func shipsAfloat(statistics []*protobuf.STATISTICSINFO) []uint32 {
	var ids []uint32
	for _, stat := range statistics {
		if stat.GetHpRest() > 0 {
			ids = append(ids, stat.GetShipId())
		}
	}
	return ids
}

var errFrameTask error = refusal{"not an open task of the frame, claimed, or not reached", resultFailed}

// isFrameActivity tells whether CS_20205 is about a frame page's tasks.
func isFrameActivity(actID uint32) bool {
	return activityConfigs[actID].Type == activityTypePTOther
}

// submitFrameTasks answers CS_20205 for a frame page: each task once, at
// its target; their points to data1 (the client adds them itself), the
// tasks claimed (SC_20204, before the reply: the task scene lists the
// unclaimed ones again on it).
func (game *Game) submitFrameTasks(client *connection.Client, req *protobuf.CS_20205) error {
	ctx := context.Background()
	removed := &protobuf.ACT_TASK_LIST{ActId: proto.Uint32(req.GetActId())}
	err := game.tx(ctx, client, func(tx *Tx) error {
		activities, err := frameActivities(tx.ctx, tx.Queries, tx.commanderID, time.Now())
		if err != nil {
			return err
		}
		i := slices.IndexFunc(activities, func(activity frameActivity) bool { return activity.config.ID == req.GetActId() })
		if i < 0 || len(req.GetTaskIds()) == 0 {
			return errFrameTask
		}
		activity := activities[i]
		progress, err := loadFrameProgress(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		points := uint32(0)
		for at, id := range req.GetTaskIds() {
			task, ok := activity.task(id)
			if !ok || slices.Contains(req.GetTaskIds()[:at], id) {
				return errFrameTask
			}
			value, claimed := progress.of(activity.config.ID, task)
			if claimed || value < task.target {
				return errFrameTask
			}
			if err := tx.FinishActivityTask(tx.ctx, db.FinishActivityTaskParams{CommanderID: tx.commanderID, ActID: activity.config.ID, TaskID: id, Progress: value}); err != nil {
				return err
			}
			points += task.points
			removed.Tasks = append(removed.Tasks, &protobuf.ACT_TASK{Id: proto.Uint32(id), Progress: proto.Uint32(value)})
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, activity.config)
		if err != nil {
			return err
		}
		state.Data1 += points
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		logger.WithFields("Task", logger.FieldValue("act", req.GetActId()), logger.FieldValue("tasks", req.GetTaskIds())).Warn("frame task claim refused: " + err.Error())
		return client.Send(&protobuf.SC_20206{Result: result(err)})
	}
	if err != nil {
		return err
	}
	if err := client.Push(&protobuf.SC_20204{Info: []*protobuf.ACT_TASK_LIST{removed}}); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_20206{Result: result(nil)})
}
