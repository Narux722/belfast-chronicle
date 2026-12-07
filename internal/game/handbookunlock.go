package game

// Local: the Handbook's unlock tasks given back.
//
// The pages of the commander manual open with tasks (tutorial_handbook_task
// unlock): 23510-23517 open Rookie Missions phases 2-9 ("complete 6 missions
// in phase N", sub_type 114, target the previous page) and 23501-23509 the
// tutorial pages from 201701 on (commander level 8-80, sub_type 1011). The
// server hands them out only to a new commander (grantTasksStarter); a
// commander without them (a Handbook reset dropped them)
// can never open those pages. At every login the ones missing come back:
//   - already met: claimed at once and recorded on their pages, so SC_22300's
//     finished_task_ids carries them and the client opens the page
//     (CommanderManualPage:ChangeUnlock checks leftUnlockTaskIds there);
//   - not yet: handed out with the progress they already have (the claimed
//     page tasks of the previous phase, the commander level); the live flow
//     takes it from there (sub_type 114 events on each claim, SC_20002, and
//     the client submits auto_commit tasks itself, TaskProxy:checkAutoSubmitTask,
//     then CommanderManualProxy:TaskAutoSubmitCall opens the page).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

// restoreHandbookUnlocks gives back the commander's missing unlock tasks and
// returns the ones claimed now and the ones handed out running.
func restoreHandbookUnlocks(ctx context.Context, queries *db.Queries, commander db.Commander, now time.Time) (claimed, running []uint32, err error) {
	finished, err := queries.ListHandbookFinished(ctx, commander.ID)
	if err != nil {
		return nil, nil, err
	}
	done := map[uint32]bool{}
	for _, task := range finished {
		done[task.TaskID] = true
	}
	counters, err := listTaskCounters(ctx, queries, commander.ID)
	if err != nil {
		return nil, nil, err
	}
	stamp := uint32(now.Unix())
	for _, id := range handbookUnlockTasks {
		config, ok := taskConfigs[id]
		if !ok || done[id] {
			continue
		}
		row, err := queries.GetTask(ctx, db.GetTaskParams{CommanderID: commander.ID, TaskID: id})
		have := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
		if have && row.SubmitTime != 0 {
			// claimed but missing on its pages
			if _, err := handbookTaskClaimed(ctx, queries, commander.ID, id); err != nil {
				return nil, nil, err
			}
			claimed = append(claimed, id)
			continue
		}
		progress, err := handbookUnlockProgress(ctx, queries, commander, config, counters)
		if err != nil {
			return nil, nil, err
		}
		if have {
			progress = max(progress, row.Progress)
		}
		if progress >= config.TargetNum {
			if !have {
				if _, err := queries.CreateTask(ctx, db.CreateTaskParams{CommanderID: commander.ID, TaskID: id, Progress: config.TargetNum, AcceptTime: stamp}); err != nil {
					return nil, nil, err
				}
			} else if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: config.TargetNum, CommanderID: commander.ID, TaskID: id}); err != nil {
				return nil, nil, err
			}
			if _, err := queries.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: stamp, CommanderID: commander.ID, TaskID: id}); err != nil {
				return nil, nil, err
			}
			if _, err := handbookTaskClaimed(ctx, queries, commander.ID, id); err != nil {
				return nil, nil, err
			}
			claimed = append(claimed, id)
			continue
		}
		if !have {
			if _, err := queries.CreateTask(ctx, db.CreateTaskParams{CommanderID: commander.ID, TaskID: id, Progress: progress, AcceptTime: stamp}); err != nil {
				return nil, nil, err
			}
			running = append(running, id)
		} else if progress > row.Progress {
			if err := queries.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: progress, CommanderID: commander.ID, TaskID: id}); err != nil {
				return nil, nil, err
			}
		}
	}
	return claimed, running, nil
}

// handbookUnlockProgress is what an unlock task has already: the page tasks
// claimed on its page (sub_type 114), the commander level (1011), else what
// a task of its sub type starts from.
func handbookUnlockProgress(ctx context.Context, queries *db.Queries, commander db.Commander, config taskConfig, counters map[taskCounterKey]uint32) (uint32, error) {
	switch config.SubType {
	case TaskSubHandbookPhase:
		if len(config.target.ids) != 1 {
			return 0, nil
		}
		page := config.target.ids[0]
		finished, err := queries.ListHandbookPageFinished(ctx, db.ListHandbookPageFinishedParams{CommanderID: commander.ID, PageID: page})
		if err != nil {
			return 0, err
		}
		return handbookPageConfigs[page].pt(finished), nil
	case TaskSubLevel:
		return max(commander.Level, counters[taskCounterKey{TaskSubLevel, 0}]), nil
	}
	return initialProgress(config, counters), nil
}

// restoreHandbookUnlocksAtLogin runs restoreHandbookUnlocks in its own
// transaction before SC_22300 is built, and logs what it gave back.
func (game *Game) restoreHandbookUnlocksAtLogin(ctx context.Context, commander db.Commander) error {
	var claimed, running []uint32
	err := game.DB.InTx(ctx, func(queries *db.Queries) (err error) {
		claimed, running, err = restoreHandbookUnlocks(ctx, queries, commander, time.Now())
		return err
	})
	if err != nil {
		return err
	}
	if len(claimed) > 0 || len(running) > 0 {
		logger.WithFields("Handbook", logger.FieldValue("commander", commander.ID)).Info(fmt.Sprintf("unlock tasks given back: claimed (page opened) %v, running %v", claimed, running))
	}
	return nil
}
