//go:build !core

package game

// The Daily Raids layer: the captain's EXP with exp_rates.json, and the engine with C/D.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Experience_CaptainCD: with rank C or D the captain earns no EXP
// (no source; without the log's notice).
func TestEngine_Experience_CaptainCD(t *testing.T) {
	var expedition expeditionTemplate
	for _, e := range expeditionTemplates {
		expedition = e
		break
	}
	for _, score := range []uint32{0, scoreC} {
		if got := playerBattleExpBase(expedition.Level, score, battleExpOfFleet(6), 50, battleExp.playerGaps, 1); got != 0 {
			t.Errorf("rank %d: %d captain EXP, expected 0", score, got)
		}
	}
}

// TestLocal_DailyRaids_EXPCaptain: a won Daily Raids battle gives the
// captain the raids' EXP with the layer's exp_rates.json (playerBattleExp)
// and adds it to the commander.
func TestLocal_DailyRaids_EXPCaptain(t *testing.T) {
	ids := make([]uint32, 0, len(dailyStages))
	for id := range dailyStages {
		if _, ok := expeditionTemplates[id]; ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no Daily Raids stage with an expedition")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	expedition := expeditionTemplates[ids[0]]
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	before, err := game.DB.GetCommander(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	reply := &protobuf.SC_40004{}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.dailyRaidCommanderExp(reply, expedition, scoreS, 0)
	})
	after, err := game.DB.GetCommander(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	won := uint64(after.Level)<<32 | uint64(after.Exp)
	previous := uint64(before.Level)<<32 | uint64(before.Exp)
	wait := playerBattleExp(expedition.Level, scoreS, battleExp.playerRaid, before.Level, battleExp.playerGaps, 1)
	if wait == 0 || reply.GetPlayerExp() != wait {
		t.Errorf("player_exp %d, the raid gives %d", reply.GetPlayerExp(), wait)
	}
	if won <= previous {
		t.Error("the commander earned no EXP")
	}
}
