package game

// The event commissions (type 76).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openCommissions opens 50801 from the start of yesterday: today is its day
// 2 (commission 50005, four ships, 360 EXP).
func openCommissions(t *testing.T) activityConfig {
	t.Helper()
	const act = 50801
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeCollectionEvent {
		t.Fatalf("50801: %+v, the client says type 76", old)
	}
	open := old
	open.Time = gamedata.Window{Start: startOfDay(time.Now()).Add(-day), End: time.Now().Add(20 * day)}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

func operateCommission(t *testing.T, game *Game, commanderID, cmd, id uint32, ships []uint32) *protobuf.SC_11203 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(50801), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(id), ArgList: ships}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

func newShips(t *testing.T, game *Game, commanderID uint32, n int) []uint32 {
	t.Helper()
	var ids []uint32
	inTx(t, game, commanderID, func(tx *Tx) error {
		for range n {
			ship, err := tx.AddShip(101031)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return nil
	})
	return ids
}

// TestOracle_CommissionsEvent: the page offers its day's commission
// (getDayIndex from data1, which is the activity's start) and only one at a
// time; it asks for the commission's ships (CanJoinEvent); delivering it with
// the time met gives its EXP (number[1]), the great success (number[2]) and
// its rewards, and adds it to data1_list: that day does not come back;
// abandoning frees it.
func TestOracle_CommissionsEvent(t *testing.T) {
	config := openCommissions(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == 50801 && info.GetData1() != uint32(config.Time.Start.Unix()) {
			t.Errorf("data1 %d, it must be the start %d (getDayIndex)", info.GetData1(), config.Time.Start.Unix())
		}
	}
	ships := newShips(t, game, c.ID, 4)
	if r := operateCommission(t, game, c.ID, 1, 50001, ships); r.GetResult() == 0 {
		t.Error("joined day 1's commission on day 2")
	}
	if r := operateCommission(t, game, c.ID, 1, 50005, ships[:3]); r.GetResult() == 0 {
		t.Error("joined with three ships (it asks for four)")
	}
	if r := operateCommission(t, game, c.ID, 1, 50005, ships); r.GetResult() != 0 {
		t.Fatalf("unirse a 50005: result %d", r.GetResult())
	}
	if r := operateCommission(t, game, c.ID, 1, 50005, ships); r.GetResult() == 0 {
		t.Error("joined with one in progress")
	}
	list, _ = game.activityList(context.Background(), c)
	for _, info := range list.GetActivityList() {
		if info.GetId() == 50801 && (len(info.GetCollectionList()) != 1 || !slices.Equal(info.GetCollectionList()[0].GetShipIdList(), ships)) {
			t.Errorf("SC_11200 collection_list %v (50005's with its ships)", info.GetCollectionList())
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(time.Hour).Unix()))
	})
	if r := operateCommission(t, game, c.ID, 2, 50005, nil); r.GetResult() == 0 {
		t.Error("delivered before time")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	end := operateCommission(t, game, c.ID, 2, 50005, nil)
	if end.GetResult() != 0 || len(end.GetNumber()) != 2 || end.GetNumber()[0] != 360 || len(end.GetAwardList()) == 0 {
		t.Fatalf("delivering: result %d number %v rewards %v (360 EXP and rewards)", end.GetResult(), end.GetNumber(), end.GetAwardList())
	}
	state, err := activityState(context.Background(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(state.Data1List, []uint32{50005}) {
		t.Errorf("data1_list %v ([50005])", state.Data1List)
	}
	if r := operateCommission(t, game, c.ID, 1, 50005, ships); r.GetResult() == 0 {
		t.Error("joined the finished day's one again")
	}

	other := newTestCommander(t, game.DB, dayShop)
	theirs := newShips(t, game, other.ID, 4)
	if r := operateCommission(t, game, other.ID, 1, 50005, theirs); r.GetResult() != 0 {
		t.Fatalf("joining (another commander): result %d", r.GetResult())
	}
	// finished, it is not abandoned: it is delivered
	inTx(t, game, other.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	if r := operateCommission(t, game, other.ID, 3, 50005, nil); r.GetResult() == 0 {
		t.Error("abandoned a finished commission")
	}
	inTx(t, game, other.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(time.Hour).Unix()))
	})
	if r := operateCommission(t, game, other.ID, 3, 50005, nil); r.GetResult() != 0 {
		t.Fatalf("abandoning: result %d", r.GetResult())
	}
	if r := operateCommission(t, game, other.ID, 3, 50005, nil); r.GetResult() == 0 {
		t.Error("abandoned one that was no longer in progress")
	}
}
