package game

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ggmolly/belfast/internal/db"
)

// The commander's battle record on the profile: sorties and sorties won,
// exercises and exercises won, commissions completed and the highest
// exercise rank reached (Player.attackCount, winCount, pvp_attack_count,
// pvp_win_count, collect_attack_count and maxRank; SC_11003 and
// DETAIL_INFO). The client adds to its own copy after each battle and each
// commission; the server counts the same things, so that a login shows what
// the client had.
//
// What a battle counts as is battle_cost_template.attack_count of its system
// (FinishStageCommand.GeneralPlayerCosume): 1 a sortie, won with a score
// above C; 2 an exercise; 0 nothing (Operation Siren, the boss rush, the
// guild's boss, the challenges). The table isn't among the server's: its
// systems are listed in sortieSystems.
// [client 9.3.397: controller/command/stage/finishstagecommand.lua,
// controller/command/event/eventfinishcommand.lua, battle_cost_template]

// recordSub* are the task counters the record is kept in besides the ones
// the tasks have already (TaskSubExercise, TaskSubCommission): sub types of
// their own, that no task of the tables counts.
const (
	recordSubSortie    = 1<<31 | 1<<16 | (iota + 1) // sorties fought
	recordSubSortieWin                              // sorties won
	recordSubBestRank                               // the highest exercise rank reached, an arena_data_rank id
)

// the highest rank is a value, not a count
func init() { taskAbsoluteSubTypes[recordSubBestRank] = true }

// sortieSystems are the systems whose battles are sorties (attack_count 1):
// the campaign and event maps, the daily challenges, the event bosses and
// the boss stages.
var sortieSystems = map[uint32]bool{
	systemScenario:           true,
	systemRoutine:            true,
	systemSubRoutine:         true,
	systemActBoss:            true,
	systemHPShareActBoss:     true,
	systemBossSingle:         true,
	systemBossSingleVariable: true,
}

// sortieEvents are what a battle fought in system adds to the record: a
// sortie, and a sortie won. Nothing for a system whose battles aren't
// sorties. A battle of an event's EX stage (chapter_template.model
// ChapterConst.TypeExtra) isn't one either: BattleGateScenario.Exit tells
// GeneralPlayerCosume not to count it, its caller leaves it out.
func sortieEvents(system uint32, win bool) []TaskEvent {
	if !sortieSystems[system] {
		return nil
	}
	events := []TaskEvent{{SubType: recordSubSortie, Count: 1}}
	if win {
		events = append(events, TaskEvent{SubType: recordSubSortieWin, Count: 1})
	}
	return events
}

// battleRecord is the commander's record as the profile shows it.
type battleRecord struct {
	sorties, sortieWins     uint32
	exercises, exerciseWins uint32
	commissions             uint32
	bestRank                uint32
}

// commanderBattleRecord reads the record from the commander's task counters.
// The exercises are TaskSubExercise's (every one fought, and the ones won);
// the commissions TaskSubCommission's less the event commissions, which the
// client doesn't count (they aren't EventFinishCommand's). The highest rank
// is at least the season's.
func commanderBattleRecord(ctx context.Context, queries *db.Queries, commanderID uint32) (battleRecord, error) {
	counters, err := listTaskCounters(ctx, queries, commanderID)
	if err != nil {
		return battleRecord{}, err
	}
	count := func(subType, target uint32) uint32 { return counters[taskCounterKey{subType, target}] }
	record := battleRecord{
		sorties:      count(recordSubSortie, 0),
		sortieWins:   count(recordSubSortieWin, 0),
		exercises:    count(TaskSubExercise, 0),
		exerciseWins: count(TaskSubExercise, exerciseTaskWin),
		bestRank:     max(count(recordSubBestRank, 0), 1),
	}
	if all, event := count(TaskSubCommission, 0), count(taskSubEventCommission, 0); all > event {
		record.commissions = all - event
	}
	exercise, err := queries.GetExercise(ctx, commanderID)
	if err == nil {
		record.bestRank = max(record.bestRank, exercise.BestRank)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return battleRecord{}, err
	}
	return record, nil
}

// recordBestRank keeps the highest exercise rank reached across the seasons.
func (tx *Tx) recordBestRank(rank uint32) error {
	best, err := taskCounter(tx.ctx, tx.Queries, tx.commanderID, recordSubBestRank, 0)
	if err != nil {
		return err
	}
	if rank > best {
		tx.event(TaskEvent{SubType: recordSubBestRank, Count: rank})
	}
	return nil
}
