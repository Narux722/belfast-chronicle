//go:build !core

package db

import (
	"context"
	"path/filepath"
	"testing"
)

// TestLocal_ShopReset_OnlyThePacksAsked: the purchases of the shop ids asked
// go, of the commander asked (or of every commander with 0), with the
// real-money pack counts; other shop ids and other commanders stay. More ids
// than one statement takes go too.
func TestLocal_ShopReset_OnlyThePacksAsked(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "belfast.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.conn.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := store.conn.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, id := range []uint32{1, 2} {
		exec("INSERT INTO commanders (id, account_id, name, starter_ship, registered_at) VALUES (?, ?, 'Tester', 101171, 0)", id, 1000+id)
		exec("INSERT INTO commander_activity_key_values (commander_id, activity_id, list_key, item_key, value) VALUES (?, 990000001, 1, 7, 1)", id)
		exec("INSERT INTO commander_activity_key_values (commander_id, activity_id, list_key, item_key, value) VALUES (?, 5, 1, 7, 1)", id)
		for _, shop := range []uint32{10, 20, 30, 1300} {
			exec("INSERT INTO commander_shop_purchases (commander_id, shop_id, expires_at, count) VALUES (?, ?, 0, 1)", id, shop)
		}
	}

	// more ids than one statement holds: the last one, 1300, is past it
	packs := []uint32{10, 20}
	for id := uint32(100); len(packs) < resetShopChunk+50; id++ {
		packs = append(packs, id)
	}
	packs = append(packs, 1300)
	pay, gift, err := store.ResetShopPurchases(ctx, 1, packs)
	if err != nil {
		t.Fatal(err)
	}
	if pay != 1 || gift != 3 {
		t.Fatalf("commander 1: %d pack counts and %d purchases forgotten, 1 and 3 expected", pay, gift)
	}
	if n := count("SELECT count(*) FROM commander_shop_purchases WHERE commander_id = 1"); n != 1 {
		t.Fatalf("commander 1 keeps %d purchases, 1 expected (shop 30)", n)
	}
	if n := count("SELECT count(*) FROM commander_shop_purchases WHERE commander_id = 1 AND shop_id = 30"); n != 1 {
		t.Fatal("shop 30, not asked, was forgotten")
	}
	if n := count("SELECT count(*) FROM commander_shop_purchases WHERE commander_id = 2"); n != 4 {
		t.Fatalf("commander 2 keeps %d purchases, 4 expected", n)
	}
	if n := count("SELECT count(*) FROM commander_activity_key_values WHERE activity_id = 5"); n != 2 {
		t.Fatalf("%d key values of another activity left, 2 expected", n)
	}

	pay, gift, err = store.ResetShopPurchases(ctx, 0, []uint32{30})
	if err != nil {
		t.Fatal(err)
	}
	if pay != 1 || gift != 2 {
		t.Fatalf("every commander: %d pack counts and %d purchases forgotten, 1 and 2 expected", pay, gift)
	}
	if pay, gift, err = store.ResetShopPurchases(ctx, 0, nil); err != nil || pay != 0 || gift != 0 {
		t.Fatalf("nothing left: %d, %d, %v", pay, gift, err)
	}
}
