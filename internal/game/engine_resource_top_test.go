package game

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// heldResource is what the commander holds of a player_resource.
func heldResource(t *testing.T, game *Game, commanderID, resourceID uint32) uint32 {
	t.Helper()
	var held uint32
	inTx(t, game, commanderID, func(tx *Tx) error {
		rows, err := tx.ListResources(tx.ctx, commanderID)
		for _, row := range rows {
			if row.ResourceID == resourceID {
				held = row.Amount
			}
		}
		return err
	})
	return held
}

// Gold and oil stop at gameset max_gold / max_oil when the commander is
// given some, as the client's Player:addResources does: an amount already
// past the top comes down to it, and a resource without a top adds freely.
func TestEngine_Resource_TopAsTheClient(t *testing.T) {
	if maxGold == 0 || maxOil == 0 || worldResourceMax == 0 {
		t.Fatal("the tops are not loaded")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for _, top := range []struct {
		id, max uint32
	}{{ResourceGold, maxGold}, {ResourceOil, maxOil}, {worldResource, worldResourceMax}} {
		before := heldResource(t, game, c.ID, top.id)
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(top.id, top.max-before-100) })
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(top.id, 300) })
		if got := heldResource(t, game, c.ID, top.id); got != top.max {
			t.Errorf("resource %d: %d held, expected the top %d", top.id, got, top.max)
		}
		// past the top already (from before the rule): the next one brings it down
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.Queries.AddResource(tx.ctx, db.AddResourceParams{CommanderID: c.ID, ResourceID: top.id, Amount: 5000})
		})
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(top.id, 1) })
		if got := heldResource(t, game, c.ID, top.id); got != top.max {
			t.Errorf("resource %d past the top: %d held after one more, expected %d", top.id, got, top.max)
		}
	}
	// the guild coins have no top in Player:addResources
	before := heldResource(t, game, c.ID, ResourceGuildCoin)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGuildCoin, 123) })
	if got := heldResource(t, game, c.ID, ResourceGuildCoin); got != before+123 {
		t.Errorf("guild coins: %d, expected %d", got, before+123)
	}
}

// Only the Arbiters (phase_drop_display) and the Abyssal Sirens (phase drops
// of the Abyssal branches) give loot for their hp phases; the tutorial's
// Siren fleet (312021) and the story Sirens (2950xx) don't.
func TestEngine_Siren_PhaseLootOnlyArbitersAndAbyssal(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	phased := func(id uint32) []uint32 {
		var hps []uint32
		for _, info := range worldBossPhaseLoot(rng, id, 5, 10000, 0) {
			hps = append(hps, info.GetHp())
		}
		return hps
	}
	for id, expedition := range worldExpeditions {
		if len(expedition.phases()) == 0 {
			continue
		}
		got := phased(id)
		switch {
		case expedition.phaseDrops() != nil, expedition.abyssalPhases():
			if len(got) != len(expedition.phases()) {
				t.Errorf("%d: %d phases with loot, expected %d", id, len(got), len(expedition.phases()))
			}
		default:
			if len(got) != 0 {
				t.Errorf("%d: loot for the phases %v, expected none", id, got)
			}
		}
	}
	for _, id := range []uint32{312021, 295021} {
		if got := phased(id); len(got) != 0 {
			t.Errorf("%d: loot for the phases %v, expected none", id, got)
		}
	}
	if !worldExpeditions[295100].abyssalPhases() || len(phased(295100)) == 0 {
		t.Error("295100, an Abyssal Siren: no loot for its phases")
	}
}

// A first activation starts the operation with full action points and the
// Operation Supply Coins of world_currency_initial_num.
func TestEngine_Siren_StartingCoins(t *testing.T) {
	if worldSettings.initialCoins == 0 {
		t.Fatal("world_currency_initial_num is not loaded")
	}
	state := &worldState{}
	state.startOperation(time.Now())
	var coins uint32
	for _, item := range state.Items {
		if item.ID == worldItemCoins {
			coins = item.Count
		}
	}
	if coins != worldSettings.initialCoins {
		t.Errorf("%d Operation Supply Coins, expected %d", coins, worldSettings.initialCoins)
	}
	if state.Stamina.Power != worldSettings.maxStamina {
		t.Errorf("%d action points, expected %d", state.Stamina.Power, worldSettings.maxStamina)
	}
}
