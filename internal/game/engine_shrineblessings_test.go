package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Shrine_SecretaryBlessing: while the shrine's blessing for it lasts
// the main secretary gains 1.00 more every 10 hours, playing or not, and it
// doesn't stop at 90.00 as her own does, but at 100.00, or 200.00 oathed.
func TestEngine_Shrine_SecretaryBlessing(t *testing.T) {
	official(t)
	const romantic = 145 // the 2025 shrine's; "Fruitful Courtship", 12, the others'
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		buff  uint32
		until int64 // from now, in seconds
		has   uint32
		oath  bool
		want  uint32
	}{
		{"none", 0, 0, 5000, false, 200},
		{"on both times", 12, 3600, 5000, false, 300},
		{"on both times, 2025's", romantic, 3600, 5000, false, 300},
		{"over after the first", 12, -secretaryAffinityEvery / 2, 5000, false, 275},
		{"given after the first", 12, 86400 - secretaryAffinityEvery/2, 5000, false, 224},
		{"over before", 12, -3 * secretaryAffinityEvery, 5000, false, 200},
		{"another blessing", 10, 3600, 5000, false, 200},
		{"none, over 90", 0, 0, 9500, false, 0},
		{"over 90", 12, 3600, 9500, false, 100},
		{"reaching 90", 12, 3600, 8900, false, 200},
		{"at her cap", 12, 3600, 9950, false, 50},
		{"oathed", 12, 3600, 10500, true, 100},
	} {
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		secretaries, err := game.DB.ListSecretaries(ctx, c.ID)
		if err != nil || len(secretaries) == 0 {
			t.Fatalf("no secretary: %v", err)
		}
		affinity := func() uint32 {
			ship, err := game.DB.GetShip(ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: c.ID})
			if err != nil {
				t.Fatal(err)
			}
			return ship.Intimacy
		}
		inTx(t, game, c.ID, func(tx *Tx) error {
			if tc.oath {
				if err := tx.ProposeShip(tx.ctx, db.ProposeShipParams{Propose: 1, ID: secretaries[0].ShipID, CommanderID: c.ID}); err != nil {
					return err
				}
			}
			ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: c.ID})
			if err != nil {
				return err
			}
			return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{Level: ship.Level, Exp: ship.Exp, Intimacy: tc.has, Energy: ship.Energy, ID: ship.ID, CommanderID: c.ID})
		})
		now := time.Now().Unix()
		if err := game.DB.SetActivityKeyValue(ctx, c.ID, secretaryStore, secretaryList, 0, uint32(now-2*secretaryAffinityEvery-60)); err != nil {
			t.Fatal(err)
		}
		if tc.buff != 0 {
			if err := game.DB.SetActivityKeyValue(ctx, c.ID, playerBuffStore, playerBuffList, tc.buff, uint32(now+tc.until)); err != nil {
				t.Fatal(err)
			}
		}
		before := affinity()
		if err := game.pushFieldTick(fakeClient(c.ID)); err != nil {
			t.Fatal(err)
		}
		if got := affinity() - before; got != tc.want {
			t.Errorf("%s: two times gave %d, expected %d", tc.name, got, tc.want)
		}
	}
}

// TestEngine_Shrine_OneBlessing: a wish replaces the blessing the shrine gave
// before, and doesn't touch the other game's.
func TestEngine_Shrine_OneBlessing(t *testing.T) {
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	commander, ships := miniGames[80], uint32(61) // the 2025 commander's shrine; a shipgirl's blessing
	if len(commander.shrineBuffs) != 3 {
		t.Fatalf("the shrine's blessings: %v", commander.shrineBuffs)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addPlayerBuff(ships, 3600, now) })
	for _, blessing := range []uint32{143, 145, 144, 144} {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.shrineBlessing(commander, []uint32{80, 2, blessing}, now) })
		info, err := playerBuffInfo(context.Background(), game.DB.Queries, c.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		active := map[uint32]uint32{}
		for _, buff := range info.GetBuffList() {
			active[buff.GetId()] = buff.GetTimestamp()
		}
		if len(active) != 2 || active[ships] == 0 || active[blessing] != uint32(now.Unix())+86400 {
			t.Errorf("after wishing for %d: %v", blessing, active)
		}
	}
}
