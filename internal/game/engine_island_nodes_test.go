package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

// TestEngine_Island_NodesBack: the mine's and the woods' nodes grow back at the
// next 03:00 of the server, all at once, and at 18:00 too with the technology of
// the site alone.
func TestEngine_Island_NodesBack(t *testing.T) {
	short := timerExt
	t.Cleanup(func() { timerExt = short })
	timerExt = func(_ string, seconds int64) int64 { return seconds }
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	day := startOfDay(serverNow())
	at := func(hours float64) uint32 { return uint32(day.Unix()) + uint32(hours*3600) }
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		check := func(what string, place uint32, taken, want float64) {
			t.Helper()
			if got := state.nodesBack(place, at(taken)); got != at(want) {
				t.Errorf("%s, taken at %v h: back %.2f h into the day, want %v", what, taken, float64(got-at(0))/3600, want)
			}
		}
		check("the mine", productionPlaceMine, 1, 3)
		check("the mine", productionPlaceMine, 3, 27)
		check("the mine", productionPlaceMine, 12, 27)
		check("the woods", productionPlaceFelling, 23.5, 27)
		var ore uint32
		for _, id := range sortedKeys(productionAbilities) {
			if productionAbilities[id].Type == islandAbilityRecoverOre {
				ore = id
			}
		}
		if ore == 0 {
			t.Fatal("no technology brings the mine's nodes back sooner")
		}
		state.public().AbilityList = append(state.public().AbilityList, ore)
		check("the mine with its technology", productionPlaceMine, 1, 3)
		check("the mine with its technology", productionPlaceMine, 12, 18)
		check("the mine with its technology", productionPlaceMine, 18, 27)
		check("the woods without theirs", productionPlaceFelling, 12, 27)

		build := state.building(productionPlaceMine)
		if build == nil || build.BuildCollect == nil {
			t.Skip("a new island has no mine to work by hand")
		}
		now := productionNow()
		build.BuildCollect.GetNum = proto.Uint32(0)
		state.takeNodes(productionPlaceMine, build.BuildCollect, 1, now)
		if got, want := build.BuildCollect.GetRefreshTime(), state.nodesBack(productionPlaceMine, now); got != want {
			t.Errorf("the first taken: back at %d, want %d", got, want)
		}
		state.takeNodes(productionPlaceMine, build.BuildCollect, 1, now+60)
		if got, want := build.BuildCollect.GetRefreshTime(), state.nodesBack(productionPlaceMine, now); got != want {
			t.Errorf("the second taken moved it to %d from %d", got, want)
		}
		return nil
	})
}
