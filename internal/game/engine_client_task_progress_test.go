package game

// The progress the client counts itself on the tasks of an activity: by the
// task's id (CS_20009), with its activity (CS_20209) or as an event (CS_20016).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// reportProgress sends a CS_20009 with one task and returns the answer's result.
func reportProgress(t *testing.T, game *Game, commanderID, task, mode, progress uint32) uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleUpdateTaskProgress(client, &protobuf.CS_20009{Progressinfo: []*protobuf.TASK_UPDATE{
		{Id: proto.Uint32(task), Mode: proto.Uint32(mode), Progress: proto.Uint32(progress)},
	}}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_20010](t, client, 20010).GetResult()
}

// listedProgress is an activity task's progress as the login lists it.
func listedProgress(t *testing.T, game *Game, commanderID, activity, task uint32) uint32 {
	t.Helper()
	listed, ok, err := game.openActivityTask(context.Background(), commanderID, activity, task, time.Now())
	if err != nil || !ok {
		t.Fatalf("task %d of %d: listed %t, %v", task, activity, ok, err)
	}
	return listed.progress
}

// claimTask claims an activity's task and returns the answer's result.
func claimTask(t *testing.T, game *Game, commanderID, activity, task uint32) uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(activity), TaskIds: []uint32{task}}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_20206](t, client, 20206).GetResult()
}

// TestEngine_ClientProgress_ByTheTaskAlone: "Repel 10 youkai with Hatsuzuki"
// (19210, The Spiriting-Away Incident?'s 4982) goes up with what the minigame
// reports by the task's id, stops at its target and is claimed once.
func TestEngine_ClientProgress_ByTheTaskAlone(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const list, task, target = 4982, 19210, 10
	if config := taskConfigs[task]; config.TargetNum != target || !clientTaskSubType(config.SubType) {
		t.Fatalf("%d: %+v", task, config)
	}
	if r := reportProgress(t, game, c.ID, task, taskProgressSet, 4); r == 0 {
		t.Error("a task of a closed activity went up")
	}
	openTasks(t, list)
	if r := reportProgress(t, game, c.ID, task, taskProgressSet, 4); r != 0 {
		t.Fatalf("report: result %d", r)
	}
	if got := listedProgress(t, game, c.ID, list, task); got != 4 {
		t.Errorf("progress %d, want 4", got)
	}
	if r := claimTask(t, game, c.ID, list, task); r == 0 {
		t.Error("claimed at 4 of 10")
	}
	if r := reportProgress(t, game, c.ID, task, taskProgressAppend, 9); r != 0 {
		t.Fatalf("report: result %d", r)
	}
	if got := listedProgress(t, game, c.ID, list, task); got != target {
		t.Errorf("progress %d, want its target, %d", got, target)
	}
	if r := claimTask(t, game, c.ID, list, task); r != 0 {
		t.Errorf("claim: result %d", r)
	}
	if r := reportProgress(t, game, c.ID, task, taskProgressSet, 5); r == 0 {
		t.Error("a claimed task went back")
	}
	// a mode and a task that aren't
	if r := reportProgress(t, game, c.ID, task+1, 7, 5); r == 0 {
		t.Error("an unknown mode was taken")
	}
	// ActivityTaskProxy's tasks (type 89) aren't known by their id alone
	openTasks(t, 990014)
	if r := reportProgress(t, game, c.ID, 56248, taskProgressSet, 1); r == 0 {
		t.Error("a task of an activity TaskProxy doesn't hold went up")
	}
}

// TestEngine_ClientProgress_AsAnEvent: the To LOVE-Ru minigame's missions (5680)
// come as events, the power-up as their target.
func TestEngine_ClientProgress_AsAnEvent(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	openTasks(t, 5680)
	event := func(kind, target, count uint32) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleClientTaskEvent(client, &protobuf.CS_20016{EventType: proto.Uint32(kind), EventTarget: proto.Uint32(target), EventCount: proto.Uint32(count)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_20017](t, client, 20017).GetResult(); r != 0 {
			t.Fatalf("result %d", r)
		}
	}
	event(2003, 1, 1)
	event(2004, 1, 700)
	for task, want := range map[uint32]uint32{20820: 1, 20821: 0, 20827: 700, 20828: 0} {
		if got := listedProgress(t, game, c.ID, 5680, task); got != want {
			t.Errorf("%d (%s): %d, want %d", task, taskConfigs[task].TargetID, got, want)
		}
	}
	if r := claimTask(t, game, c.ID, 5680, 20820); r != 0 {
		t.Errorf("claim: result %d", r)
	}
}
