package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_ShopsOfSeeds (a logcat report): the island's shops page
// asks for each shop on its date (IslandShopAgency:GetNewOrOverdueShopIds)
// and the seed shops of Sweetscent Orchard and Newsprout Nursery (10112 and
// 10113) were refused because they ask for skills 404 and 405, which nothing
// gave; their places are open from the start. Now the island has the shop
// skills (type 4) from the start and the three seed shops open.
func TestEngine_Island_ShopsOfSeeds(t *testing.T) {
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	tx := newTx(context.Background(), game.DB.Queries, com.ID)
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{10111, 10112, 10113} {
		if !state.islandShopOpen(id, time.Now()) {
			t.Errorf("seed shop %d does not open", id)
		}
	}
}

// TestEngine_Island_RestaurantWithBuffs (an audit of buffs): a dish's price
// adds the assistants' sale price buffs (Sales Boost: +5 % in the
// restaurants it lists), as the game in its estimate; expired or in another
// restaurant, nothing.
func TestEngine_Island_RestaurantWithBuffs(t *testing.T) {
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	tx := newTx(context.Background(), game.DB.Queries, com.ID)
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	assistant := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(1), BuffList: []*protobuf.PB_ISLAND_BUFF{{Id: proto.Uint32(5), StartTime: proto.Uint32(uint32(now.Unix()))}}}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{assistant}, 601, now); got != 5 {
		t.Errorf("restaurant 601 with Sales Boost: %v %%, expected 5", got)
	}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{assistant}, 999, now); got != 0 {
		t.Errorf("another restaurant: %v", got)
	}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{assistant}, 601, now.Add(9*time.Hour)); got != 0 {
		t.Errorf("Sales Boost expired: %v", got)
	}
}
