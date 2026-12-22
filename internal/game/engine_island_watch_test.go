package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_NotifiesPriceOfDay: with the owner on the island, when a
// market day starts the server takes the new price and sends it (SC_21242),
// only once.
func TestEngine_Island_NotifiesPriceOfDay(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	client := fakeClient(commander.ID)
	now := serverNow()
	watch := &islandWatch{tradeDay: islandTradeDay(now).Add(-day).Unix()}
	if err := game.islandWatchTick(client, watch, now); err != nil {
		t.Fatal(err)
	}
	var prices []*protobuf.SC_21242
	for _, e := range sentPackets(t, client) {
		if msg, ok := e.Msg.(*protobuf.SC_21242); ok {
			prices = append(prices, msg)
		}
	}
	end := uint32(islandTradeDay(now).Add(day).Unix())
	if len(prices) != 1 || prices[0].GetIslandId() != commander.ID || prices[0].GetTodayPrice().GetTimestamp() != end || prices[0].GetTodayPrice().GetPrice() == 0 {
		t.Fatalf("price notices: %v (end of day %d)", prices, end)
	}
	if watch.tradeDay != islandTradeDay(now).Unix() {
		t.Errorf("the watcher does not remember the notified day")
	}
	other := fakeClient(commander.ID)
	if err := game.islandWatchTick(other, watch, now); err != nil {
		t.Fatal(err)
	}
	for _, e := range sentPackets(t, other) {
		if _, ok := e.Msg.(*protobuf.SC_21242); ok {
			t.Errorf("the same day was notified twice")
		}
	}
}

// TestEngine_Island_ChangesOfNPC: from one set of event characters to the
// next come the additions (2), the item changes (1) and the removals (3).
func TestEngine_Island_ChangesOfNPC(t *testing.T) {
	before := map[uint32]uint32{10: 100, 20: 200}
	after := map[uint32]uint32{20: 201, 30: 300}
	got := islandNpcChanges(before, after)
	expected := [][3]uint32{{islandNpcUpdate, 20, 201}, {islandNpcAdd, 30, 300}, {islandNpcDel, 10, 100}}
	if len(got) != len(expected) {
		t.Fatalf("changes: %v", got)
	}
	for i, e := range expected {
		if got[i].GetType() != e[0] || got[i].GetId() != e[1] || got[i].GetObjectId() != e[2] {
			t.Errorf("change %d: %v, expected %v", i, got[i], e)
		}
	}
	if len(islandNpcChanges(before, before)) != 0 {
		t.Errorf("without changes nothing is notified")
	}
}

// TestEngine_Island_RestaurantsOfTheNewDay: with the island open at midnight,
// the restaurants' openings and event of the new day reach the client then
// (SC_21422 type 1, its daily refresh), not with a request that a client with
// no openings left never makes.
func TestEngine_Island_RestaurantsOfTheNewDay(t *testing.T) {
	official(t)
	game := newGame(t)
	now := serverNow()
	c := newTestCommander(t, game.DB, now)
	var restaurant uint32
	for _, id := range sortedKeys(islandRestaurants) {
		restaurant = id
		break
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		state.public().AbilityList = append(state.public().AbilityList, islandRestaurants[restaurant].AbilityID)
		if _, err := tx.ownIslandOrders(now); err != nil {
			return err
		}
		state.public().TradeSys.TodayNum = []*protobuf.PB_TRADE_NUM{{TradeId: proto.Uint32(restaurant), Num: proto.Uint32(9)}}
		return nil
	})
	midnight := nextDay(now)
	if wait := islandWatchWait(midnight.Add(-10 * time.Second)); wait != 11*time.Second {
		t.Fatalf("ten seconds before midnight the watch looks again in %v", wait)
	}
	if wait := islandWatchWait(midnight.Add(time.Hour)); wait != islandWatchEvery {
		t.Fatalf("an hour into the day the watch looks again in %v", wait)
	}
	watch := &islandWatch{day: startOfDay(now).Unix(), tradeDay: islandTradeDay(now).Unix() + 86400*7}
	same := fakeClient(c.ID)
	if err := game.islandWatchTick(same, watch, now); err != nil {
		t.Fatal(err)
	}
	if ids := idsSent(t, same); len(ids) != 0 {
		t.Fatalf("%v sent on the same day", ids)
	}
	client := fakeClient(c.ID)
	if err := game.islandWatchTick(client, watch, nextDay(now).Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if told := firstOne[*protobuf.SC_21422](t, client, 21422); told.GetType() != 1 {
		t.Fatalf("type %d, want the daily refresh", told.GetType())
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := tx.island()
		if err == nil && state.openedToday(restaurant) != 0 {
			t.Errorf("%d openings of the new day already spent", state.openedToday(restaurant))
		}
		return err
	})
	again := fakeClient(c.ID)
	if err := game.islandWatchTick(again, watch, nextDay(now).Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if ids := idsSent(t, again); len(ids) != 0 {
		t.Fatalf("%v sent twice for the same day", ids)
	}
}
