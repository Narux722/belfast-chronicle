//go:build !core

package game

// Shops every 10 minutes (shoprefresh.go and its hooks in shopping.go,
// shops.go, worldport.go, guildshop.go, monthshops.go and admin_life.go):
// when each shop expires, the purchases that expire with the shortened
// period, the oil and the General shop's manual refresh.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// nowShops is a fixed instant halfway through a 10-minute period.
var nowShops = time.Date(2026, 12, 1, 12, 3, 20, 0, gamedata.Zone())

// endOf is the end of the minutes period that contains now (the periods start
// at midnight, server time).
func endOf(now time.Time, minutes int) time.Time {
	local := now.In(gamedata.Zone())
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, gamedata.Zone())
	n := int(local.Sub(start) / (time.Duration(minutes) * time.Minute))
	return start.Add(time.Duration((n+1)*minutes) * time.Minute)
}

func TestCharacterization_ShopsRefresh_Periods(t *testing.T) {
	now := nowShops
	end10 := endOf(now, 10)
	start10 := end10.Add(-10 * time.Minute)
	t.Run("real_config", func(t *testing.T) {
		// 10 minutes, except packs and oil (off in the real config)
		if _, ok := shopPeriod(refreshPacks); ok {
			t.Fatal("packs shortened in the real config")
		}
		checks := map[string][2]time.Time{
			"street":          {streetRefreshAt(now), end10},
			"merit":           {meritRefreshAt(now), end10},
			"merit_start":    {meritPeriodStart(now), start10},
			"medal":           {medalShopRefreshAt(now), end10},
			"minigame":        {miniGameShopRefreshAt(now), end10},
			"minigame_start": {miniGameShopPeriodStart(now), start10},
			"guild":           {nextGuildShopRefresh(now), end10},
			"oil":             {oilResetAt(now), nextDay(now)},
		}
		for name, c := range checks {
			if !c[0].Equal(c[1]) {
				t.Errorf("%s: %v, expected %v", name, c[0], c[1])
			}
		}
		if got := monthKey(now); got != uint32(start10.Unix()) {
			t.Errorf("monthKey %d, expected the period's start %d", got, start10.Unix())
		}
		if a, b := worldPortRotation(now); !a.Equal(start10) || !b.Equal(end10) {
			t.Errorf("Siren ports %v - %v", a, b)
		}
		for _, g := range []uint32{groupDaily, groupWeekly, groupMonthly} {
			goods := shopGoods{shopConfig: shopConfig{GroupType: g}}
			if g == groupDaily && goods.groupResetAt(now) != nextDay(now).Unix() {
				t.Errorf("daily group: %d", goods.groupResetAt(now))
			}
		}
	})
	t.Run("by_shop", func(t *testing.T) {
		if err := withConfig(t, "shop_refresh.json", text(`{"enabled": true, "minutes": 10, "shops": {"guild": {"minutes": 60}, "street": {"enabled": false}, "packs": {"minutes": 30}}}`), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		if got := nextGuildShopRefresh(now); !got.Equal(endOf(now, 60)) {
			t.Errorf("guild every 60: %v", got)
		}
		if got := streetRefreshAt(now); !got.Equal(nextExerciseReset(now)) {
			t.Errorf("street off: %v", got)
		}
		if got := meritRefreshAt(now); !got.Equal(end10) {
			t.Errorf("merit: %v", got)
		}
		for _, g := range []uint32{groupDaily, groupWeekly, groupMonthly} {
			goods := shopGoods{shopConfig: shopConfig{GroupType: g}}
			if got := goods.groupResetAt(now); got != endOf(now, 30).Unix() {
				t.Errorf("group %d: %d, expected the end of 30 minutes", g, got)
			}
		}
		if got := (shopGoods{}).groupResetAt(now); got != 0 {
			t.Errorf("without a group: %d", got)
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "shop_refresh.json", withEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		checks := map[string][2]time.Time{
			"street":          {streetRefreshAt(now), nextExerciseReset(now)},
			"merit":           {meritRefreshAt(now), nextDay(now)},
			"merit_start":    {meritPeriodStart(now), startOfDay(now)},
			"medal":           {medalShopRefreshAt(now), nextMonth(now)},
			"minigame":        {miniGameShopRefreshAt(now), nextMonth(now)},
			"minigame_start": {miniGameShopPeriodStart(now), startOfMonth(now)},
			"oil":             {oilResetAt(now), nextDay(now)},
		}
		for name, c := range checks {
			if !c[0].Equal(c[1]) {
				t.Errorf("%s: %v, expected %v", name, c[0], c[1])
			}
		}
		local := now.In(gamedata.Zone())
		if got := monthKey(now); got != uint32(local.Year()*100+int(local.Month())) {
			t.Errorf("monthKey %d", got)
		}
		g := nextGuildShopRefresh(now)
		if !g.Equal(startOfDay(g)) || !g.After(now) || g.Sub(now) > 8*24*time.Hour || !slices.Contains(guildShopRefreshDays, serverWeekday(g)) {
			t.Errorf("guild: %v", g)
		}
		if a, b := worldPortRotation(now); b.Sub(a) != time.Duration(worldPortRotationDays)*24*time.Hour && !b.Equal(nextMonth(now)) {
			t.Errorf("Siren ports %v - %v", a, b)
		}
		for g, want := range map[uint32]int64{groupDaily: nextDay(now).Unix(), groupWeekly: periodStart(now, week).Add(week).Unix(), groupMonthly: nextMonth(now).Unix()} {
			if got := (shopGoods{shopConfig: shopConfig{GroupType: g}}).groupResetAt(now); got != want {
				t.Errorf("group %d: %d, expected %d", g, got, want)
			}
		}
	})
}

// firstGoodsOf is shop_template's first row of the genre.
func firstGoodsOf(t *testing.T, genre string, ok func(shopGoods) bool) uint32 {
	t.Helper()
	var ids []uint32
	for id, g := range shopTemplate {
		if g.Genre == genre && (ok == nil || ok(g)) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatalf("no row of %s", genre)
	}
	slices.Sort(ids)
	return ids[0]
}

// A purchase that lasts longer than the shortened period was made before
// shortening it: it no longer counts. With the feature off it counts until it expires.
func TestCharacterization_ShopsRefresh_PurchasesThatExpire(t *testing.T) {
	now := nowShops
	street := firstGoodsOf(t, genreShoppingStreet, nil)
	countRows := func(t *testing.T, expires time.Time, when time.Time) uint32 {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, now)
		if err := game.DB.AddShopPurchase(context.Background(), db.AddShopPurchaseParams{CommanderID: c.ID, ShopID: street, ExpiresAt: expires.Unix(), Count: 1}); err != nil {
			t.Fatal(err)
		}
		p, err := shopPurchases(context.Background(), game.DB.Queries, c.ID, when)
		if err != nil {
			t.Fatal(err)
		}
		return p[street]
	}
	official := nextExerciseReset(now)
	t.Run("on", func(t *testing.T) {
		if n := countRows(t, official, now); n != 0 {
			t.Errorf("the long-period purchase counts %d", n)
		}
		if n := countRows(t, streetRefreshAt(now), now); n != 1 {
			t.Errorf("the short-period purchase counts %d", n)
		}
		if n := countRows(t, streetRefreshAt(now), streetRefreshAt(now).Add(time.Second)); n != 0 {
			t.Errorf("expired counts %d", n)
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "shop_refresh.json", withEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		if n := countRows(t, official, now); n != 1 {
			t.Errorf("the official-period purchase counts %d", n)
		}
	})
}

// The General shop's manual refresh (CS_16001 of a shop_street_upgrade row):
// it is charged and the shop is sent again (SC_22102) after the answer, with
// one more refresh.
func TestCharacterization_ShopsRefresh_RefreshManual(t *testing.T) {
	id := firstGoodsOf(t, genreStreetUpgrade, func(g shopGoods) bool { return g.countAllows(0) })
	goods := shopTemplate[id]
	tc := func(t *testing.T) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, nowShops)
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(goods.ResourceType, 100000) })
		client := fakeClient(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_16002](t, client, 16002).GetResult(); r != 0 {
			t.Fatalf("result %d", r)
		}
		ids := idsSent(t, client)
		if ids[len(ids)-1] != 22102 {
			t.Fatalf("sent %v: SC_22102 missing at the end", ids)
		}
		if n := firstOne[*protobuf.SC_22102](t, client, 22102).GetStreet().GetFlashCount(); n != 1 {
			t.Fatalf("flash_count %d", n)
		}
	}
	t.Run("on", tc)
	// the manual refresh does not depend on the switch
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "shop_refresh.json", withEnabled(t, "shop_refresh.json", false), loadShopRefresh); err != nil {
			t.Fatal(err)
		}
		tc(t)
	})
}
