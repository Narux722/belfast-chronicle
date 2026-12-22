package game

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

// TestEngine_Island_TipsAtLogin: the login brings the main screen the island's
// delegations and restaurants to collect or to start (SC_21536, whose only
// other source is the client leaving the island: Island:GetSystemTipInfos),
// and nothing for a commander without an island.
func TestEngine_Island_TipsAtLogin(t *testing.T) {
	official(t)
	game := newGame(t)
	now := serverNow()
	c := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	none, err := islandLoginTips(ctx, game.DB.Queries, c.ID, now)
	if err != nil || none.GetGetNum() != 0 || none.GetEmptyNum() != 0 || len(none.GetTimes) != 0 {
		t.Fatalf("without an island: %v, %v", none, err)
	}
	place, restaurant := productionTipPlaces[0], productionTipRestaurants[0]
	var slot uint32
	for _, id := range sortedKeys(productionSlots) {
		if productionSlots[id].Place == place && productionSlots[id].Type == productionSlotDelegation {
			slot = id
			break
		}
	}
	ended, closing := uint32(now.Unix())-60, uint32(now.Unix())+600
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		public := state.public()
		for _, id := range sortedKeys(productionAbilities) {
			if productionAbilities[id].Type == islandAbilityPostManage && !slices.Contains(public.AbilityList, id) {
				public.AbilityList = append(public.AbilityList, id)
			}
		}
		build := state.building(place)
		if build == nil {
			build = islandNewBuilding(place)
			public.BuildList = append(public.BuildList, build)
		}
		build.AppointList = []*protobuf.PB_ISLAND_APPOINT_AREA{{Id: proto.Uint32(slot)}}
		build.ShipAppointList = []*protobuf.PB_ISLAND_SHIP_APPOINT{{Id: proto.Uint32(slot), StartTime: proto.Uint32(ended - 30), CostTimeList: []uint32{10, 20}}}
		public.TradeSys.TradeList = []*protobuf.PB_ISLAND_TRADE{{Id: proto.Uint32(restaurant), EndTime: proto.Uint32(closing + 5), SpeedTime: proto.Uint32(5)}}
		protocol.FillRequired(state.island)
		return nil
	})
	tip, err := islandLoginTips(ctx, game.DB.Queries, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if tip.GetMangeFlag() != 1 || !slices.Contains(tip.GetTimes, ended) || !slices.Contains(tip.GetTimes, closing) {
		t.Fatalf("the main screen gets %v, want the delegation that ended at %d and the restaurant closing at %d", tip, ended, closing)
	}
}

// TestEngine_Island_RestaurantTips: a restaurant that can still open today
// counts its assistant posts as free, one with no openings left doesn't, and
// yesterday's openings are not today's.
func TestEngine_Island_RestaurantTips(t *testing.T) {
	official(t)
	game := newGame(t)
	now := serverNow()
	c := newTestCommander(t, game.DB, now)
	restaurant := productionTipRestaurants[0]
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		trades := state.public().TradeSys
		trades.TradeList = []*protobuf.PB_ISLAND_TRADE{{Id: proto.Uint32(restaurant), PostList: []*protobuf.PB_TRADE_POST{{PostId: proto.Uint32(1)}, {PostId: proto.Uint32(2)}}}}
		defer protocol.FillRequired(state.island) // it is saved after this
		opened := islandRestaurants[restaurant].OpeningNumber
		for _, look := range []struct {
			name       string
			today, day uint32
			want       uint32
		}{{"none opened", 0, 0, 2}, {"all opened", opened, 0, 0}, {"all opened yesterday", opened, 1, 2}} {
			trades.TodayNum = []*protobuf.PB_TRADE_NUM{{TradeId: proto.Uint32(restaurant), Num: proto.Uint32(look.today)}}
			tip := &protobuf.SC_21536{}
			if err := state.restaurantTips(tip, now.AddDate(0, 0, int(look.day))); err != nil {
				return err
			}
			if tip.GetEmptyNum() != look.want {
				t.Errorf("%s: %d free posts, want %d", look.name, tip.GetEmptyNum(), look.want)
			}
		}
		return nil
	})
}
