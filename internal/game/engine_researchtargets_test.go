package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Research_TargetsLeftToDevelop: the Targeted projects of a ship
// with nothing left to develop aren't offered while another of the series has
// some, and all are once every ship is done; the blueprints in the bag count.
func TestEngine_Research_TargetsLeftToDevelop(t *testing.T) {
	t.Cleanup(extDefaults["researchShuffleExt"]())
	t.Cleanup(extDefaults["researchFocusOffersExt"]())
	const series = 6
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	var ships []uint32
	for id, config := range blueprintConfigs {
		if config.Version == series {
			ships = append(ships, id)
		}
	}
	slices.Sort(ships)
	if len(ships) < 3 {
		t.Fatalf("%d research ships of series %d", len(ships), series)
	}
	// blueprints to take a ship from nothing to the end
	finish := func(id uint32) uint32 {
		config, need := blueprintConfigs[id], uint32(0)
		for _, level := range append(slices.Clone(config.levels), config.fates...) {
			need += level.NeedExp
		}
		return (need + config.itemExp() - 1) / config.itemExp()
	}
	give := func(id, count uint32) {
		t.Helper()
		if err := game.DB.AddItem(ctx, db.AddItemParams{CommanderID: c.ID, ItemID: blueprintConfigs[id].StrengthenItem, Count: count}); err != nil {
			t.Fatal(err)
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := researchState(tx.ctx, tx.Queries, tx.commanderID)
		state.Focus = series
		return firstError(err, tx.saveResearchState(state))
	})
	// how often each ship's project comes, in the three offers of the focus
	offered := func() map[uint32]int {
		t.Helper()
		seen := map[uint32]int{}
		for range 150 {
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.rollResearch(120) })
			offers, err := game.DB.ListTechnologyOffers(ctx, c.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(offers) != researchOffers {
				t.Fatalf("%d offers", len(offers))
			}
			ids := map[uint32]bool{}
			for _, offer := range offers {
				if ids[offer.TechID] {
					t.Fatalf("%d offered twice", offer.TechID)
				}
				ids[offer.TechID] = true
				if ship := researchTargets()[offer.TechID]; ship != 0 && blueprintConfigs[ship].Version == series {
					seen[ship]++
				}
			}
		}
		return seen
	}
	total := func(seen map[uint32]int) (n int) {
		for _, times := range seen {
			n += times
		}
		return n
	}

	first := offered()
	for _, id := range ships {
		if first[id] == 0 {
			t.Errorf("nothing developed: no project of %d in 150 refreshes", id)
		}
	}
	for _, id := range ships[1:] {
		give(id, finish(id))
	}
	left := offered()
	for _, id := range ships[1:] {
		if left[id] != 0 {
			t.Errorf("%d, with all her blueprints, was offered %d times", id, left[id])
		}
	}
	if left[ships[0]] <= first[ships[0]] {
		t.Errorf("the ship left: offered %d times, %d before", left[ships[0]], first[ships[0]])
	}
	// one blueprint short still counts as left
	give(ships[0], finish(ships[0])-1)
	if seen := offered(); seen[ships[1]] != 0 || seen[ships[0]] == 0 {
		t.Errorf("one blueprint short: %v", seen)
	}
	give(ships[0], 1)
	last := offered()
	for _, id := range ships {
		if last[id] == 0 {
			t.Errorf("all developed: no project of %d", id)
		}
	}
	if total(last) < total(first)/2 {
		t.Errorf("all developed: %d Targeted projects, %d at first", total(last), total(first))
	}
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
