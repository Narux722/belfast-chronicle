package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_Tasks_EducateEnded: 8001 (sub_type 1070) is done once TB's
// growth ended with an ending picked, 8002 and 8003 (sub_type 1071) once
// Navi's (1) and Lora's (2) did; another character's ending doesn't count.
func TestEngine_Tasks_EducateEnded(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	progress := func(task uint32) uint32 {
		t.Helper()
		config, ok := taskConfigs[task]
		if !ok {
			t.Fatalf("task %d isn't in task_data_template", task)
		}
		value, ok, err := newQuestState(ctx, game.DB.Queries, c.ID).progress(config)
		if err != nil || !ok {
			t.Fatalf("task %d: %v %v", task, ok, err)
		}
		return value
	}
	for _, task := range []uint32{8001, 8002, 8003} {
		if got := progress(task); got != 0 {
			t.Errorf("task %d before any ending: %d", task, got)
		}
	}
	tb := newEducateGame(nil)
	tb.Completed = []uint32{1}
	if err := saveEducate(ctx, game.DB.Queries, c.ID, tb); err != nil {
		t.Fatal(err)
	}
	if got := progress(8001); got != 1 {
		t.Errorf("8001 after TB's ending: %d, expected 1", got)
	}
	navi := &neGame{neState: newNeGame(1, 1), perm: &nePermanent{Finished: []uint32{1}}}
	navi.init()
	if err := saveNeGame(ctx, game.DB.Queries, c.ID, navi); err != nil {
		t.Fatal(err)
	}
	if got := progress(8002); got != 1 {
		t.Errorf("8002 after Navi's ending: %d, expected 1", got)
	}
	if got := progress(8003); got != 0 {
		t.Errorf("8003 after Navi's ending only: %d, expected 0", got)
	}
}
