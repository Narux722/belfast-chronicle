package game

// "Help me, Miss Lala!" (type 1001).

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openMissLala opens 5691 during the test from the start of the day days
// days ago (its day days + 1 is today).
func openMissLala(t *testing.T, days int) activityConfig {
	t.Helper()
	const act = 5691
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypePuzzleConnect {
		t.Fatalf("5691: %+v, the client says type 1001", old)
	}
	start := startOfDay(time.Now()).Add(-time.Duration(days) * day)
	open := old
	open.Time = gamedata.Window{Start: start, End: start.Add(20 * day)}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// TestOracle_PuzzleConnect_DayOfTheClient: the activity's day is
// Activity:getDayIndex's, TimeMgr:DiffDay(start, now) + 1 with the server's
// day anchor.
func TestOracle_PuzzleConnect_DayOfTheClient(t *testing.T) {
	anchor := float64(mondayReference())
	client := func(start, now int64) int {
		return int(math.Floor((float64(now)-anchor)/86400)-math.Floor((float64(start)-anchor)/86400)) + 1
	}
	// a start in the middle of the day: the day changes at midnight, not 24 h later
	start := startOfDay(time.Now()).Add(-3*day + 5*time.Hour)
	config := activityConfig{Time: gamedata.Window{Start: start, End: start.Add(20 * day)}}
	for _, dt := range []time.Duration{0, time.Second, 18*time.Hour + 59*time.Minute, 19 * time.Hour, 20 * time.Hour, day, day + 20*time.Hour, 6*day + 5*time.Hour} {
		now := start.Add(dt)
		if got, want := activityDayIndex(config, now), client(start.Unix(), now.Unix()); got != want {
			t.Errorf("%v after the start: day %d, the client says %d", dt, got, want)
		}
	}
}

// TestOracle_PuzzleConnect_Steps: an order's three steps as the client
// counts them (GetPuzzleActivityState) and their order (setActivity: order n
// on day n and with n - 1 complete): delivering charges the 200 fragments,
// connecting gives the order's gear piece.
func TestOracle_PuzzleConnect_Steps(t *testing.T) {
	const act = 5691
	openMissLala(t, 1) // today is day 2
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(441, 1000) })
	step := func(cmd, request uint32) *protobuf.SC_11203 {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(request)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11203](t, client, 11203)
	}
	if r := step(2, 1); r.GetResult() == 0 {
		t.Error("assembled order 1 without delivering the fragments")
	}
	if r := step(1, 2); r.GetResult() == 0 {
		t.Error("delivered order 2 without completing 1")
	}
	if r := step(1, 1); r.GetResult() != 0 {
		t.Fatalf("delivering 1: result %d", r.GetResult())
	}
	if r := step(1, 1); r.GetResult() == 0 {
		t.Error("delivered order 1 twice")
	}
	if r := step(2, 1); r.GetResult() != 0 {
		t.Fatalf("assembling 1: result %d", r.GetResult())
	}
	connect := step(3, 1)
	if connect.GetResult() != 0 || len(connect.GetAwardList()) != 1 || connect.GetAwardList()[0].GetType() != dropTypeEquip || connect.GetAwardList()[0].GetId() != 150440 {
		t.Fatalf("connecting 1: result %d rewards %v (gear 150440)", connect.GetResult(), connect.GetAwardList())
	}
	if r := step(3, 1); r.GetResult() == 0 {
		t.Error("connected order 1 twice")
	}
	if r := step(1, 2); r.GetResult() != 0 {
		t.Fatalf("delivering 2 (day 2, 1 complete): result %d", r.GetResult())
	}
	step(2, 2)
	step(3, 2)
	// the fragments are enough and 2 is complete: only its day is missing
	if r := step(1, 3); r.GetResult() == 0 {
		t.Error("delivered order 3 on day 2")
	}

	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() != act {
			continue
		}
		if !slices.Equal(info.GetData1List(), []uint32{1, 2}) || !slices.Equal(info.GetData2List(), []uint32{1, 2}) || !slices.Equal(info.GetData3List(), []uint32{1, 2}) {
			t.Errorf("SC_11200: data1_list %v data2_list %v data3_list %v (1 and 2 in all three)", info.GetData1List(), info.GetData2List(), info.GetData3List())
		}
	}
	if fragments := resources(t, game, c.ID)[441]; fragments != 600 {
		t.Errorf("fragments %d (1000 - 2 × 200)", fragments)
	}
}
