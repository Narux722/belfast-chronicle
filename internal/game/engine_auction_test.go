package game

import (
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Auction_FallbackItemRepeats: a lot that draws no item gets the
// lowest rarity's first item, the same in every draw (it used to be the
// first pool in a map's order, which changes from one run to the next).
func TestEngine_Auction_FallbackItemRepeats(t *testing.T) {
	if len(auction.byRarity) == 0 {
		t.Fatal("auction_collection: no item loaded")
	}
	lowest := slices.Min(slices.Collect(maps.Keys(auction.byRarity)))
	want := auction.byRarity[lowest][0]
	// a value of 0 and no rarity to draw from: nothing is added
	session := auctionSessionConfig{values: []auctionValueRange{{lo: 0, hi: 0, weight: 1}}}
	for range 50 {
		if ids := drawAuctionItems(session); len(ids) != 1 || ids[0] != want {
			t.Fatalf("the lot with nothing drawn has %v, [%d] expected", ids, want)
		}
	}
}

// TestEngine_Auction_RepeatableMission: "Win items worth a total of at least
// 2,000,000 Bid Coins in a single auction" (100000, task type 20) is claimed as
// often as it is done. The client keeps it when it is claimed and learns that it
// starts again from its progress; each auction counts by itself, and the best one
// until it is claimed.
func TestEngine_Auction_RepeatableMission(t *testing.T) {
	const missions, repeatable = 970001, 100000
	if taskConfigs[repeatable].Type != taskTypeRepeatable {
		t.Fatalf("mission %d is of type %d", repeatable, taskConfigs[repeatable].Type)
	}
	openTasks(t, missions)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	// won wins an auction worth value and gives the progress the client hears of
	won := func(value uint32) uint32 {
		t.Helper()
		told := uint32(1 << 31)
		_, pushes := inTx(t, game, c.ID, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: TaskSubAuctionLotTotal, Count: value})
			return nil
		})
		for _, push := range pushes {
			if message, ok := push.(*protobuf.SC_20202); ok {
				for _, activity := range message.GetInfo() {
					for _, task := range activity.GetTasks() {
						if task.GetId() == repeatable {
							told = task.GetProgress()
						}
					}
				}
			}
		}
		return told
	}
	// login is the progress the login says
	login := func() uint32 {
		t.Helper()
		lists, err := game.activityTaskLists(t.Context(), game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, activity := range lists {
			for _, task := range activity.tasks {
				if activity.id == missions && task.taskID == repeatable {
					return task.progress
				}
			}
		}
		t.Fatal("the mission isn't listed")
		return 0
	}
	claim := func() (uint32, []uint32) {
		client := fakeClient(c.ID)
		req := &protobuf.CS_20205{ActId: proto.Uint32(missions), TaskIds: []uint32{repeatable}}
		if err := game.handleSubmitActivityTasks(client, req); err != nil {
			t.Fatal(err)
		}
		result := uint32(1)
		var fromZero []uint32
		for _, sent := range sentPackets(t, client) {
			switch message := sent.Msg.(type) {
			case *protobuf.SC_20206:
				result = message.GetResult()
			case *protobuf.SC_20202:
				for _, activity := range message.GetInfo() {
					for _, task := range activity.GetTasks() {
						if task.GetProgress() == 0 {
							fromZero = append(fromZero, task.GetId())
						}
					}
				}
			case *protobuf.SC_20204:
				for _, activity := range message.GetInfo() {
					if len(activity.GetTasks()) > 0 {
						t.Errorf("the claim takes %v away", activity.GetTasks())
					}
				}
			}
		}
		return result, fromZero
	}
	// the client takes 1 as done, whatever the target
	if told := won(500_000); told != 0 || login() != 0 {
		t.Errorf("an auction of 500,000: the client hears %d and the login says %d", told, login())
	}
	if result, _ := claim(); result == 0 {
		t.Error("claimed for an auction of 500,000")
	}
	if told := won(2_500_000); told != 1 || login() != 1 {
		t.Errorf("an auction of 2,500,000: the client hears %d and the login says %d", told, login())
	}
	if told := won(100); told != 1 { // a small one doesn't take it back
		t.Errorf("a small one after it: the client hears %d", told)
	}
	if result, again := claim(); result != 0 || !slices.Equal(again, []uint32{repeatable}) {
		t.Errorf("claimed once: result %d, from zero %v", result, again)
	}
	if result, _ := claim(); result == 0 {
		t.Error("claimed twice for one auction")
	}
	won(1_000_000)
	if result, _ := claim(); result == 0 {
		t.Error("claimed for an auction of less")
	}
	won(2_000_000)
	if result, _ := claim(); result != 0 {
		t.Errorf("claimed again: result %d", result)
	}
	// one an earlier version kept as finished opens at the next login
	if err := game.DB.FinishActivityTask(t.Context(), db.FinishActivityTaskParams{CommanderID: c.ID, ActID: missions, TaskID: repeatable, Progress: 2_000_000}); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.reopenRepeatables() })
	won(3_000_000)
	if result, _ := claim(); result != 0 {
		t.Errorf("kept as finished: result %d", result)
	}
	// what an earlier version kept is how much the auction was worth
	for worth, want := range map[uint32]uint32{1_900_000: 0, 2_000_000: 1} {
		if err := game.DB.SetActivityTaskProgress(t.Context(), db.SetActivityTaskProgressParams{CommanderID: c.ID, ActID: missions, TaskID: repeatable, Progress: worth}); err != nil {
			t.Fatal(err)
		}
		if got := login(); got != want {
			t.Errorf("%d kept by an earlier version: the login says %d", worth, got)
		}
	}
}
