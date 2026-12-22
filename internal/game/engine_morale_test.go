package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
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

// TestEngine_MoraleRecoversWhilePlaying: a battle starts from the morale the
// ships recovered since the last time, not only since the last login: the
// game raises it itself all along, and the server judges the battle's EXP and
// affinity by it.
func TestEngine_MoraleRecoversWhilePlaying(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now().Add(-24*time.Hour))
	ctx := context.Background()
	ships, err := game.DB.ListShipsByCommander(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	ship := ships[0]
	if err := game.DB.SetShipEnergy(ctx, commander.ID, ship.ID, 0); err != nil {
		t.Fatal(err)
	}
	// the login was ten ticks ago
	tick := energyTick(commander, time.Now().Unix()).GetEnergyAutoIncreaseTime()
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, moraleStore, moraleList, 0, tick-10*energyRecoverTime); err != nil {
		t.Fatal(err)
	}
	// a sortie the server refuses is enough: what counts is the morale before
	if err := game.handleBeginStage(fakeClient(commander.ID), &protobuf.CS_40001{System: proto.Uint32(systemScenario), ShipIdList: []uint32{ship.ID}, Data: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	now, err := game.DB.GetShip(ctx, db.GetShipParams{ID: ship.ID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	if now.Energy < 20 {
		t.Errorf("ten ticks after the login the battle finds the ship at morale %d, 20 was expected", now.Energy)
	}
}
