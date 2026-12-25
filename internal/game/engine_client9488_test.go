package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_BuySkinGift: the prize for owning outfits (51229, three of its
// seven) is given once, with enough of them owned for good; one that ends
// doesn't count, as in the client (ShipSkinProxy:hasNonLimitSkin).
func TestEngine_BuySkinGift(t *testing.T) {
	const activity = 51229
	config := openFrom(t, activity, activityTypeBuySkinGift, 1)
	gift, ok := readSkinGift(config.ConfigData)
	if !ok || gift.need < 1 || len(gift.skins) < gift.need {
		t.Fatalf("%s reads as %+v (%v)", config.ConfigData, gift, ok)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	own := func(id uint32, end int64) {
		t.Helper()
		if err := game.DB.SetSkin(context.Background(), db.SetSkinParams{CommanderID: c.ID, SkinID: id, EndTime: end}); err != nil {
			t.Fatal(err)
		}
	}
	take := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(activity), Cmd: proto.Uint32(1)})
	}
	for _, id := range gift.skins[:gift.need-1] {
		own(id, 0)
	}
	last := gift.skins[gift.need-1]
	own(last, time.Now().Add(24*time.Hour).Unix())
	if take().GetResult() == 0 {
		t.Errorf("given with %d of %d outfits and a rented one", gift.need-1, gift.need)
	}
	own(last, 0)
	if reply := take(); reply.GetResult() != 0 || !paysEntries(reply.GetAwardList(), gift.prize) {
		t.Errorf("with %d outfits: result %d, %v, expected %v", gift.need, reply.GetResult(), reply.GetAwardList(), gift.prize)
	}
	if take().GetResult() == 0 {
		t.Error("given twice")
	}
}

// TestEngine_ShrineOf2027: the seven wishes of the winter shrine of 2026-12
// (51707) end in its own card.
func TestEngine_ShrineOf2027(t *testing.T) {
	config := openFrom(t, 51707, activityTypeShrine, 7)
	items, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("item_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	if name := items[shrinePrizes[config.ID]].Name; name != "Wish-Fulfilling Card (2027)" {
		t.Errorf("its prize is %q", name)
	}
}
