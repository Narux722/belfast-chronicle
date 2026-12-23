package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_SetMeals: the thirteen set meals of the kitchens
// (island_formula unlock_type -1) are known, a kitchen lists each of them, and
// each is there once its dishes were made as often as island_combo asks, not one
// time before.
func TestEngine_Island_SetMeals(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, serverNow())
	meals := 0
	for _, id := range sortedKeys(productionFormulas) {
		if productionFormulas[id].UnlockType != formulaSetMeal {
			continue
		}
		meals++
		dishes := productionSetMeals[id].Dishes
		if len(dishes) == 0 {
			t.Errorf("set meal %d: no dishes in island_combo", id)
			continue
		}
		if !slices.ContainsFunc(sortedKeys(productionSlots), func(slot uint32) bool {
			return slices.Contains(productionSlotFormulas(productionSlots[slot]), id)
		}) {
			t.Errorf("set meal %d: no kitchen makes it", id)
		}
		inTx(t, game, c.ID, func(tx *Tx) error {
			state, err := tx.island()
			if err != nil {
				return err
			}
			made := func(less uint32) {
				state.private().FormulaNum = nil
				for i, dish := range dishes {
					times := dish[1]
					if i == len(dishes)-1 {
						times -= less
					}
					state.private().FormulaNum = append(state.private().FormulaNum, &protobuf.PB_USE_FORMULA{Id: proto.Uint32(dish[0]), Num: proto.Uint32(times)})
				}
			}
			state.private().FormulaNum = nil
			if state.formulaUnlocked(id) {
				t.Errorf("set meal %d: there with nothing made", id)
			}
			if made(1); state.formulaUnlocked(id) {
				t.Errorf("set meal %d: there with a dish made one time less than it asks", id)
			}
			if made(0); !state.formulaUnlocked(id) {
				t.Errorf("set meal %d: its dishes were made and it isn't there", id)
			}
			for _, dish := range dishes {
				if productionFormulas[dish[0]].IsCondition != 1 {
					t.Errorf("set meal %d: its dish %d isn't counted", id, dish[0])
				}
			}
			return nil
		})
	}
	if meals != 13 {
		t.Errorf("%d set meals, expected 13", meals)
	}
}
