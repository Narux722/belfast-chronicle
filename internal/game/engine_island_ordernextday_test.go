package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_IslandOrder_TheNextDay: an order left for the next day is one like the others
// once that day comes: it can be replaced, and goes to the day after with the others when
// the day's limit is reached.
func TestEngine_IslandOrder_TheNextDay(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	slotID := uint32(0)
	set := func(submit time.Time) {
		t.Helper()
		inTx(t, game, commander, func(tx *Tx) error {
			state, err := tx.ownIslandOrders(serverNow())
			if err != nil {
				return err
			}
			for _, slot := range state.orders().GetSlotList() {
				if slot.GetType() == islandOrderNormal {
					slotID = slot.GetId()
					slot.ViewFlag = proto.Uint32(islandOrderTomorrow)
					slot.SubmitTime = proto.Uint32(uint32(submit.Unix()))
					state.setOrderSlot(slot)
				}
			}
			return tx.saveIsland(state)
		})
	}
	replace := func() uint32 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleIslandOrderReplace(client, &protobuf.CS_21403{SlotId: proto.Uint32(slotID)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21404](t, client, 21404).GetResult()
	}
	set(serverNow().Add(time.Hour))
	if slotID == 0 {
		t.Fatal("a new island without common orders")
	}
	if replace() == 0 {
		t.Error("an order of tomorrow is replaced today")
	}
	set(serverNow().Add(-time.Minute))
	state, err := readIsland(context.Background(), game.DB.Queries, commander)
	if err != nil {
		t.Fatal(err)
	}
	if state.orderTomorrow(state.orderSlot(slotID), serverNow()) {
		t.Error("the next day, the order still counts as tomorrow's")
	}
	if got := replace(); got != 0 {
		t.Errorf("the next day, the order can't be replaced: result %d", got)
	}
}
