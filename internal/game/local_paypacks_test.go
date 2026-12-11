//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_ShopScheme_PayPacksOff: with pay_packs false no real-money pack
// is sold (the pass's and keep_pay included) and the game sees every one it
// would show as ended; without the key they are sold as before.
func TestLocal_ShopScheme_PayPacksOff(t *testing.T) {
	base := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true, MoneyFree: true, PaidToAkashi: true}
	sold, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(sold.pay) == 0 {
		t.Fatal("without pay_packs no real-money pack is sold: the test has nothing to hide")
	}
	off := false
	base.PayPacks = &off
	base.KeepPay = []uint32{sold.pay[0]}
	state, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.pay) != 0 || len(state.rankPay) != 0 {
		t.Errorf("pay_packs false still sells %v", state.pay)
	}
	hidden := map[uint32]bool{}
	for _, id := range state.hidePay {
		hidden[id] = true
	}
	for _, id := range sold.pay {
		row := state.rows[id]
		if tableWindowLive(row.Time, time.Now()) && !hidden[id] {
			t.Errorf("%d (%s) was sold and is not hidden", id, row.Name)
		}
	}
	rows := map[string]map[uint32]map[string]any{}
	set := func(table string, id uint32, field string, value any) {
		if rows[table] == nil {
			rows[table] = map[uint32]map[string]any{}
		}
		if rows[table][id] == nil {
			rows[table][id] = map[string]any{}
		}
		rows[table][id][field] = value
	}
	state.clientRows(set)
	for _, id := range state.hidePay {
		if got := rows["pay_data_display"][id]["time"]; got != "stop" {
			t.Errorf("%d: the game sees time %v, stop was expected", id, got)
		}
		if _, free := rows["pay_data_display"][id]["discount"]; free {
			t.Errorf("%d: shown free", id)
		}
	}
}

// TestLocal_ShopScheme_GemsFree: with gems_free the Gems tab is free, before
// any oil price: the game sees each gem item free and none has an oil price.
func TestLocal_ShopScheme_GemsFree(t *testing.T) {
	config := shopSchemeConfig{Enabled: true, GemsFree: true, OilPerGem: 5}
	state, err := buildShopScheme(config, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.gemFree) == 0 || len(state.gemOil) != 0 {
		t.Fatalf("gems free %d, for oil %d", len(state.gemFree), len(state.gemOil))
	}
	rows := map[uint32]map[string]any{}
	state.clientRows(func(table string, id uint32, field string, value any) {
		if table != "pay_data_display" {
			return
		}
		if rows[id] == nil {
			rows[id] = map[string]any{}
		}
		rows[id][field] = value
	})
	for _, id := range state.gemFree {
		if rows[id]["discount"] != 100 {
			t.Errorf("%d: the game does not see it free: %v", id, rows[id])
		}
		if _, oil := rows[id]["oil_price"]; oil {
			t.Errorf("%d: still has an oil price", id)
		}
	}
}
