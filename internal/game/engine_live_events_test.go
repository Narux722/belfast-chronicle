package game

// What an event page changes and the client can't work out by itself comes with
// the operation, not at the next login.

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// operateHearing sends a CS_11202 that must go well and returns the progress of
// the event missions that came with it (SC_20202), by mission.
func operateHearing(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) map[uint32]uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	heard := map[uint32]uint32{}
	for _, sent := range sentPackets(t, client) {
		switch message := sent.Msg.(type) {
		case *protobuf.SC_11203:
			if message.GetResult() != 0 {
				t.Fatalf("%d, cmd %d: result %d", req.GetActivityId(), req.GetCmd(), message.GetResult())
			}
		case *protobuf.SC_20202:
			for _, activity := range message.GetInfo() {
				for _, task := range activity.GetTasks() {
					heard[task.GetId()] = task.GetProgress()
				}
			}
		}
	}
	return heard
}

// heardOf is whether one of the missions of a sub type came.
func heardOf(heard map[uint32]uint32, subType uint32) bool {
	for id := range heard {
		if taskConfigs[id].SubType == subType {
			return true
		}
	}
	return false
}

// TestEngine_LiveEvents_InnMissions: raising a place of the Springtide Inn
// (50434) moves the mission that asks for it (50442, r11) there and then: the
// operation spends the inn's own coins, which is no task event.
func TestEngine_LiveEvents_InnMissions(t *testing.T) {
	config := openInn(t)
	openTasks(t, 50442)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	coin := tables.configs[config.ID].coinItem()
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addTownCoins(coin, 20000, time.Now()) })
	raised := false
	for group, place := range innOf(t, game, c.ID, config).places {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(config.ID), Cmd: proto.Uint32(2), Arg1: proto.Uint32(place)}); err != nil {
			t.Fatal(err)
		}
		if firstOne[*protobuf.SC_11203](t, client, 11203).GetResult() != 0 {
			continue
		}
		raised = true
		heard := false
		for _, sent := range sentPackets(t, client) {
			if message, ok := sent.Msg.(*protobuf.SC_20202); ok {
				for _, activity := range message.GetInfo() {
					heard = heard || activity.GetActId() == 50442 && len(activity.GetTasks()) > 0
				}
			}
		}
		if !heard {
			t.Errorf("place %d of group %d raised and no mission of 50442 came", place, group)
		}
	}
	if !raised {
		t.Error("no place could be raised")
	}
}

// TestEngine_LiveEvents_TurntableMissions: a letter of the ninja's turntable
// done (5096) moves the missions that count them (5094, r04).
func TestEngine_LiveEvents_TurntableMissions(t *testing.T) {
	config := openFrom(t, 5096, activityTypeTurntable, 2)
	openTasks(t, 5094)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	row := turningRows()[config.ConfigID]
	reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1)})
	if reply.GetResult() != 0 {
		t.Fatalf("opening a letter: result %d", reply.GetResult())
	}
	for _, id := range row.TaskTable[reply.GetNumber()[0]-1] {
		if _, err := game.DB.SubmitTask(t.Context(), db.SubmitTaskParams{SubmitTime: uint32(time.Now().Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if heard := operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(2)}); !heardOf(heard, taskSubTurntableDays) {
		t.Errorf("a letter done and no mission that counts them came: %v", heard)
	}
}

// TestEngine_LiveEvents_PuzzleConnectMissions: a request of "Help me, Miss
// Lala!" connected (5691) moves the event's mission for it (5682, r08).
func TestEngine_LiveEvents_PuzzleConnectMissions(t *testing.T) {
	openMissLala(t, 3)
	openTasks(t, 5682)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(441, 5000) })
	request := proto.Uint32(1)
	for _, step := range []uint32{1, 2} {
		operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5691), Cmd: proto.Uint32(step), Arg1: request})
	}
	if heard := operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5691), Cmd: proto.Uint32(3), Arg1: request}); !heardOf(heard, taskSubPuzzleConnectReq) {
		t.Errorf("a request connected and its mission didn't come: %v", heard)
	}
}
