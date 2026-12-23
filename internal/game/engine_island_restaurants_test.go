package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The Golden Koi Restaurant and the Polar Bear Teahouse, with a dish of each
// (island_manage_restaurant), and a character to work there.
const (
	testRestaurant, testRestaurantDish = 601, 3013
	testTeahouse, testTeahouseDish     = 602, 3017
	testAssistant                      = 10205
)

// withRestaurants opens the two restaurants of a new island at a rank, with
// their dishes in the warehouse and a character with 10 of energy who stopped
// working ten recoveries ago.
func withRestaurants(t *testing.T, tx *Tx, rank uint32, now time.Time) *islandState {
	t.Helper()
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	public := state.public()
	public.AbilityList = append(public.AbilityList, 17003, 17004)
	public.Tech.FinishList = append(public.Tech.FinishList, islandTechEvents)
	if _, err := state.restaurantsUpdate(&islandOrderExtra{}, now, false); err != nil {
		t.Fatal(err)
	}
	for _, trade := range public.TradeSys.TradeList {
		trade.Lv = proto.Uint32(rank)
	}
	public.TradeSys.TodayTrade = proto.Uint32(0)
	ship := newIslandShip(testAssistant, islandShipConfigs[testAssistant], now)
	setShipEnergy(ship, 10, uint32(now.Unix())-10*productionCharas[testAssistant].PowerRecover)
	public.ShipSys.ShipList = append(public.ShipSys.ShipList, ship)
	state.addIslandItem(testRestaurantDish, 99)
	state.addIslandItem(testTeahouseDish, 99)
	return state
}

// TestEngine_Island_RestaurantStaff: opening a restaurant tells the energy its
// assistant has now and keeps her there until it closes, as the client does with
// the reply; the Workerjuu can take a post, which the client gives him when no
// character is free.
func TestEngine_Island_RestaurantStaff(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	energy := uint32(0)
	inTx(t, game, commander, func(tx *Tx) error {
		energy = shipEnergy(withRestaurants(t, tx, 1, now).islandShip(testAssistant), uint32(now.Unix()))
		return nil
	})
	if energy < 20 {
		t.Fatalf("she has %d of energy after ten recoveries", energy)
	}
	open := func(restaurant, dish, ship uint32) *protobuf.SC_21419 {
		client := fakeClient(commander)
		if err := game.handleIslandRestaurantOpen(client, &protobuf.CS_21418{
			TradeId:  proto.Uint32(restaurant),
			PostList: []*protobuf.PB_TRADE_POST{{PostId: proto.Uint32(islandRestaurants[restaurant].AssistantSlot[0]), ShipId: proto.Uint32(ship)}},
			FoodList: []*protobuf.PB_TRADE_FOOD{{FoodId: proto.Uint32(dish), Num: proto.Uint32(5)}},
			Presell: &protobuf.PB_TRADE_PRESELL{
				TradeId: proto.Uint32(restaurant), SellNumMin: proto.Uint32(0), SellNumMax: proto.Uint32(0),
				SellMoneyMin: proto.Uint32(0), SellMoneyMax: proto.Uint32(0),
			},
		}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21419](t, client, 21419)
	}
	reply := open(testRestaurant, testRestaurantDish, testAssistant)
	if reply.GetResult() != 0 || len(reply.GetShipPower()) != 1 || reply.GetShipPower()[0].GetPower() < energy || reply.GetShipPower()[0].GetPower() > energy+1 {
		t.Fatalf("opened: result %d, energy %v, want %d", reply.GetResult(), reply.GetShipPower(), energy)
	}
	end := reply.GetTradeData().GetEndTime()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		ship := state.islandShip(testAssistant)
		if !shipBusy(ship, end-1) || shipBusy(ship, end) || ship.GetWorkPlace().GetType() != 3 || ship.GetWorkPlace().GetPlace() != testRestaurant {
			t.Errorf("until %d she is at %v, back at %d", end, ship.GetWorkPlace(), ship.GetRecoverTime())
		}
		if got := shipEnergy(ship, end-1); got != reply.GetShipPower()[0].GetPower() {
			t.Errorf("at work she has %d of energy, the client %d", got, reply.GetShipPower()[0].GetPower())
		}
		return nil
	})
	if got := open(testTeahouse, testTeahouseDish, testAssistant).GetResult(); got == 0 {
		t.Error("she took a post in two restaurants at once")
	}
	if reply := open(testTeahouse, testTeahouseDish, islandNpcShipID); reply.GetResult() != 0 || len(reply.GetShipPower()) != 0 {
		t.Errorf("with the Workerjuu: result %d, energy %v", reply.GetResult(), reply.GetShipPower())
	}
}

