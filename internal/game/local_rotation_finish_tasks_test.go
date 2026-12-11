//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_TasksClaimedOfOtherActivity: "Unlock all the clues" (21656,
// sub_type 90, in 5875) names 5877's 105 clues. The server only counted the
// ones claimed in the same activity, so it stayed at 0 even if clues were
// claimed. Now it counts the ones claimed in any.
func TestEngine_TasksClaimedOfOtherActivity(t *testing.T) {
	const (
		clues   = 5877
		resumen = 5875
		clue    = 21501 // "Clear any stage" twice
		all     = 21656 // "Unlock all the clues"
	)
	rot := rotationWith(t, clues)
	if rot == "" {
		t.Skip("no rotation opens 5877")
	}
	if !withRotationActive(t, rot) {
		return
	}
	ctx := t.Context()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.Queries.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: c.ID, ActID: clues, TaskID: clue, Progress: 2}); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(clues), TaskIds: []uint32{clue}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_20206](t, client, 20206).GetResult(); r != 0 {
		t.Fatalf("claiming clue %d: result %d", clue, r)
	}
	activities, err := game.activityTaskLists(ctx, game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range activities {
		if activity.id != resumen {
			continue
		}
		for _, task := range activity.tasks {
			if task.taskID == all {
				if task.progress != 1 {
					t.Errorf("'Unlock all the clues' (%d): progress %d with one clue claimed", all, task.progress)
				}
				return
			}
		}
	}
	t.Fatalf("%d is not among %d's open tasks", all, resumen)
}
