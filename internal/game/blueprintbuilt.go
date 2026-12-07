package game

// Las tareas de una investigación del Astillero cuya nave ya está
// construida (motor): quedan cobradas, como las deja el juego
// oficial (FinishBluePrintCommand solo construye cuando lo están). El panel
// de upstream (UnlockBlueprint) construía sin ellas y el Dev. Dock pedía
// CS_20007 sin parar.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// claimBlueprintTask hands in research task id for the commander without
// asking anything: its progress set to its target_num and its submit_time to
// now (nothing paid for a "Gather" task, nothing given: the research's tasks
// have no award). It returns the task as the client adds it.
func claimBlueprintTask(ctx context.Context, queries *db.Queries, commanderID, id, now uint32) (*protobuf.TASK_ADD, error) {
	task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
	if err != nil {
		return nil, err
	}
	target := max(task.Progress, taskConfigs[id].TargetNum)
	if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: target, CommanderID: commanderID, TaskID: id}); err != nil {
		return nil, err
	}
	submit := task.SubmitTime
	if submit == 0 {
		submit = now
		if _, err := queries.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: now, CommanderID: commanderID, TaskID: id}); err != nil {
			return nil, err
		}
	}
	return &protobuf.TASK_ADD{Id: proto.Uint32(id), Progress: proto.Uint32(target), AcceptTime: proto.Uint32(task.AcceptTime), SubmitTime: proto.Uint32(submit)}, nil
}

// claimBuiltBlueprint records every task of a research whose ship is built
// claimed (accepted first when missing), as the official game leaves it:
// FinishBluePrintCommand only builds once they all are. The panel's
// UnlockBlueprint built ships without them, and the Dev. Dock then showed
// their tasks opening (ShipBluePrint:getTaskStateById finds no TaskVO) and
// asked CS_20007 for them without end, hundreds a second, each refused since
// the research is built. It returns the tasks recorded.
func claimBuiltBlueprint(ctx context.Context, queries *db.Queries, commanderID uint32, config blueprintConfig, now uint32) ([]*protobuf.TASK_ADD, error) {
	var claimed []*protobuf.TASK_ADD
	for _, id := range config.taskIDs() {
		task, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
		switch {
		case err == nil && task.SubmitTime != 0:
			continue
		case errors.Is(err, sql.ErrNoRows):
			added, err := acceptTasks(ctx, queries, commanderID, []uint32{id}, now)
			if err != nil {
				return claimed, err
			}
			if added == nil {
				continue
			}
		case err != nil:
			return claimed, err
		}
		info, err := claimBlueprintTask(ctx, queries, commanderID, id, now)
		if err != nil {
			return claimed, err
		}
		claimed = append(claimed, info)
	}
	return claimed, nil
}

// builtBlueprintTask answers CS_20007 for a task of a research whose ship is
// built: the task recorded claimed (claimBuiltBlueprint) and pushed ahead of
// the reply, so the client finds it finished instead of asking again.
func (tx *Tx) builtBlueprintTask(id uint32, config blueprintConfig, now time.Time) (*protobuf.TASK_ADD, error) {
	if _, err := claimBuiltBlueprint(tx.ctx, tx.Queries, tx.commanderID, config, uint32(now.Unix())); err != nil {
		return nil, err
	}
	task, err := tx.GetTask(tx.ctx, db.GetTaskParams{CommanderID: tx.commanderID, TaskID: id})
	if err != nil {
		return nil, cmp.Or(ignoreNoRows(err), errRefused)
	}
	info := &protobuf.TASK_ADD{Id: proto.Uint32(id), Progress: proto.Uint32(task.Progress), AcceptTime: proto.Uint32(task.AcceptTime), SubmitTime: proto.Uint32(task.SubmitTime)}
	tx.push(&protobuf.SC_20003{Info: []*protobuf.TASK_ADD{info}})
	return info, nil
}

// ignoreNoRows is err unless it is sql.ErrNoRows.
func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// claimBuiltTasks records the tasks of a research whose ship was just built
// claimed (claimBuiltBlueprint), after err, what building it returned.
func (tx *Tx) claimBuiltTasks(config blueprintConfig, err error, now time.Time) error {
	if err != nil {
		return err
	}
	_, err = claimBuiltBlueprint(tx.ctx, tx.Queries, tx.commanderID, config, uint32(now.Unix()))
	return err
}
