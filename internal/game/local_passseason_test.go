//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_CruiseSeason_RotationLeft: leaving a rotation puts its pass on
// hold, with nothing sent; back in it the levels are there to claim. Once its
// season ends they are sent, and stay claimed however many times the rotation
// is left and resumed.
func TestLocal_CruiseSeason_RotationLeft(t *testing.T) {
	game := newGame(t)
	end := time.Now().Add(-time.Hour).Truncate(time.Second)
	config, pass, _ := cruiseOfTest(t, end)
	rotations := func(active string) gamedata.RotationConfig {
		return gamedata.RotationConfig{
			Active:     active,
			Generation: "test",
			Rotations: []gamedata.RotationEntry{
				{ID: "rA", Events: []gamedata.RotationEvent{{Name: "a", Activities: []uint32{config.ID}}}},
				{ID: "rB", Events: []gamedata.RotationEvent{{Name: "b", Activities: []uint32{5626}}}},
			},
		}
	}
	c := newTestCommander(t, game.DB, time.Now())
	change(t, game.DB, rotations("rA"))
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: config.ID, Data1: pass.Target[2], Data2: 1})
	})
	sweep := func() {
		inTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.compensateCruises(time.Now())
			return err
		})
	}

	change(t, game.DB, rotations("rB"))
	sweep()
	if n := len(compensationsOf(t, game, c.ID)); n != 0 {
		t.Errorf("%d sent with the rotation left", n)
	}
	change(t, game.DB, rotations("rA"))
	if s := stateOf(t, game, c.ID, config); s.Data1 != pass.Target[2] || s.Data2 != 1 || len(s.Data1List) != 0 {
		t.Errorf("resumed with %d points, track %d and %v claimed", s.Data1, s.Data2, s.Data1List)
	}
	sweep()
	for range 2 {
		change(t, game.DB, rotations("rB"))
		sweep()
		change(t, game.DB, rotations("rA"))
		sweep()
	}
	if n := len(compensationsOf(t, game, c.ID)); n != 1 {
		t.Errorf("%d sent for one season", n)
	}
	if s := stateOf(t, game, c.ID, config); !slices.Equal(s.Data1List, pass.Target[:3]) {
		t.Errorf("levels claimed %v", s.Data1List)
	}
}
