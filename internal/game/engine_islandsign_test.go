package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_IslandSign_OneADay: the sign-in lists the collected tasks and
// the next one; once one is collected, no other until the next server day.
func TestEngine_IslandSign_OneADay(t *testing.T) {
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	tasks := []activityTask{{taskID: 1}, {taskID: 2}, {taskID: 3}}
	listed := func(at time.Time) []uint32 {
		t.Helper()
		got, err := islandSignTasks(ctx, game.DB.Queries, c.ID, tasks, at)
		if err != nil {
			t.Fatal(err)
		}
		ids := []uint32{}
		for _, task := range got {
			ids = append(ids, task.taskID)
		}
		return ids
	}
	if got := listed(now); len(got) != 1 || got[0] != 1 {
		t.Fatalf("first day: %v, expected [1]", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.islandSigned(now) })
	tasks[0].finished = true
	if got := listed(now); len(got) != 1 || got[0] != 1 {
		t.Errorf("after signing today: %v, expected the collected [1] only", got)
	}
	if got := listed(now.Add(24 * time.Hour)); len(got) != 2 || got[1] != 2 {
		t.Errorf("the next day: %v, expected [1 2]", got)
	}
}
