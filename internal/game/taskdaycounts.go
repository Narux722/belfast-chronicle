package game

// The Hard Mode stages and daily challenges of the day. A mission that counts
// them starts, since the update of 2026-11-05, from the ones cleared that same
// day before it opened: with the day's three Hard Mode wins already used, a
// mission just opened couldn't be done until the next [official notes: JP "when
// the mission opens, the clears made that day before it count for its
// progress"; EN and CN, shorter]. The notes say "some missions" and not which:
// every one of these sub types here.
//
// The counts live in commander_activity_key_values with no activity, a list
// for each sub type by target (0 all of them), and the day they are of.

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	taskDayNoActivity = 0
	taskDayOfCounts   = 0xB0FF0B00 // 1 -> the server day of the lists below
	taskDayCounts     = 0xB0FF0C00 // plus the sub type: target -> the day's count
)

// taskDaySubTypes are the sub types counted by day.
var taskDaySubTypes = []uint32{TaskSubHardStage, taskSubHardAny, TaskSubDailyStage, TaskSubDailyChallenge}

func countedByDay(subType uint32) bool {
	for _, kind := range taskDaySubTypes {
		if kind == subType {
			return true
		}
	}
	return false
}

// countTaskDay adds events to the counts of now's day, started over on a new
// one.
func countTaskDay(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent, now time.Time) error {
	started := false
	for _, event := range events {
		if !countedByDay(event.SubType) {
			continue
		}
		if !started {
			started = true
			day, err := queries.ActivityKeyList(ctx, commanderID, taskDayNoActivity, taskDayOfCounts)
			if err != nil {
				return err
			}
			if day[1] != serverDayNumber(now) {
				for _, kind := range taskDaySubTypes {
					if err := queries.DeleteActivityKeyValueList(ctx, commanderID, taskDayNoActivity, taskDayCounts+kind); err != nil {
						return err
					}
				}
				if err := queries.SetActivityKeyValue(ctx, commanderID, taskDayNoActivity, taskDayOfCounts, 1, serverDayNumber(now)); err != nil {
					return err
				}
			}
		}
		targets := []uint32{0}
		if event.Target != 0 {
			targets = append(targets, event.Target)
		}
		for _, target := range targets {
			if err := queries.AddActivityKeyValue(ctx, db.AddActivityKeyValueParams{
				CommanderID: commanderID, ActivityID: taskDayNoActivity, ListKey: taskDayCounts + event.SubType, ItemKey: target, Value: event.Count,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// taskDayProgress is where a mission opened at now starts by what was done
// that day, 0 for the ones that don't count it.
func taskDayProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig, now time.Time) (uint32, error) {
	if !countedByDay(config.SubType) {
		return 0, nil
	}
	day, err := queries.ActivityKeyList(ctx, commanderID, taskDayNoActivity, taskDayOfCounts)
	if err != nil || day[1] != serverDayNumber(now) {
		return 0, err
	}
	counts, err := queries.ActivityKeyList(ctx, commanderID, taskDayNoActivity, taskDayCounts+config.SubType)
	if err != nil {
		return 0, err
	}
	if config.target.any || config.target.min != nil {
		return min(counts[0], config.TargetNum), nil
	}
	total := uint32(0)
	for _, id := range config.target.ids {
		total += counts[id]
	}
	return min(total, config.TargetNum), nil
}
