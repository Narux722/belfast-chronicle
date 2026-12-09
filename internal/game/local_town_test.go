//go:build !core

package game

// The local_town.go layer.

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Town_Layer: with town.json, upgrading a place that produced for
// an hour first collects its 360,000 gold (in award_list) and three bubbles
// give 3000 + 2700 + 2400; off, the upgrade gives nothing and neither do the
// bubbles.
func TestLocal_Town_Layer(t *testing.T) {
	tc := func(t *testing.T, on bool) {
		config := openInn(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66011, 10000}}))
		})
		s := innOf(t, game, c.ID, config)
		s.places[1], s.starts[1] = 2, uint32(time.Now().Add(-time.Hour).Unix())
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, s) })
		upgrade := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)})
		if upgrade.GetResult() != 0 {
			t.Fatalf("upgrading: result %d", upgrade.GetResult())
		}
		claimed := uint32(0)
		for _, d := range upgrade.GetAwardList() {
			claimed += d.GetNumber()
		}
		if on && (claimed < 359_000 || claimed > 361_000) {
			t.Errorf("on: the upgrade collected %d (about 360,000)", claimed)
		}
		if !on && claimed != 0 {
			t.Errorf("off: the upgrade collected %d", claimed)
		}
		tables, _ := townTables()
		want := uint32(0)
		if on {
			want = 8100
		}
		if got := localTownBubbleCoins(tables.configs[50434], 3); got != want {
			t.Errorf("three bubbles: %d, expected %d", got, want)
		}
	}
	t.Run("on", func(t *testing.T) { tc(t, true) })
	t.Run("off", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"town.json": text(`{"enabled": false}`)}) {
			return
		}
		tc(t, false)
	})
}

// TestLocal_Town_InnOfLayer: with town.json as it comes, the three bubbles at
// the end give 3000, 2700 and 2400 gold.
func TestLocal_Town_InnOfLayer(t *testing.T) {
	inn(t, 3000+2700+2400)
}

// TestLocal_TownOfWest_Bubbles: with town.json as it comes, two bubbles of
// the frontier town give 1500 and 1350 ingots.
func TestLocal_TownOfWest_Bubbles(t *testing.T) {
	if got := localFrontierBubbleIngots(2); got != 1500+1350 {
		t.Errorf("two bubbles: %d ingots, expected 2850", got)
	}
}
