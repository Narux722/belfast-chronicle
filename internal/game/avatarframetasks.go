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
	"slices"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// frameTaskShipObtain and frameTaskShipLimitBroken are task_ship's kinds.
const (
	frameTaskShipObtain      = 1
	frameTaskShipLimitBroken = 2
	frameMaxLimitBreak       = 3 // avatar_upgrad_3, "max Limit Break"
)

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

