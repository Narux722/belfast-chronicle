package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_Affinity_ByMoraleAndOath: a victory raises affinity with morale
// of 31 or more (also above 100 with an oath, up to 200), does not change it
// from 1 to 30 and lowers it with 0; a defeat raises none and lowers it with 0
// as well (JP wiki, 好感度について); SHIP_EXP carries it as 10000 ± the
// change. A sunk ship loses 10 morale, which goes in SHIP_EXP.energy.
func TestEngine_Affinity_ByMoraleAndOath(t *testing.T) {
	cases := []struct {
		name             string
		morale, affinity uint32
		oath             uint32
		hp               uint32
		win              bool
		raises, lowers   bool
		finalMorale      uint32
	}{
		{"high morale", 120, 5000, 0, 100, true, true, false, 120},
		{"oathed above 100", 120, 15000, 1, 100, true, true, false, 120},
		{"without an oath at 100", 120, 10000, 0, 100, true, false, false, 120},
		{"low morale", 20, 5000, 0, 100, true, false, false, 20},
		{"morale 0", 0, 5000, 0, 100, true, false, true, 0},
		{"sunk", 50, 5000, 0, 0, true, true, false, 40},
		{"high morale, lost", 120, 5000, 0, 100, false, false, false, 120},
		{"low morale, lost", 20, 5000, 0, 100, false, false, false, 20},
		{"morale 0, lost", 0, 5000, 0, 100, false, false, true, 0},
		{"morale 0, lost and sunk", 0, 5000, 0, 0, false, false, true, 0},
	}
	for _, tc := range cases {
		ship := db.Ship{ID: 1, Energy: tc.morale, Intimacy: tc.affinity, Propose: tc.oath}
		exp := &protobuf.SHIP_EXP{ShipId: proto.Uint32(1)}
		settleBattleAffinity(&ship, exp, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(1), HpRest: proto.Uint32(tc.hp)}, tc.win, 5)
		change := int64(exp.GetIntimacy()) - intimacyOffset
		switch {
		case tc.raises && (ship.Intimacy <= tc.affinity || change != int64(ship.Intimacy)-int64(tc.affinity)):
			t.Errorf("%s: affinity %d -> %d (SHIP_EXP %d)", tc.name, tc.affinity, ship.Intimacy, exp.GetIntimacy())
		case tc.lowers && (ship.Intimacy != tc.affinity-moraleZeroAffinityLoss || change != -moraleZeroAffinityLoss):
			t.Errorf("%s: affinity %d -> %d (SHIP_EXP %d)", tc.name, tc.affinity, ship.Intimacy, exp.GetIntimacy())
		case !tc.raises && !tc.lowers && (ship.Intimacy != tc.affinity || change != 0):
			t.Errorf("%s: affinity %d -> %d (SHIP_EXP %d)", tc.name, tc.affinity, ship.Intimacy, exp.GetIntimacy())
		}
		if ship.Energy != tc.finalMorale || exp.GetEnergy() != tc.morale-tc.finalMorale {
			t.Errorf("%s: morale %d (SHIP_EXP.energy %d)", tc.name, ship.Energy, exp.GetEnergy())
		}
	}
	// Operation Siren: neither affinity nor morale
	before := map[uint32]db.Ship{1: {ID: 1, Energy: 50, Intimacy: 5000}}
	ships := battleShips{exps: []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(1), Intimacy: proto.Uint32(10010), Energy: proto.Uint32(10)}}, updated: []db.Ship{{ID: 1, Energy: 40, Intimacy: 5010}}}
	ships.keepAffinityAndMorale(before)
	if ships.exps[0].GetIntimacy() != intimacyOffset || ships.exps[0].GetEnergy() != 0 || ships.updated[0].Intimacy != 5000 || ships.updated[0].Energy != 50 {
		t.Errorf("Siren: %v %+v", ships.exps[0], ships.updated[0])
	}
}

// TestEngine_Affinity_Secretary: the main secretary gains 1.00 every 300
// minutes up to 90.00.
func TestEngine_Affinity_Secretary(t *testing.T) {
	official(t)
	before, after := secretaryAfterTwoPeriods(t)
	if expected := min(before+200, secretaryAffinityCap); after != expected {
		t.Errorf("secretary: %d -> %d, expected %d", before, after, expected)
	}
}

// secretaryAfterTwoPeriods is the affinity of a new commander's main
// secretary before and after two periods of 300 minutes.
func secretaryAfterTwoPeriods(t *testing.T) (before, after uint32) {
	t.Helper()
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	now := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	secretaries, err := store.Queries.ListSecretaries(ctx, commander.ID)
	if err != nil || len(secretaries) == 0 {
		t.Skip("the new commander has no secretary")
	}
	ship, err := store.Queries.GetShip(ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.secretaryAffinity(now); err != nil {
		t.Fatal(err)
	}
	if err := tx.SetActivityKeyValue(ctx, commander.ID, secretaryStore, secretaryList, 0, uint32(now.Unix()-2*secretaryAffinityEvery-60)); err != nil {
		t.Fatal(err)
	}
	if err := tx.secretaryAffinity(now); err != nil {
		t.Fatal(err)
	}
	nowShip, err := store.Queries.GetShip(ctx, db.GetShipParams{ID: ship.ID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	return ship.Intimacy, nowShip.Intimacy
}

// TestEngine_Affinity_SecretaryWhilePlaying: the main secretary's affinity
// comes with the fields' ticks too, and the game is told (SC_12019). Only the
// login gave it before.
func TestEngine_Affinity_SecretaryWhilePlaying(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	secretaries, err := game.DB.ListSecretaries(ctx, commander.ID)
	if err != nil || len(secretaries) == 0 {
		t.Fatalf("the new commander has no secretary (%v)", err)
	}
	before, err := game.DB.GetShip(ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, secretaryStore, secretaryList, 0, uint32(time.Now().Unix()-secretaryAffinityEvery-60)); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(commander.ID)
	if err := game.pushFieldTick(client); err != nil {
		t.Fatal(err)
	}
	after, err := game.DB.GetShip(ctx, db.GetShipParams{ID: before.ID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	if after.Intimacy <= before.Intimacy {
		t.Errorf("300 minutes playing left the secretary at affinity %d (it was %d)", after.Intimacy, before.Intimacy)
	}
	told := uint32(0)
	for _, packet := range sentPackets(t, client) {
		if msg, ok := packet.Msg.(*protobuf.SC_12019); ok {
			told = msg.GetIntimacy()
		}
	}
	if told != after.Intimacy {
		t.Errorf("the game is told of affinity %d, the ship is at %d", told, after.Intimacy)
	}
}
