package game

// The secretary's personal tasks (local, 2026-11-29). Tapping the main
// screen's secretary (MainBasePainting:TriggerPersonalTask) sends CS_20007
// for the first unfinished task of her pg.task_data_trigger group, a client
// table Belfast doesn't have: hidden tasks (task_data_template type 5,
// Task.TYPE_HIDDEN), chains such as Shimakaze's 5711 "Acquire 3 Torpedo
// Tempura" → 5712 → ... handleTriggerTask only knew the research and guild
// tasks: every tap was refused and the chain never started (seen in the log,
// "Task | id=5711 | trigger refused" at each login). Now a hidden task is
// handed out when asked for (the running one answered as it is; a claimed one
// refused); its next ones come with each claim (next_task).

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// taskTypeHidden is Task.TYPE_HIDDEN, the secretaries' personal tasks.
const taskTypeHidden = 5

// triggerHiddenTask answers CS_20007 for a hidden task; handled is false for
// any other task.
func (tx *Tx) triggerHiddenTask(id uint32, now time.Time) (task *protobuf.TASK_ADD, handled bool, err error) {
	config, ok := taskConfigs[id]
	if !ok || config.Type != taskTypeHidden {
		return nil, false, nil
	}
	row, err := tx.GetTask(tx.ctx, db.GetTaskParams{CommanderID: tx.commanderID, TaskID: id})
	switch {
	case err == nil && row.SubmitTime != 0:
		return nil, true, errRefused
	case err == nil:
		return &protobuf.TASK_ADD{Id: proto.Uint32(id), Progress: proto.Uint32(row.Progress), AcceptTime: proto.Uint32(row.AcceptTime), SubmitTime: proto.Uint32(0)}, true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return nil, true, err
	}
	added, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, []uint32{id}, uint32(now.Unix()))
	if err != nil {
		return nil, true, err
	}
	if added == nil || len(added.Info) == 0 {
		return nil, true, errRefused
	}
	return added.Info[0], true, nil
}

// hiddenTaskIDs are every hidden task: their claimed ones go in SC_20001
// with their submit_time (taskList), so TaskProxy keeps them as finished and
// MainBasePainting stops asking for them (a claimed 5711 was asked for again
// at every tap: its finishData only comes from SC_20001 and claims).
var hiddenTaskIDs = sync.OnceValue(func() map[uint32]bool {
	ids := map[uint32]bool{}
	for id, config := range taskConfigs {
		if config.Type == taskTypeHidden {
			ids[id] = true
		}
	}
	return ids
})
