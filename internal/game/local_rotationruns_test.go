//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_RotationRuns_Points: the prizes of a points page go to the ones in their
// place in the other run's, whose way is twice as long, and none is claimed that the
// commander didn't reach.
func TestLocal_RotationRuns_Points(t *testing.T) {
	old := pointsTrack{100, 5000, 10000, 20000, 50000}
	now := pointsTrack{100, 200, 3000, 10000, 15000, 20000, 40000, 100000}
	if got := share(5000, old, now); got != 10000 {
		t.Errorf("5000 points are %d", got)
	}
	for _, c := range []struct{ claimed, want []uint32 }{
		{nil, nil},
		{[]uint32{100}, []uint32{100, 200}},
		{[]uint32{100, 5000}, []uint32{100, 200, 3000, 10000}},
		{[]uint32{10000}, []uint32{15000, 20000}}, // claimed out of order: only its own place
		{old, now},
	} {
		if got := claimedIn(c.claimed, old, now); !slices.Equal(got, c.want) {
			t.Errorf("%v claimed are %v, want %v", c.claimed, got, c.want)
		}
	}
	if got := claimedIn([]uint32{1000}, pointsTrack{1000}, pointsTrack{500}); !slices.Equal(got, []uint32{500}) {
		t.Errorf("a frame claimed is %v", got)
	}
}

// TestLocal_RotationRuns_PrizesForGood: the two runs of Vacation Lane have the same piece
// of gear and the same ship in other places: the ones claimed are, and no other.
func TestLocal_RotationRuns_PrizesForGood(t *testing.T) {
	const rerun, first = 50806, 30770
	from, to := activityConfigs[rerun], activityConfigs[first]
	gear, ship := [2]uint32{dropTypeEquip, 89260}, [2]uint32{dropTypeShip, 10600061}
	one, two := eventPages().pts[from.ConfigID], eventPages().pts[to.ConfigID]
	if len(one.Target) == 0 || len(two.Target) == 0 {
		t.Skip("the data has no Vacation Lane")
	}
	for _, c := range []struct{ upTo, gear, ships uint32 }{{4000, 0, 0}, {5000, 0, 1}, {9500, 1, 1}, {10000, 1, 2}, {50000, 1, 4}} {
		var claimed []uint32
		for _, points := range one.Target {
			if points <= c.upTo {
				claimed = append(claimed, points)
			}
		}
		got := keptPrizes(two, claimedPrizes(claimed, from, to))
		if got[gear] != c.gear || got[ship] != c.ships {
			t.Errorf("up to %d points: %d of the gear and %d of the ship, want %d and %d", c.upTo, got[gear], got[ship], c.gear, c.ships)
		}
	}
}

// TestLocal_RotationRuns_Merge plays the rerun of Iris of Light and Dark and starts its
// first run: the points, the prizes, what was bought, the missions and the maps go along,
// once, and nothing is claimed that wasn't.
func TestLocal_RotationRuns_Merge(t *testing.T) {
	const (
		oldPage, page     = 30406, 30160
		oldShop, shop     = 30407, 30161
		oldRank, rank     = 30403, 30159
		oldStages, stages = 30401, 30156
		oldList, list     = 30404, 30163
	)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	goods := pairGoods(checkIDs(activityConfigs[oldShop].ConfigData), checkIDs(activityConfigs[shop].ConfigData))
	missions := pairMissions(checkIDs(activityConfigs[oldList].ConfigData), checkIDs(activityConfigs[list].ConfigData))
	maps := pairStages(checkIDs(activityConfigs[oldStages].ConfigData), checkIDs(activityConfigs[stages].ConfigData))
	if len(goods) < 15 || len(missions) < 3 || len(maps) != 6 {
		t.Fatalf("%d goods, %d missions and %d stages are in both runs", len(goods), len(missions), len(maps))
	}
	bought, task, stage := min32(goods), min32(missions), min32(maps)
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: oldPage, Data1: 5200, Data1List: []uint32{100, 300, 500}}); err != nil {
			return err
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: page, Data1: 100, Data1List: []uint32{100}}); err != nil {
			return err
		}
		return tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: c.ID, ActivityID: oldShop, ListKey: selectableBoughtList, ItemKey: bought, Value: 1})
	})
	put := func(table string, row db.SlotRow) {
		t.Helper()
		if err := game.DB.PutRows(t.Context(), table, []db.SlotRow{row}); err != nil {
			t.Fatal(err)
		}
	}
	put("commander_tasks", db.SlotRow{"commander_id": int64(c.ID), "task_id": int64(task), "progress": int64(1), "accept_time": int64(1), "submit_time": int64(7)})
	put("chapter_progress", db.SlotRow{"commander_id": int64(c.ID), "chapter_id": int64(stage), "progress": int64(100), "pass_count": int64(4), "today_defeat_count": int64(2)})
	config := gamedata.RotationConfig{Active: "zz", Rotations: []gamedata.RotationEntry{{ID: "zz",
		Events:   []gamedata.RotationEvent{{Name: "first run", Activities: []uint32{page, shop, rank, stages, list}}},
		Replaced: map[string]uint32{"30406": page, "30407": shop, "30403": rank, "30401": stages, "30404": list}}}}
	for range 2 {
		if err := mergeReplaced(context.Background(), game.DB.Queries, config, time.Now()); err != nil {
			t.Fatal(err)
		}
		if state := stateOf(t, game, c.ID, activityConfigs[page]); state.Data1 != 5200 || !slices.Equal(state.Data1List, []uint32{100, 300, 500}) {
			t.Errorf("the points page: %d, %v", state.Data1, state.Data1List)
		}
		keyValues, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := selectableBought(keyValues, shop); got[goods[bought]] != 1 || len(got) != 1 || len(selectableBought(keyValues, oldShop)) != 0 {
			t.Errorf("the shop: %v", got)
		}
		if rows := rowsOf(t, game.DB, "commander_tasks", "task_id", missions[task]); len(rows) != 1 || slotInt(rows[0]["submit_time"]) != 7 {
			t.Errorf("the mission claimed: %v", rows)
		}
		for id, passed := range map[uint32]int64{maps[stage]: 4, stage: 4} {
			if rows := rowsOf(t, game.DB, "chapter_progress", "chapter_id", id); len(rows) != 1 || slotInt(rows[0]["pass_count"]) != passed {
				t.Errorf("stage %d: %v", id, rows)
			}
		}
	}
	if held := heldCurrencies(config, config.Rotations[0]); held[130].id != 111 {
		t.Errorf("the points of the rerun are given as %+v", held[130])
	}
}

func min32(pairs map[uint32]uint32) uint32 {
	first := uint32(0)
	for id := range pairs {
		if first == 0 || id < first {
			first = id
		}
	}
	return first
}
