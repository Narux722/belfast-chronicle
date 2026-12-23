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
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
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

// A ship's story counts only the copy that is a secretary, from its third step
// on: the 20 wins with her in the fleet, in sorties that spend oil, her
// affinity, her limit breaks and her level; what she already reached counts at
// once [wiki JP: キャラストーリー (strong)]. The steps before are of any ship.

// storyShips are the commander's secretaries, whose wins count for their
// story; none in a sortie that spent no oil.
func storyShips(ctx context.Context, queries *db.Queries, commanderID, oil uint32) (map[uint32]bool, error) {
	if oil == 0 {
		return nil, nil
	}
	rows, err := queries.ListSecretaries(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	ships := make(map[uint32]bool, len(rows))
	for _, row := range rows {
		ships[row.ShipID] = true
	}
	return ships, nil
}

// storyProgress is questState.progress for the steps of a ship's story that
// are a state of hers.
func (s *questState) storyProgress(config taskConfig) (uint32, bool, error) {
	if config.Type != taskTypeHidden {
		return 0, false, nil
	}
	ids := gamedata.IDs(config.TargetID)
	if len(ids) == 0 {
		return 0, false, nil
	}
	group := ids[0]
	var value func(ship db.Ship) uint32
	switch config.SubType {
	case taskSubAffinityShip:
		value = func(ship db.Ship) uint32 { return ship.Intimacy }
	case taskSubMaxShipLevel:
		value = func(ship db.Ship) uint32 { return ship.Level }
	case taskSubFullyBroken: // the target is her last limit break
		last := ownableShips[group].Star
		group = shipGroup(group)
		value = func(ship db.Ship) uint32 {
			if last > 0 && ownableShips[ship.TemplateID].Star >= last {
				return 1
			}
			return 0
		}
	case taskSubLimitBreak:
		value = func(ship db.Ship) uint32 { return ownableShips[ship.TemplateID].Star }
	default:
		return 0, false, nil
	}
	secretaries, err := storyShips(s.ctx, s.queries, s.commanderID, 1)
	if err != nil {
		return 0, true, err
	}
	ships, err := s.loadShips()
	if err != nil {
		return 0, true, err
	}
	best := uint32(0)
	for _, ship := range ships {
		if secretaries[ship.ID] && shipGroup(ship.TemplateID) == group {
			best = max(best, value(ship))
		}
	}
	return best, true, nil
}
