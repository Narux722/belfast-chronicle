//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_FireSale_RewardsOfItsYear: the pages of 2022 and 2023 (r07 and r10)
// give the rewards of their event, which the client's table changed later, and take
// their year's lucky bag. The third of 2023 brings the coupon its other page spends.
func TestLocal_FireSale_RewardsOfItsYear(t *testing.T) {
	for page, want := range map[uint32]struct {
		bag     uint32
		rewards [][]uint32
	}{
		30853: {139, [][]uint32{{5, 238, 1}, {2, 54018, 5}, {2, 20001, 10}, {2, 20013, 2}, {2, 16004, 2}, {2, 15006, 1}}},
		5081:  {145, [][]uint32{{2, 42050, 10}, {2, 54018, 5}, {2, 58992, 1}, {2, 20013, 2}, {2, 16004, 2}, {2, 15006, 1}}},
	} {
		if rewards := eventPages().pts[page].DropClient; !slices.EqualFunc(rewards, want.rewards, slices.Equal) {
			t.Errorf("page %d gives %v, want %v", page, rewards, want.rewards)
		}
		if bags := outfitBags(activityConfigs[page]); len(bags) != 1 || bags[want.bag] != 1 {
			t.Errorf("page %d takes the bags %v, want %d", page, bags, want.bag)
		}
	}

	const page, coupons, coupon = 5081, 5080, 59502
	config := openTestActivity(t, page, activityTypePTBuff)
	openTestActivity(t, coupons, activityTypeSkinCoupon)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.addOutfits(config, 3); return err })
	r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(3)})
	given := map[uint32]uint32{}
	for _, drop := range r.GetAwardList() {
		given[drop.GetId()] += drop.GetNumber()
	}
	if r.GetResult() != 0 || given[coupon] != 1 || given[20001] != 10 {
		t.Errorf("the third reward answers %d with %v", r.GetResult(), r.GetAwardList())
	}
	if left := loginInfo(t, game, c.ID, coupons).GetData1(); left != 1 {
		t.Errorf("the coupons' page has %d", left)
	}
}

// TestLocal_FireSale_BagsBoughtBefore: the bags bought when the page of 2024
// counted none are added at the login, once, with the ones it did count left out.
func TestLocal_FireSale_BagsBoughtBefore(t *testing.T) {
	const page = 5653
	openTestActivity(t, page, activityTypePTBuff)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	bought := func(bag, n uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: c.ID, ActivityID: shopSchemeActivity, ListKey: payCountAll, ItemKey: bag, Value: n})
		})
	}
	login := func(want uint32) {
		t.Helper()
		if err := game.localOnLogin(t.Context(), c.ID, nil, true); err != nil {
			t.Fatal(err)
		}
		if n := loginInfo(t, game, c.ID, page).GetData1(); n != want {
			t.Errorf("%d outfits at the login, want %d", n, want)
		}
	}
	login(0)
	bought(153, 2)
	bought(154, 1)
	bought(145, 1) // another year's
	login(3)
	login(3)
	bought(153, 1)
	inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.CountCouponPack(153); return err })
	login(4)
}
