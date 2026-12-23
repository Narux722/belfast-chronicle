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
		if got := worth(100); got > orderWorth(40) || got < orderWorth(40)*93/100 {
			t.Errorf("a level 100 request asks for up to %d, a level 40 one for %d", got, orderWorth(40))
		}
		if value := state.shipOrderValue(); value != 6*orderWorth(40) {
			t.Errorf("a transport job at level 100 is worth %d, want %d", value, 6*orderWorth(40))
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
// has no difficulty and asks for what a standard one does.
func TestEngine_Island_RequestDifficulty(t *testing.T) {
	for _, c := range []struct {
		level, tendency uint32
		urgent          bool
		want            uint32
	}{
		{1, islandTendencyCommon, false, 100}, {1, islandTendencyEasy, false, 80}, {1, islandTendencyHard, false, 150},
		{19, islandTendencyCommon, false, 200}, {20, islandTendencyCommon, false, 400}, {30, islandTendencyCommon, false, 800},
		{40, islandTendencyCommon, false, 800}, {40, islandTendencyEasy, false, 640}, {40, islandTendencyHard, false, 1200},
		{40, islandTendencyHard, true, 800},
	} {
		if got := orderAskValue(c.level, c.tendency, c.urgent); got != c.want {
			t.Errorf("level %d, difficulty %d, urgent %t: asks for %d, want %d", c.level, c.tendency, c.urgent, got, c.want)
		}
	}
}

// TestEngine_Island_TransportWorth: a transport job is worth what the recordings of
// the official game show at each level, it sails that many seconds and pays a
// quarter of it as it is loaded; no request nor job goes past its worth, and they
// ask for one, two and three kinds of items.
func TestEngine_Island_TransportWorth(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		worth := func(items []*protobuf.PB_ISLAND_ITEM) uint32 {
			value := uint32(0)
			for _, item := range items {
				value += islandOrderItems[item.GetId()].OrderPrice * item.GetNum()
			}
			return value
		}
		for level, want := range map[uint32]uint32{4: 400, 8: 400, 19: 1200, 39: 4800, 45: 4800} {
			state.public().Level = proto.Uint32(level)
			kinds := map[int]int{}
			for range 400 {
				cost, reward := state.newShipGoods()
				kinds[len(cost)]++
				for _, goods := range [][]*protobuf.PB_ISLAND_ITEM{cost, reward} {
					if got := worth(goods); got > want || got < want*9/10 {
						t.Fatalf("level %d: a job of %d, want up to %d: %v", level, got, want, goods)
					}
				}
				if got := state.shipLoadTime(cost); got != worth(cost) {
					t.Fatalf("level %d: a job of %d sails %d s", level, worth(cost), got)
				}
			}
			if len(kinds) != 3 {
				t.Errorf("level %d: jobs of %v kinds of items", level, kinds)
			}
		}
		return nil
	})
	for range 200 {
		for kinds := 1; kinds <= 3; kinds++ {
			sum := uint32(0)
			for _, share := range orderShares(kinds) {
				if share < 20 {
					t.Fatalf("a share of %d%% among %d", share, kinds)
				}
				sum += share
			}
			if sum != 100 {
				t.Fatalf("shares of %d%% among %d", sum, kinds)
			}
		}
	}
}

// TestEngine_Island_RequestsUnderWay: a request, an offer and the transport jobs
// asked for before their worth changed end as they were: what they ask for, how
// long they take and what they bring.
func TestEngine_Island_RequestsUnderWay(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	const at, sailing = 301, 302
	items := func(id, num uint32) []*protobuf.PB_ISLAND_ITEM {
		return []*protobuf.PB_ISLAND_ITEM{{Id: proto.Uint32(id), Num: proto.Uint32(num)}}
	}
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		state.public().Level = proto.Uint32(40)
		state.addIslandItem(2601, 99)
		state.addIslandItem(2800, 99)
		orders := state.orders()
		request := state.orderSlot(101)
		request.Cost, request.OrderLv, request.SubmitTime = items(2601, 11), proto.Uint32(40), proto.Uint32(uint32(now.Unix())-60)
		load := func(state uint32) []*protobuf.PB_ISLAND_ORDER_SHIP_LOAD {
			return []*protobuf.PB_ISLAND_ORDER_SHIP_LOAD{{Id: proto.Uint32(2800), Num: proto.Uint32(50), State: proto.Uint32(state)}}
		}
		orders.ShipSlotList = []*protobuf.PB_ISLAND_ORDER_SHIP_SLOT{
			{Id: proto.Uint32(at), State: proto.Uint32(islandShipSlotWaiting), GetTime: proto.Uint32(0), Cost: load(0), Reward: items(2601, 10), LoadTime: proto.Uint32(1800), FinishNum: proto.Uint32(0), AutoTime: proto.Uint32(0)},
			{Id: proto.Uint32(sailing), State: proto.Uint32(islandShipSlotSubmited), GetTime: proto.Uint32(uint32(now.Unix()) - 5), Cost: load(islandShipLoaded), Reward: items(2601, 7), LoadTime: proto.Uint32(1800), FinishNum: proto.Uint32(0), AutoTime: proto.Uint32(0)},
		}
		return nil
	})
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		if cost := state.orderSlot(101).Cost; len(cost) != 1 || cost[0].GetId() != 2601 || cost[0].GetNum() != 11 {
			t.Errorf("the request asks for %v now", cost)
		}
		if slot := state.shipSlot(at); len(slot.Cost) != 1 || slot.Cost[0].GetNum() != 50 || slot.GetLoadTime() != 1800 {
			t.Errorf("the job waiting is %v now", slot)
		}
		return nil
	})
	client := fakeClient(commander)
	if err := game.handleIslandShipOrderLoad(client, &protobuf.CS_21416{ShipSlotId: proto.Uint32(at), ItemId: []uint32{2800}}); err != nil {
		t.Fatal(err)
	}
	loaded := firstOne[*protobuf.SC_21417](t, client, 21417)
	if funds := uint32(50 * 12 * 25 / 100); loaded.GetResult() != 0 || len(loaded.DropList) != 1 || loaded.DropList[0].GetNumber() != funds {
		t.Errorf("loading it: %v, want %d funds", loaded, funds)
	}
	if sails := loaded.GetGetTime() - uint32(now.Unix()); sails < 1800 || sails > 1810 {
		t.Errorf("it sails %d s, want 1800", sails)
	}
	client = fakeClient(commander)
	if err := game.handleIslandShipOrderOp(client, &protobuf.CS_21408{ShipSlotId: proto.Uint32(sailing), Type: proto.Uint32(islandShipOpGetAward)}); err != nil {
		t.Fatal(err)
	}
	back := firstOne[*protobuf.SC_21409](t, client, 21409)
	if back.GetResult() != 0 || len(back.DropList) != 1 || back.DropList[0].GetId() != 2601 || back.DropList[0].GetNumber() != 7 {
		t.Errorf("the job at sea brings %v, want 7 of 2601", back)
	}
}
