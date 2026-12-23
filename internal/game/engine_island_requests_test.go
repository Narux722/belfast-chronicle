package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_RequestWaits: the wait of each rejected request of the
// day, as BWIKI lists it from the 1st to the 14th: 10 minutes the first five,
// 10 more each, 100 at most. The next day starts over, and a delivered one is
// followed at once.
func TestEngine_Island_RequestWaits(t *testing.T) {
	want := []uint32{10, 10, 10, 10, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 100, 100}
	for i, minutes := range want {
		if got := orderReplaceMinutes(uint32(i + 1)); got != minutes {
			t.Errorf("rejection %d: %d minutes, want %d", i+1, got, minutes)
		}
	}
	if got := orderDeliveredWait(); got != 0 {
		t.Errorf("after a delivery: %v, want none", got)
	}
	short := timerExt
	t.Cleanup(func() { timerExt = short })
	timerExt = func(_ string, seconds int64) int64 { return seconds }
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		for i, minutes := range want[:7] {
			wait, err := state.orderReplaceWait()
			if err != nil {
				return err
			}
			if wait != time.Duration(minutes)*time.Minute {
				t.Errorf("rejection %d of the day: %v, want %d minutes", i+1, wait, minutes)
			}
		}
		if _, err := tx.ownIslandOrders(nextDay(now).Add(time.Hour)); err != nil {
			return err
		}
		if wait, err := state.orderReplaceWait(); err != nil || wait != 10*time.Minute {
			t.Errorf("the first rejection of the next day: %v, %v", wait, err)
		}
		return nil
	})
}

// TestEngine_Island_RequestsFrom41: from level 41 on a request asks for what a
// level 40 one does and pays its own level's.
func TestEngine_Island_RequestsFrom41(t *testing.T) {
	if orderAskLevel(39) != 39 || orderAskLevel(41) != 40 || orderAskLevel(100) != 40 {
		t.Fatalf("asked as level %d, %d and %d", orderAskLevel(39), orderAskLevel(41), orderAskLevel(100))
	}
	_, at40 := orderAward(40, islandTendencyCommon, false)
	_, at60 := orderAward(60, islandTendencyCommon, false)
	if at60 <= at40 {
		t.Fatalf("a level 60 request pays %d, a level 40 one %d", at60, at40)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		worth := func(level uint32) uint32 {
			state.public().Level = proto.Uint32(level)
			most := uint32(0)
			for range 200 {
				value := uint32(0)
				for _, item := range state.newCommonOrder(1, serverNow(), 0).Cost {
					value += islandOrderItems[item.GetId()].OrderPrice * item.GetNum()
				}
				most = max(most, value)
			}
			return most
		}
		// amounts are rounded to whole items, so what is asked goes a little
		// past what is paid
		if got, limit := worth(100), at40*3/2; got > limit {
			t.Errorf("a level 100 request asks for %d, a level 40 one pays %d", got, at40)
		}
		if value, level := state.shipOrderValue(); value != at40 || level != 40 {
			t.Errorf("a transport job at level 100 is worth %d of level %d, want %d of 40", value, level, at40)
		}
		return nil
	})
}

// TestEngine_Island_UrgentRequests: loading a transport job and playing on the
// island bring urgent requests too, up to the week's.
func TestEngine_Island_UrgentRequests(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	urgent := func(state *islandState) int {
		n := 0
		for _, slot := range state.orders().GetSlotList() {
			if slot.GetType() == islandOrderUrgent {
				n++
			}
		}
		return n
	}
	var ability uint32
	for _, id := range sortedKeys(islandOrderAbilities) {
		if config := islandOrderAbilities[id]; config.Type == islandAbilityOrderSlot && islandOrderSlots[config.Effect].Type == islandOrderListUrgent && ability == 0 {
			ability = id
		}
	}
	if ability == 0 {
		t.Fatal("no ability opens the urgent requests")
	}
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		state.public().AbilityList = append(state.public().AbilityList, ability)
		for _, from := range []int{urgentOrderDelivered, urgentOrderLoad} {
			tries := 0
			for ; urgent(state) == 0 && tries < 2000; tries++ {
				if err := state.maybeUrgentOrder(tx, now, from); err != nil {
					return err
				}
			}
			if urgent(state) != 1 {
				t.Fatalf("no urgent request in %d tries (%d)", tries, from)
			}
			state.orders().SlotList = slices.DeleteFunc(state.orders().SlotList, func(slot *protobuf.PB_ISLAND_ORDER_SLOT) bool { return slot.GetType() == islandOrderUrgent })
		}
		state.orders().TimeSlotNum = proto.Uint32(islandSetInt("order_special_limit_num"))
		for range 200 {
			if err := state.maybeUrgentOrder(tx, now, urgentOrderDelivered); err != nil {
				return err
			}
		}
		if n := urgent(state); n != 0 {
			t.Errorf("%d urgent requests past the week's", n)
		}
		state.orders().TimeSlotNum = proto.Uint32(0)
		return nil
	})

	every := time.Duration(islandSetInt("order_special_refresh_time")) * time.Second
	watch := &islandWatch{day: startOfDay(now).Unix(), tradeDay: islandTradeDay(now).Unix(), seasons: openGatherSeasons(now), urgent: now}
	brought := func() bool {
		t.Helper()
		client := fakeClient(commander)
		if err := game.islandWatchTick(client, watch, now); err != nil {
			t.Fatal(err)
		}
		for _, e := range sentPackets(t, client) {
			if msg, ok := e.Msg.(*protobuf.SC_21407); ok && msg.GetOrderInfo().GetType() == islandOrderUrgent {
				return true
			}
		}
		return false
	}
	for range 200 {
		if brought() {
			t.Fatal("an urgent request before its time")
		}
	}
	for tries := range 200 {
		watch.urgent = now.Add(-every)
		if brought() {
			break
		}
		if watch.urgent != now {
			t.Fatal("the time on the island doesn't start over")
		}
		if tries == 199 {
			t.Fatal("no urgent request in 200 turns of playing on the island")
		}
	}
}

// TestEngine_Island_RequestDifficulty: an easy request asks for 80% of what a
// standard one does and a challenge for 150%, whatever they pay; an urgent one
// has no difficulty.
func TestEngine_Island_RequestDifficulty(t *testing.T) {
	for _, c := range []struct {
		level, tendency uint32
		urgent          bool
		want            uint32
	}{
		{1, islandTendencyCommon, false, 150}, {1, islandTendencyEasy, false, 120}, {1, islandTendencyHard, false, 225},
		{40, islandTendencyCommon, false, 600}, {40, islandTendencyEasy, false, 480}, {40, islandTendencyHard, false, 900},
		{40, islandTendencyHard, true, 1200},
	} {
		if got := orderAskValue(c.level, c.tendency, c.urgent); got != c.want {
			t.Errorf("level %d, difficulty %d, urgent %t: asks for %d, want %d", c.level, c.tendency, c.urgent, got, c.want)
		}
	}
}
