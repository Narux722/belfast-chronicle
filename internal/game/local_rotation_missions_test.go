//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_IslandCamp_Missions: Uncharted Summer's camp missions 410 to
// 414 (r03, list 4867) come from their activities' state, and finishing an
// island node pushes them at once.
func TestEngine_IslandCamp_Missions(t *testing.T) {
	camp := openTestActivity(t, 4850, activityTypeBuildingBuff2)
	openTestActivity(t, 4851, activityTypeSculpture)
	openTestActivity(t, 4862, activityTypeWorkbench)
	garden := openTestActivity(t, 4863, activityTypeFlowerField)
	island := openTestActivity(t, 4865, activityTypeIsland)
	openTasks(t, 4867)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()

	// 410: "Upgrade the Crafting Station to Lv. 2" (18750, target 1) and "Lv. 3"
	// (18751, target 2): building 24 starts at level 1
	if got := progressOf(t, game, c.ID, 18750); got != 0 {
		t.Errorf("18750 with the workshop at level 1: %d", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, camp.ID, buildingLevelList, 24, 2)
	})
	if got := progressOf(t, game, c.ID, 18750); got != 1 {
		t.Errorf("18750 with the workshop at level 2: %d, expected 1", got)
	}

	// 411: island nodes finished (event 0)
	for _, node := range []uint32{1401, 1402} {
		if err := game.DB.SaveIslandNode(ctx, db.SaveIslandNodeParams{CommanderID: c.ID, ActivityID: island.ID, NodeID: node, EventID: 0, RefreshedAt: time.Now().Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	if got := progressOf(t, game, c.ID, 18742); got != 2 {
		t.Errorf("18742 (the five chests) with 1401 and 1402: %d, expected 2", got)
	}
	if got := progressOf(t, game, c.ID, 18700); got != 0 {
		t.Errorf("18700 (node 1001) unexplored: %d", got)
	}

	// 412: "Harvest from the Garden 1 time" (daily): harvested today
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: garden.ID, Data1: uint32(time.Now().Add(-48 * time.Hour).Unix())}); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 18768); got != 0 {
		t.Errorf("18768 with the harvest from two days ago: %d", got)
	}
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: garden.ID, Data1: uint32(time.Now().Unix())}); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 18768); got != 1 {
		t.Errorf("18768 with today's harvest: %d, expected 1", got)
	}

	// 413: furniture made in the workshop (recipe 100 gives a furniture; recipe
	// 1, a material, does not count)
	inTx(t, game, c.ID, func(tx *Tx) error {
		for formula, times := range map[uint32]uint32{100: 2, 1: 5} {
			if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: 4862, ListKey: workbenchUseList, ItemKey: formula, Value: times}); err != nil {
				return err
			}
		}
		return nil
	})
	if got := progressOf(t, game, c.ID, 18765); got != 2 {
		t.Errorf("18765 (10 furniture) with 2 furniture and 5 materials: %d, expected 2", got)
	}

	// 414: gifts finished (state 4)
	inTx(t, game, c.ID, func(tx *Tx) error {
		for gift, state := range map[uint32]uint32{1: sculptureFinished, 2: 3, 3: sculptureFinished} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 4851, sculptureStateList, gift, state); err != nil {
				return err
			}
		}
		return nil
	})
	if got := progressOf(t, game, c.ID, 18769); got != 2 {
		t.Errorf("18769 with two gifts finished and one assembled: %d, expected 2", got)
	}

	// live: finishing node 1001 (event 1001, a story) pushes 18700
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(island.ID), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1001)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_11203](t, client, 11203); r.GetResult() != 0 {
		t.Fatalf("node 1001: result %d", r.GetResult())
	}
	if got, ok := progressPushed(t, client, 18700); !ok || got != 1 {
		t.Errorf("18700 after exploring 1001: pushed %v, progress %d (sent %v)", ok, got, idsSent(t, client))
	}
}

