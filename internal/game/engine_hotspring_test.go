package game

// The event's hot springs (type 91).

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openHotSprings opens 6030 during the test.
func openHotSprings(t *testing.T) activityConfig {
	t.Helper()
	const act = 6030
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeHotSpring {
		t.Fatalf("6030: %+v, the client says type 91", old)
	}
	open := old
	open.Time = gamedata.Window{Always: true}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// operateHotSprings sends a CS_11202 to the hot springs and returns the result.
func operateHotSprings(t *testing.T, game *Game, commanderID, cmd uint32, places ...[2]uint32) uint32 {
	t.Helper()
	req := &protobuf.CS_11202{ActivityId: proto.Uint32(6030), Cmd: proto.Uint32(cmd)}
	for _, l := range places {
		req.Kvargs1 = append(req.Kvargs1, &protobuf.KVDATA{Key: proto.Uint32(l[0]), Value: proto.Uint32(l[1])})
	}
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203).GetResult()
}

func hotSpringsOf(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestOracle_HotSprings_Open: opening a spot is AddSlotCount
// (springactivity.lua): data1 + 1 and data2 minus the cost
// (config_data[1][2], 1), up to config_data[1][3]'s 4; without coins, no.
func TestOracle_HotSprings_Open(t *testing.T) {
	config := openHotSprings(t)
	if r := hotSpringRulesOf(config); r.cost != 1 || r.openable != 4 || r.first != 6 {
		t.Fatalf("6030's config_data: %+v, the client says cost 1, 4 more spots, 6 first", r)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	if r := operateHotSprings(t, game, c.ID, 1); r == 0 {
		t.Error("opened a spot without coins")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		state := hotSpringsOf(t, game, c.ID, config)
		state.Data2 = 5
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	for i := range 4 {
		if r := operateHotSprings(t, game, c.ID, 1); r != 0 {
			t.Fatalf("opening spot %d: result %d", i+1, r)
		}
	}
	if r := operateHotSprings(t, game, c.ID, 1); r == 0 {
		t.Error("opened a fifth spot")
	}
	if s := hotSpringsOf(t, game, c.ID, config); s.Data1 != 4 || s.Data2 != 1 {
		t.Errorf("data1 %d data2 %d (4 places, 1 coin)", s.Data1, s.Data2)
	}
}

// TestOracle_HotSprings_Coins: a drop of the pool's virtual item 24 (Hot
// Springs Pass 65749, link_id 6030) adds to its data2 if it is open
// (drop.lua); closed, it stays a virtual item, as before.
func TestOracle_HotSprings_Coins(t *testing.T) {
	if hotSpringCoins()[65749] != 6030 {
		t.Fatalf("65749: %d, the client says link_id 6030 (virtual_type 24)", hotSpringCoins()[65749])
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 2}})) })
	config := openHotSprings(t)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 3}})) })
	if s := hotSpringsOf(t, game, c.ID, config); s.Data2 != 3 {
		t.Errorf("data2 %d (the 3 that dropped with the pool open)", s.Data2)
	}
}

// TestEngine_HotSprings_Ships: placing ships on open spots (kvargs1), a ship
// on a single spot, only one's own and not loaned ships; removing (0) is
// always valid; a ship no longer there leaves its spot on login.
func TestEngine_HotSprings_Ships(t *testing.T) {
	config := openHotSprings(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	var a, b *protobuf.SHIPINFO
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		if a, err = tx.AddShip(101031); err != nil {
			return err
		}
		b, err = tx.AddShip(101041)
		return err
	})
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{1, a.GetId()}, [2]uint32{2, b.GetId()}); r != 0 {
		t.Fatalf("placing two ships: result %d", r)
	}
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{3, a.GetId()}); r == 0 {
		t.Error("placed the same ship on two spots")
	}
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{7, b.GetId()}); r == 0 {
		t.Error("used spot 7 with 6 open")
	}
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{3, 999999}); r == 0 {
		t.Error("placed a ship that is not the commander's")
	}
	npcLoans.Store([2]uint32{c.ID, b.GetId()}, uint32(50832))
	defer npcLoans.Delete([2]uint32{c.ID, b.GetId()})
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{2, 0}, [2]uint32{3, b.GetId()}); r == 0 {
		t.Error("placed a loaned ship")
	}
	npcLoans.Delete([2]uint32{c.ID, b.GetId()})
	if r := operateHotSprings(t, game, c.ID, 2, [2]uint32{2, 0}); r != 0 {
		t.Errorf("taking out: result %d", r)
	}
	if s := hotSpringsOf(t, game, c.ID, config); len(s.Data1List) < 2 || s.Data1List[0] != a.GetId() || s.Data1List[1] != 0 {
		t.Errorf("data1_list %v (%d on 1, 2 empty)", s.Data1List, a.GetId())
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.removeShip(a.GetId()) })
	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == 6030 && len(info.GetData1List()) > 0 && info.GetData1List()[0] != 0 {
			t.Errorf("the retired ship is still on spot 1: %v", info.GetData1List())
		}
	}
}
