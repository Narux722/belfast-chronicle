//go:build !core

package game

// The Daily Raids layer: the captain's EXP, and the engine with C/D.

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
		if got := playerBattleExpBase(expedition, score, 6, 50); got != 0 {
			t.Errorf("rank %d: %d captain EXP, expected 0", score, got)
		}
	}
}

// TestLocal_DailyRaids_EXPCaptain: with commander_exp, a won Daily Raids
// battle gives the captain EXP of a campaign battle of that stage
// (playerBattleExp) and adds it to the commander; off, nothing.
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
	for _, on := range []bool{true, false} {
		if err := withConfig(t, dailyRaidsPlusFile, withFields(t, dailyRaidsPlusFile, map[string]any{"commander_exp": on}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		before, err := game.DB.GetCommander(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		reply := &protobuf.SC_40004{}
		inTx(t, game, c.ID, func(tx *Tx) error {
			return localDailyRaidCommanderExp(tx, reply, expedition, scoreS, 6)
		})
		after, err := game.DB.GetCommander(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		won := uint64(after.Level)<<32 | uint64(after.Exp)
		previous := uint64(before.Level)<<32 | uint64(before.Exp)
		if !on {
			if reply.PlayerExp != nil || won != previous {
				t.Errorf("off: player_exp %v, the commander changed", reply.PlayerExp)
			}
			continue
		}
		wait := playerBattleExp(expedition, scoreS, 6, before.Level)
		if wait == 0 || reply.GetPlayerExp() != wait {
			t.Errorf("on: player_exp %d, a campaign battle gives %d", reply.GetPlayerExp(), wait)
		}
		if won <= previous {
			t.Error("on: the commander earned no EXP")
		}
	}
}