// TestEngine_LoanOfIllusoryDrifters: Illusory Drifters' NPC task (5987, r09)
// loans BLACK★ROCK SHOOTER, as the EN wiki says, and not Little Anchorage,
// which 5910 already loans in the same rotation.
func TestEngine_LoanOfIllusoryDrifters(t *testing.T) {
	config, ok := taskConfigs[23844]
	if !ok {
		t.Fatal("23844 is not in task_data_template")
	}
	if len(config.awards) != 1 || len(config.awards[0]) < 3 || config.awards[0][0] != dropTypeShip || config.awards[0][1] != 11200011 {
		t.Errorf("23844 gives %v, expected [[4 11200011 1]]", config.awards)
	}
}

// TestEngine_MissionsOfEventComputed: 33 (stars of a group), 63 (furniture),
// 131 (stickers of the medals group), 99 (the roulette's letters), 9007
// (synthesized recipes) and 9009 (level of an inn place).
func TestEngine_MissionsOfEventComputed(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()

	// 33: "Limit Break Little Prinz Eugen to 3 Stars" (18540: group 40312, 3)
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(403121) // two stars
		return err
	})
	if got := progressOf(t, game, c.ID, 18540); got != 2 {
		t.Errorf("18540 with the two-star ship: %d, expected 2", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(403123) // four stars
		return err
	})
	if got := progressOf(t, game, c.ID, 18540); got < 3 {
		t.Errorf("18540 with a four-star ship: %d, expected the target (3)", got)
	}

	// 63: "Obtain the commemorative event medal" (20887: furniture 292)
	if got := progressOf(t, game, c.ID, 20887); got != 0 {
		t.Errorf("20887 without the furniture: %d", got)
	}
	if err := game.DB.AddFurniture(ctx, db.AddFurnitureParams{CommanderID: c.ID, FurnitureID: 292, Count: 1}); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 20887); got != 1 {
		t.Errorf("20887 with furniture 292: %d, expected 1", got)
	}

	// 131: "Collect 7 commemorative stickers from Spring Fashion Festa"
	// (21118: group 5769; its stickers 65511-65518)
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range []uint32{65512, 65513, 65514} {
			if err := tx.AddVirtualItem(id, 1); err != nil {
				return err
			}
		}
		return tx.AddVirtualItem(65510, 1) // the medal (album_config {1, ...}) is not a sticker
	})
	if got := progressOf(t, game, c.ID, 21118); got != 3 {
		t.Errorf("21118 with 3 stickers of group 5769: %d, expected 3", got)
	}

	// 9007: "Synthesize 25 recipes" (24272): the list's recipes synthesized at
	// least once (counters 9001 per recipe)
	inTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubAtelierComposite, Target: 1001, Count: 3}, TaskEvent{SubType: TaskSubAtelierComposite, Target: 1002, Count: 1})
		return nil
	})
	if got := progressOf(t, game, c.ID, 24272); got != 2 {
		t.Errorf("24272 with recipes 1001 and 1002 synthesized: %d, expected 2", got)
	}

	// 99: "Complete 3 days' worth of missions on the Mission Board" (19524, the
	// roulette 5096): three letters opened, one in progress
	roulette := openTestActivity(t, 5096, activityTypeTurntable)
	if err := game.DB.SaveActivity(ctx, db.SaveActivityParams{CommanderID: c.ID, ActivityID: roulette.ID, Data3: 3, Data4: 2}); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 19524); got != 2 {
		t.Errorf("19524 with 3 letters opened and one in progress: %d, expected 2", got)
	}

	// 9009: "Raise the Restaurant to Lv. 6" (25231, the inn's group 1: the
	// restaurant starts at level 0, row 1; row 7 is level 6)
	openInn(t)
	if got := progressOf(t, game, c.ID, 25231); got != 0 {
		t.Errorf("25231 with the inn just opened: %d, expected level 0", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaces, 1, 7)
	})
	if got := progressOf(t, game, c.ID, 25231); got != 6 {
		t.Errorf("25231 with the restaurant at row 7: %d, expected level 6", got)
	}
}
