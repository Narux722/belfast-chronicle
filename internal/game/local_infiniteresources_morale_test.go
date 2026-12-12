//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"
)

// TestLocal_InfiniteResources_Morale: with ship_morale, a login raises the
// ships below it in the base and in the list the login burst sends, and a
// refill tells which ships it raised (for the SC_12010 it pushes).
func TestLocal_InfiniteResources_Morale(t *testing.T) {
	if err := withConfig(t, "infinite_resources.json", withFields(t, "infinite_resources.json", map[string]any{"enabled": true, "ship_morale": 150}), loadInfiniteResources); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ship, err := game.DB.Queries.CreateShip(ctx, NewShip(c.ID, 101171))
	if err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.SetShipEnergy(ctx, c.ID, ship.ID, 50) })
	ships, err := game.DB.ListShipsByCommander(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := game.moraleAtLogin(ctx, c.ID, ships); err != nil {
		t.Fatal(err)
	}
	for _, s := range ships {
		if s.Energy != 150 {
			t.Errorf("login list: ship %d at %d, expected 150", s.ID, s.Energy)
		}
	}
	stored, err := game.DB.ListShipsByCommander(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stored {
		if s.Energy != 150 {
			t.Errorf("base: ship %d at %d, expected 150", s.ID, s.Energy)
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.SetShipEnergy(ctx, c.ID, ship.ID, 120) })
	ids, err := raiseMorale(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []uint32{ship.ID}) {
		t.Errorf("the refill raised %v, expected [%d]", ids, ship.ID)
	}
	if again, _ := raiseMorale(ctx, game.DB.Queries, c.ID); len(again) != 0 {
		t.Errorf("a second refill raised %v", again)
	}
}