// TestEngine_Island_RestaurantSales: how much of a dish sells is the client's
// count (IslandRestaurantPage:CaclBaseSaleCnt), worked out by hand here, give or
// take the rank's random_range, one at least and the stock at most.
func TestEngine_Island_RestaurantSales(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, commander, func(tx *Tx) error {
		state := withRestaurants(t, tx, 1, serverNow())
		trade := state.restaurant(testRestaurant)
		// SSS in Business (5) and Cooking (4), the dish's second attribute
		best := proto.Clone(state.islandShip(testAssistant)).(*protobuf.PB_ISLAND_SHIP)
		best.ExtraAttrList = []*protobuf.PB_SHIP_ATTR{{Id: proto.Uint32(5), Value: proto.Uint32(600)}, {Id: proto.Uint32(4), Value: proto.Uint32(600)}}
		both, worker := []*protobuf.PB_ISLAND_SHIP{best, best}, []*protobuf.PB_ISLAND_SHIP{state.workingShip(islandNpcShipID)}
		for _, c := range []struct {
			what             string
			rank, event      uint32
			staff            []*protobuf.PB_ISLAND_SHIP
			stock, low, high uint32
		}{
			{"diamond", 4, 0, both, 99, 12, 15},              // 2.4 x (0.6 + 2) x (2.4 + 2 x 0.35) x 1.15 / 1.6 = 13.9
			{"diamond, the event's", 4, 3, both, 99, 14, 17}, // (2.4 + 0.3) x ... = 15.6
			{"diamond, few", 4, 0, both, 5, 5, 5},
			{"bronze, the Workerjuu", 1, 0, worker, 6, 1, 2}, // 2.4 x (0.6 + 0.05) x (2.4 + 0.05 x 0.35) x 0.9 / 1.6 = 2.1
			{"bronze, alone", 1, 0, nil, 6, 1, 1},            // 2.4 x 0.6 x 2.4 x 0.9 / 1.6 = 1.9
		} {
			trade.Lv = proto.Uint32(c.rank)
			trades := state.public().TradeSys
			trades.TodayTrade, trades.TodayEvent, trades.Effect = proto.Uint32(0), proto.Uint32(c.event), nil
			if c.event != 0 {
				trades.TodayTrade = proto.Uint32(testRestaurant)
				trades.Effect = []*protobuf.PB_EVENT_EFFECT{{FoodId: proto.Uint32(testRestaurantDish), AddPer: proto.Uint32(30)}}
			}
			low, high := ^uint32(0), uint32(0)
			for range 400 {
				sold := state.dishSold(trade, c.staff, testRestaurantDish, c.stock)
				low, high = min(low, sold), max(high, sold)
			}
			if low != c.low || high != c.high {
				t.Errorf("%s: sells %d to %d, want %d to %d", c.what, low, high, c.low, c.high)
			}
		}
		return nil
	})
}

// TestEngine_Island_RestaurantEvents: the day's event raises prices by the rank
// of its restaurant (BWIKI): 10% at bronze, up to 20% at silver, up to 30% above.
func TestEngine_Island_RestaurantEvents(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state := withRestaurants(t, tx, 1, now)
		for rank, want := range [][]uint32{1: {10}, 2: {10, 20}, 3: {10, 20, 30}, 4: {10, 20, 30}} {
			if rank == 0 {
				continue
			}
			for _, trade := range state.public().TradeSys.TradeList {
				trade.Lv = proto.Uint32(uint32(rank))
			}
			raises := map[uint32]bool{}
			for range 200 {
				if _, err := state.restaurantsUpdate(&islandOrderExtra{}, now, true); err != nil {
					return err
				}
				for _, effect := range state.public().TradeSys.Effect {
					raises[effect.GetAddPer()] = true
				}
			}
			if got := sortedKeys(raises); !slices.Equal(got, want) {
				t.Errorf("rank %d: events of %v%%, want %v", rank, got, want)
			}
		}
		return nil
	})
}

// TestEngine_Island_RestaurantRankPost: a restaurant that reaches gold gets its
// second assistant post with the sales that took it there, and one that was gold
// before gets it when the island is read.
func TestEngine_Island_RestaurantRankPost(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state := withRestaurants(t, tx, 2, now)
		trade := state.restaurant(testRestaurant)
		if len(trade.PostList) != 1 {
			t.Fatalf("%d posts at silver", len(trade.PostList))
		}
		trade.TotalSell = proto.Uint32(99000)
		trade.EndTime = proto.Uint32(uint32(now.Unix()) - 10)
		trade.SellList = []*protobuf.PB_TRADE_SELL_FOOD{{FoodId: proto.Uint32(testRestaurantDish), Num: proto.Uint32(5), SellMoney: proto.Uint32(2000)}}
		return nil
	})
	client := fakeClient(commander)
	if err := game.handleIslandRestaurantClose(client, &protobuf.CS_21420{TradeId: proto.Uint32(testRestaurant)}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_21421](t, client, 21421)
	if !slices.ContainsFunc(reply.DropList, func(drop *protobuf.DROPINFO) bool {
		return drop.GetType() == dropTypeIslandAbility && drop.GetId() == 18006
	}) {
		t.Errorf("the reply gives %v, without the post", reply.DropList)
	}
	posts := func(after string) {
		t.Helper()
		inTx(t, game, commander, func(tx *Tx) error {
			state, err := tx.ownIslandOrders(now)
			if err != nil {
				return err
			}
			trade := state.restaurant(testRestaurant)
			if trade.GetLv() != 3 || len(trade.PostList) != 2 {
				t.Errorf("%s: rank %d with %d posts", after, trade.GetLv(), len(trade.PostList))
			}
			// as an island that got there before the post was given
			trade.PostList = trade.PostList[:1]
			state.public().AbilityList = slices.DeleteFunc(state.public().AbilityList, func(id uint32) bool { return id == 18006 })
			return nil
		})
	}
	posts("with the sales")
	posts("an island of before")
}
