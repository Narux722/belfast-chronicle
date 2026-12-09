package game

// Atelier Yumia's Stronghold (type 127, 50063 in r09).

import (
	"slices"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// strongholdTest opens 50063 (always) and gives a commander.
func strongholdTest(t *testing.T) (*Game, db.Commander, activityConfig) {
	t.Helper()
	const act = 50063
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeStronghold {
		t.Fatalf("50063: %+v, the client says type 127", old)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeStronghold, ConfigData: old.ConfigData, Time: gamedata.Window{Always: true}}
	t.Cleanup(func() { activityConfigs[act] = old })
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	return game, c, activityConfigs[act]
}

// giveMaterials gives the furniture's materials (atelier items and
// dormMoney), times times.
func giveMaterials(t *testing.T, game *Game, c db.Commander, ids []uint32, times uint32) {
	t.Helper()
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range ids {
			for _, cost := range strongholdFurnitures()[id].Material {
				var err error
				if cost[0] == dropTypeRyza {
					err = tx.addAtelierItem(cost[1], cost[2]*times)
				} else {
					err = tx.AddResource(cost[1], cost[2]*times)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// furnitureOfArea is an area's furniture, by id.
func furnitureOfArea(area uint32) []uint32 {
	var ids []uint32
	for id, f := range strongholdFurnitures() {
		if f.Type == area {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// TestOracle_Stronghold_Furniture: furniture 1 costs [1001, 138, 1] and
// [1, 6, 10] (activity_ryza_furniture, equal to the client); made, it stays
// in data1_list and the atelier item and the dormMoney are deducted, as the
// client does (activityoperationcommand.lua); it is not made twice or
// without material.
func TestOracle_Stronghold_Furniture(t *testing.T) {
	one := strongholdFurnitures()[1]
	if one.Type != 1 || one.ComAdd != 5 || !slices.EqualFunc(one.Material, [][]uint32{{1001, 138, 1}, {1, 6, 10}}, slices.Equal) {
		t.Fatalf("furniture 1: %+v, the client says type 1, comfort 5 and [1001,138,1] [1,6,10]", one)
	}
	game, c, config := strongholdTest(t)
	do := func(id uint32) error {
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			return tx.makeStrongholdFurniture(config, id, dayShop)
		})
		return err
	}
	if err := do(1); err == nil {
		t.Fatal("the furniture was made without materials")
	}
	giveMaterials(t, game, c, []uint32{1}, 1)
	dormBefore := resources(t, game, c.ID)[6]
	if err := do(1); err != nil {
		t.Fatal(err)
	}
	if got := resources(t, game, c.ID)[6]; dormBefore-got != 10 {
		t.Fatalf("dormMoney %d -> %d: -10 was expected", dormBefore, got)
	}
	items, err := game.DB.ListAtelierItems(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.ItemID == 138 && it.Count != 0 {
			t.Fatalf("item 138: %d left, 0 expected", it.Count)
		}
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(state.Data1List, 1) {
		t.Fatalf("data1_list %v without furniture 1", state.Data1List)
	}
	giveMaterials(t, game, c, []uint32{1}, 1)
	if err := do(1); err == nil {
		t.Fatal("furniture 1 was made twice")
	}
	if err := do(99999); err == nil {
		t.Fatal("a furniture that does not exist was made")
	}
}

// TestOracle_Stronghold_Rewards: area 1 gives its config_client.rewards
// rewards (comfort 10, 25, 40, 70): with 25 comfort the first two are
// claimed at once (canGetIndex 2, what the client keeps in
// data1KeyValueList[1][1]); without a new tier, it is refused; with 40, only
// the third.
func TestOracle_Stronghold_Rewards(t *testing.T) {
	game, c, config := strongholdTest(t)
	rewards := strongholdRewards(config, 1)
	if len(rewards) != 4 || rewards[0].comfort != 10 || rewards[1].comfort != 25 || rewards[2].comfort != 40 || rewards[3].comfort != 70 {
		t.Fatalf("area 1's rewards: %v, the client says 10, 25, 40 and 70", rewards)
	}
	furniture := furnitureOfArea(1)
	giveMaterials(t, game, c, furniture, 1)
	theComfort := uint32(0)
	done := 0
	doUntil := func(meta uint32) {
		for theComfort < meta {
			id := furniture[done]
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.makeStrongholdFurniture(config, id, dayShop) })
			theComfort += strongholdFurnitures()[id].ComAdd
			done++
		}
	}
	claim := func() (int, error) {
		var n int
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			drops, err := tx.claimStrongholdRewards(config, 1)
			if err != nil {
				return err
			}
			n = len(drops)
			return tx.grantDrops(drops)
		})
		return n, err
	}
	if _, err := claim(); err == nil {
		t.Fatal("a reward was claimed without comfort")
	}
	doUntil(25)
	if theComfort >= 40 {
		t.Fatalf("comfort %d: the test needs to stay between 25 and 40", theComfort)
	}
	if n, err := claim(); err != nil || n != 2 {
		t.Fatalf("with %d comfort: %d rewards, %v; the first two were expected", theComfort, n, err)
	}
	lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	taken := uint32(0)
	for _, kv := range lists[config.ID][strongholdRewardList] {
		if kv.GetKey() == 1 {
			taken = kv.GetValue()
		}
	}
	if taken != 2 {
		t.Fatalf("data1KeyValueList[1][1] = %d, the client sets canGetIndex 2", taken)
	}
	// on login, list 1 must go in SC_11200
	info := activityInfo(config, db.CommanderActivity{}, 0, nil)
	if len(info.Date1KeyValueList) == 0 || info.Date1KeyValueList[0].GetKey() != strongholdRewardList {
		t.Fatalf("activityInfo does not send the Stronghold's list %d: %v", strongholdRewardList, info.Date1KeyValueList)
	}
	if _, err := claim(); err == nil {
		t.Fatal("the same tier was claimed twice")
	}
	doUntil(40)
	if n, err := claim(); err != nil || n != 1 {
		t.Fatalf("with %d comfort: %d rewards, %v; only the third was expected", theComfort, n, err)
	}
}
