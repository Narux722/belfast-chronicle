package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Missions_ClearsOfTheDay: a mission of Hard Mode stages or daily
// challenges opened during the day starts from the ones cleared that day
// (official notes of 2026-11-05), counted once; not from the day before's, and
// the other missions from none.
func TestEngine_Missions_ClearsOfTheDay(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	const (
		hard      = 10060 // Clear any non-event Hard Mode stage 3 times
		hardAny   = 29049 // Clear any Hard Mode stage 3 times (182)
		challenge = 10205 // Complete 3 daily challenges
		module    = 12029 // Clear the Emergency Module Development Daily Challenge 5 times (7010, 7011)
		wins      = 10059 // Sortie and obtain 15 victories
	)
	for id, subType := range map[uint32]uint32{hard: TaskSubHardStage, hardAny: taskSubHardAny, challenge: TaskSubDailyChallenge, module: TaskSubDailyStage, wins: TaskSubWin} {
		if taskConfigs[id].SubType != subType {
			t.Fatalf("mission %d is of sub type %d, not %d", id, taskConfigs[id].SubType, subType)
		}
	}
	played := []TaskEvent{
		{SubType: TaskSubHardStage, Count: 1}, {SubType: TaskSubHardStage, Count: 1},
		{SubType: TaskSubDailyStage, Target: 7010, Count: 1}, {SubType: TaskSubDailyStage, Target: 2000, Count: 1},
		{SubType: TaskSubWin, Target: 1, Count: 4},
	}
	open := func(commanderID uint32, id uint32, at time.Time) uint32 {
		t.Helper()
		added, err := acceptTasks(ctx, game.DB.Queries, commanderID, []uint32{id}, uint32(at.Unix()))
		if err != nil || added == nil {
			t.Fatalf("mission %d not opened: %v", id, err)
		}
		return added.GetInfo()[0].GetProgress()
	}

	c := newTestCommander(t, game.DB, time.Now())
	if _, err := game.applyTaskEvents(ctx, game.DB.Queries, c.ID, played); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for id, want := range map[uint32]uint32{hard: 2, hardAny: 2, challenge: 2, module: 1, wins: 0} {
		if got := open(c.ID, id, now); got != want {
			t.Errorf("mission %d opened at %d, wanted %d", id, got, want)
		}
	}
	// what comes after counts from there, and once
	if _, err := game.applyTaskEvents(ctx, game.DB.Queries, c.ID, []TaskEvent{{SubType: TaskSubHardStage, Count: 1}}); err != nil {
		t.Fatal(err)
	}
	tasks, err := game.DB.ListTasks(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.TaskID == hard && task.Progress != 3 {
			t.Errorf("mission %d at %d after one more, wanted 3", hard, task.Progress)
		}
	}

	// the day after starts over
	c = newTestCommander(t, game.DB, time.Now())
	if err := countTaskDay(ctx, game.DB.Queries, c.ID, derivedTaskEvents(played), now.Add(-day)); err != nil {
		t.Fatal(err)
	}
	if got := open(c.ID, hard, now); got != 0 {
		t.Errorf("yesterday's clears counted: %d", got)
	}
	if err := countTaskDay(ctx, game.DB.Queries, c.ID, []TaskEvent{{SubType: TaskSubDailyChallenge, Count: 1}}, now); err != nil {
		t.Fatal(err)
	}
	if got := open(c.ID, challenge, now); got != 1 {
		t.Errorf("a new day's first daily challenge: %d, wanted 1", got)
	}
}

// The dailies handed out again the same day, once all are claimed, start from
// zero: the clears they were done with don't do them a second time.
func TestEngine_Missions_ClearsOfTheDay_NotTwice(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	now := time.Now()
	for _, id := range dailyTasks.ids {
		game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, dailyTasks.ids, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	if err := countTaskDay(ctx, game.DB.Queries, c.ID, derivedTaskEvents([]TaskEvent{{SubType: TaskSubHardStage, Count: 3}, {SubType: TaskSubDailyStage, Target: 2000, Count: 3}}), now); err != nil {
		t.Fatal(err)
	}
	for _, id := range dailyTasks.ids {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	renewal, err := renewDailies(ctx, game.DB.Queries, c.ID, true, time.Time{}, now)
	if err != nil || renewal == nil || len(renewal.added.GetInfo()) != len(dailyTasks.ids) {
		t.Fatalf("not handed out again: %+v, %v", renewal, err)
	}
	counted := 0
	for _, task := range renewal.added.GetInfo() {
		if !countedByDay(taskConfigs[task.GetId()].SubType) {
			continue
		}
		counted++
		row, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: task.GetId()})
		if err != nil {
			t.Fatal(err)
		}
		if task.GetProgress() != 0 || row.Progress != 0 {
			t.Errorf("daily %d starts at %d, kept at %d", task.GetId(), task.GetProgress(), row.Progress)
		}
	}
	if counted == 0 {
		t.Error("no daily mission of Hard Mode stages or daily challenges")
	}
}
