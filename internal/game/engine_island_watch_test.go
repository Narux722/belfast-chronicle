package game

import (
	"testing"
	"time"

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
