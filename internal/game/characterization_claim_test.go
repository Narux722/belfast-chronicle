//go:build !core

package game

// handleCharge through each path (charge.go, the shop by rotation and the
// free packs). The answer is never 0; here what each path delivers and
// what it counts is pinned down.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// withShop leaves the shop by rotation at st (nil: off) during the test,
// without another process: shopScheme is a variable.
func withShop(t *testing.T, st *shopSchemeState) {
	t.Helper()
	before := shopScheme
	shopScheme = func() *shopSchemeState { return st }
	t.Cleanup(func() { shopScheme = before })
}

// shopIn builds the shop by rotation of the real configuration for now.
func shopIn(t *testing.T, now time.Time) *shopSchemeState {
	t.Helper()
	raw, err := gamedata.ServerFile("shop_scheme.json")
	if err != nil || raw == nil {
		t.Fatalf("shop_scheme.json: %v", err)
	}
	var config shopSchemeConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	st, err := buildShopScheme(config, now)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// accountsShop are the purchases counted by the shop by rotation (all of them).
func accountsShop(t *testing.T, game *Game, commanderID uint32) map[uint32]uint32 {
	t.Helper()
	m, err := game.DB.ActivityKeyList(context.Background(), commanderID, shopSchemeActivity, payCountAll)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// buy sends CS_11501 and returns the result and the SC sent.
func buy(t *testing.T, game *Game, commanderID, id uint32) (uint32, []sentOne) {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11502](t, client, 11502).GetResult(), sentPackets(t, client)
}

func find[M any](list []sentOne, id int) (M, bool) {
	for _, e := range list {
		if e.ID == id {
			return e.Msg.(M), true
		}
	}
	var zero M
	return zero, false
}

func TestCharacterization_Claim_ShopFreePack(t *testing.T) {
	st := shopIn(t, dayShop)
	withShop(t, st)
	var withContents, withoutContents, limitOne uint32
	for _, id := range st.pay {
		_, ok := openFreePack(id)
		switch {
		case ok && contentsFixed(id) && withContents == 0:
			withContents = id
		case !ok && withoutContents == 0:
			withoutContents = id
		}
		if r := st.rows[id]; ok && r.LimitType == 2 && r.LimitArg == 1 && limitOne == 0 {
			limitOne = id
		}
	}
	t.Logf("shop of %s: %d free paid packs, %d with gems, %d oil exchanges, %d cards", dayShop.Format(time.DateOnly), len(st.pay), len(st.gift), len(st.gemOil), len(st.monthCard))
	t.Run("with_content", func(t *testing.T) {
		if withContents == 0 {
			t.Fatal("no free pack with contents")
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		before := mailbox(t, game, c.ID)
		r, sc := buy(t, game, c.ID, withContents)
		if r != 5002 {
			t.Fatalf("result %d", r)
		}
		notice, ok := find[*protobuf.SC_11503](sc, 11503)
		if !ok || notice.GetShopId() != withContents || notice.GetGem() != 0 || notice.GetGemFree() != 0 {
			t.Fatalf("SC_11503 %v", notice)
		}
		if _, ok := find[*protobuf.SC_11004](sc, 11004); ok {
			t.Fatal("a free pack does not send SC_11004")
		}
		if d := mailbox(t, game, c.ID) - before; d != 1 {
			t.Fatalf("%d new mails", d)
		}
		if n := accountsShop(t, game, c.ID)[withContents]; n != 1 {
			t.Fatalf("counted %d times", n)
		}
	})
	t.Run("without_content", func(t *testing.T) {
		if withoutContents == 0 {
			// none: every pay_data_display one has contents. A row with nothing to
			// deliver, put among the free ones
			withoutContents = 999999
			dup := *st
			dup.rows = map[uint32]payRow{withoutContents: {Name: "test without contents"}}
			for k, v := range st.rows {
				dup.rows[k] = v
			}
			dup.pay = append(append([]uint32{}, st.pay...), withoutContents)
			withShop(t, &dup)
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		before := mailbox(t, game, c.ID)
		r, sc := buy(t, game, c.ID, withoutContents)
		if _, ok := find[*protobuf.SC_11503](sc, 11503); r != 5002 || ok {
			t.Fatalf("result %d, SC %v", r, sc) // nothing is sold: the client isn't told of a purchase
		}
		if mailbox(t, game, c.ID) != before {
			t.Fatal("without contents there is no mail")
		}
		if n := accountsShop(t, game, c.ID)[withoutContents]; n != 0 {
			t.Fatalf("counted %d times", n)
		}
	})
	t.Run("limit", func(t *testing.T) {
		if limitOne == 0 {
			t.Fatal("no free pack with limit 1")
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if r, _ := buy(t, game, c.ID, limitOne); r != 5002 {
			t.Fatalf("first purchase: result %d", r)
		}
		before := mailbox(t, game, c.ID)
		r, sc := buy(t, game, c.ID, limitOne)
		if r != chargeLimitReached {
			t.Fatalf("second purchase: result %d, expected %d", r, chargeLimitReached)
		}
		if _, ok := find[*protobuf.SC_11503](sc, 11503); ok || mailbox(t, game, c.ID) != before {
			t.Fatal("with the limit nothing is delivered")
		}
		if n := accountsShop(t, game, c.ID)[limitOne]; n != 1 {
			t.Fatalf("counted %d times", n)
		}
	})
}

func TestCharacterization_Claim_GemsByOil(t *testing.T) {
	st := shopIn(t, dayShop)
	withShop(t, st)
	var id, price uint32
	for k, p := range st.gemOil {
		if r := st.rows[k]; r.LimitArg == 0 || r.LimitArg >= 2 {
			if id == 0 || k < id {
				id, price = k, p
			}
		}
	}
	if id == 0 {
		t.Fatal("no gems-for-oil exchange that can be bought twice")
	}
	row := st.rows[id]
	t.Logf("exchange %d (%s): %d oil, gem %d extra %d first_pay_double %d, limit %d/%d", id, row.Name, price, row.Gem, row.ExtraGem, row.FirstPayDouble, row.LimitType, row.LimitArg)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceOil, 3*price) })
	gems := func(first bool) uint32 {
		if row.FirstPayDouble != 0 && first {
			return row.Gem * 2
		}
		return row.Gem + row.ExtraGem
	}
	for i, first := range []bool{true, false} {
		before := resources(t, game, c.ID)
		r, sc := buy(t, game, c.ID, id)
		after := resources(t, game, c.ID)
		if r != 5002 {
			t.Fatalf("purchase %d: result %d", i+1, r)
		}
		if d := before[ResourceOil] - after[ResourceOil]; d != price {
			t.Errorf("purchase %d: spent %d oil, the price is %d", i+1, d, price)
		}
		if d := after[ResourceGem] - before[ResourceGem]; d != gems(first) {
			t.Errorf("purchase %d: %d gems, expected %d", i+1, d, gems(first))
		}
		notice, ok := find[*protobuf.SC_11503](sc, 11503)
		if !ok || notice.GetGem() != gems(first) {
			t.Errorf("purchase %d: SC_11503 %v", i+1, notice)
		}
		if _, ok := find[*protobuf.SC_11004](sc, 11004); !ok {
			t.Errorf("purchase %d: SC_11004 missing", i+1)
		}
	}
	t.Run("without_oil", func(t *testing.T) {
		g := newGame(t)
		c := newTestCommander(t, g.DB, dayShop)
		inTx(t, g, c.ID, func(tx *Tx) error {
			return tx.SpendResource(ResourceOil, resources(t, g, c.ID)[ResourceOil])
		})
		before := resources(t, g, c.ID)
		r, sc := buy(t, g, c.ID, id)
		if r != chargeNoOil {
			t.Fatalf("result %d, expected %d", r, chargeNoOil)
		}
		if _, ok := find[*protobuf.SC_11503](sc, 11503); ok {
			t.Fatal("without oil there is no SC_11503")
		}
		if after := resources(t, g, c.ID); after[ResourceGem] != before[ResourceGem] {
			t.Fatal("without oil there are no gems")
		}
		if n := accountsShop(t, g, c.ID)[id]; n != 0 {
			t.Fatalf("counted %d times", n)
		}
	})
}

func TestCharacterization_Claim_MonthlyCard(t *testing.T) {
	st := shopIn(t, dayShop)
	withShop(t, st)
	if len(st.monthCard) == 0 {
		t.Skip("the real configuration gives no monthly cards")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	r, sc := buy(t, game, c.ID, st.monthCard[0])
	if _, ok := find[*protobuf.SC_11503](sc, 11503); r != 5002 || !ok {
		t.Fatalf("result %d, SC %v", r, sc)
	}
}

// Without the shop by rotation: the known paid pack is sent by mail (without
// SC_11503); an unknown one, or with the free packs off, nothing.
func TestCharacterization_Claim_WithoutShop(t *testing.T) {
	withShop(t, nil)
	var known uint32
	for _, id := range idsOfPayment(t) {
		if _, ok := openFreePack(id); ok && contentsFixed(id) && !payPacks[id].CruisePass && payPacks[id].Service != payServiceMonthCard { // the Trade License also sends the day's package (monthcard.go)
			known = id
			break
		}
	}
	if known == 0 {
		t.Fatal("no free pack with contents")
	}
	tc := func(t *testing.T, id uint32, mails int64) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		before := mailbox(t, game, c.ID)
		r, sc := buy(t, game, c.ID, id)
		if r != 5002 {
			t.Fatalf("result %d", r)
		}
		if _, ok := find[*protobuf.SC_11503](sc, 11503); ok {
			t.Fatal("without the shop by rotation there is no SC_11503")
		}
		if d := mailbox(t, game, c.ID) - before; d != mails {
			t.Fatalf("%d new mails, expected %d", d, mails)
		}
		if len(accountsShop(t, game, c.ID)) != 0 {
			t.Fatal("without the shop by rotation it is not counted")
		}
	}
	t.Run("known_pack", func(t *testing.T) { tc(t, known, 1) })
	t.Run("unknown", func(t *testing.T) { tc(t, 999999, 0) })
	t.Run("free_packs_off", func(t *testing.T) {
		if err := withConfig(t, "free_packs.json", text(`{"enabled": false}`), loadFreePacks); err != nil {
			t.Fatal(err)
		}
		tc(t, known, 0)
	})
}
