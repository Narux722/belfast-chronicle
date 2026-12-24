//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_SongsOfSpring: the mission of a day unlocks its poem, a poem put in order
// gives a Red Envelope once, and the seven, Plum-Petal Poetry once.
func TestLocal_SongsOfSpring(t *testing.T) {
	poems := openTestActivity(t, 4669, activityTypePuzzle)
	missions := openFrom(t, 4670, 18, 8)
	envelopes := openTestActivity(t, 4665, activityTypeRedPackets)
	if len(missions.tasks) != 7 {
		t.Fatalf("missions %v", missions.tasks)
	}
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	send := func(cmd, piece uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(poems.ID), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(piece)})
	}
	unlocked := func() []uint32 {
		info := &protobuf.ACTIVITYINFO{}
		if err := puzzleInfo(ctx, game.DB.Queries, c.ID, poems, stateOf(t, game, c.ID, poems), info, nil); err != nil {
			t.Fatal(err)
		}
		return info.GetData1List()
	}
	for i, task := range missions.tasks {
		piece := uint32(70119 + i)
		if send(puzzleActivate, piece).GetResult() == 0 {
			t.Fatalf("poem %d, before its mission", i+1)
		}
		config := taskConfigs[task]
		if _, err := game.DB.CreateTask(ctx, db.CreateTaskParams{CommanderID: c.ID, TaskID: task, Progress: config.TargetNum}); err != nil {
			t.Fatal(err)
		}
		claim, ok, err := game.taskClaim(ctx, c.ID, task)
		if err != nil || !ok {
			t.Fatalf("mission %d: %v %v", task, ok, err)
		}
		if i == 2 { // claimed while the page was closed: nothing told the game, the next login does
			closed := activityConfigs[poems.ID]
			shut := closed
			shut.Time.Always = false
			activityConfigs[poems.ID] = shut
			_, err = game.claimTasks(ctx, fakeClient(c.ID), []taskClaimed{claim}, nil)
			activityConfigs[poems.ID] = closed
		} else {
			var drops []*protobuf.DROPINFO
			drops, err = game.claimTasks(ctx, fakeClient(c.ID), []taskClaimed{claim}, nil)
			if givenOf(drops, dropTypeVItem, piece) != 1 {
				t.Errorf("mission %d gives %v", task, drops)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := unlocked(); len(got) != i+1 || !slices.Contains(got, piece) {
			t.Fatalf("unlocked after mission %d: %v", i+1, got)
		}
		if send(puzzleComplete, 0).GetResult() == 0 {
			t.Fatalf("complete with %d poems", i)
		}
		if solved := send(puzzleActivate, piece); solved.GetResult() != 0 || givenOf(solved.GetAwardList(), dropTypeVItem, 60024) != 1 {
			t.Fatalf("poem %d: %v", i+1, solved)
		}
		if send(puzzleActivate, piece).GetResult() == 0 {
			t.Fatalf("poem %d paid twice", i+1)
		}
	}
	if got := stateOf(t, game, c.ID, envelopes).Data1; got != 7 {
		t.Errorf("%d envelopes to open", got)
	}
	if done := send(puzzleComplete, 0); done.GetResult() != 0 || givenOf(done.GetAwardList(), dropTypeEquip, 3800) != 1 {
		t.Errorf("the seven: %v", done)
	}
	if send(puzzleComplete, 0).GetResult() == 0 {
		t.Error("the gear, twice")
	}
}
