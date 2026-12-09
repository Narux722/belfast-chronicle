package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_MoraleRecovers: a tick raises 2 up to 119 (3 with an oath); on
// the dorm's 2nd floor it adds 3 more up to 150, like
// BayProxy:recoverAllShipEnergy. On login, the ship recovers the ticks that
// went by since the last time.
func TestEngine_MoraleRecovers(t *testing.T) {
	cases := []struct{ morale, gain, extra, limitCap, expected uint32 }{
		{100, 2, 0, 119, 102},
		{118, 2, 0, 119, 119},
		{119, 2, 0, 119, 119},
		{118, 3, 0, 119, 119},
		{140, 2, 3, 150, 145},
		{149, 2, 3, 150, 150},
	}
	for _, tc := range cases {
		if got := moraleTick(tc.morale, tc.gain, tc.extra, tc.limitCap, 150); got != tc.expected {
			t.Errorf("%+v: %d", tc, got)
		}
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	now := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	ship, err := tx.AddShip(201211)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.SetShipEnergy(ctx, commander.ID, ship.GetId(), 50); err != nil {
		t.Fatal(err)
	}
	if err := tx.recoverMorale(commander, now); err != nil {
		t.Fatal(err)
	}
	tick := energyTick(commander, now.Unix()).GetEnergyAutoIncreaseTime()
	if err := tx.SetActivityKeyValue(ctx, commander.ID, moraleStore, moraleList, 0, tick-10*energyRecoverTime); err != nil {
		t.Fatal(err)
	}
	if err := tx.recoverMorale(commander, now); err != nil {
		t.Fatal(err)
	}
	ships, err := store.Queries.ListShipsByCommander(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ships {
		if s.ID == ship.GetId() && s.Energy != 70 {
			t.Errorf("morale after 10 ticks: %d, expected 70", s.Energy)
		}
	}
}
