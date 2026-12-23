package game

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// A Siren task without a drop table (drop 0: the story chapters, the
// research facilities) pays nothing on delivery, whatever its show list says:
// the event that closed it did (worldstorypay.go), but for the rally point's
// (2050), which in a recording of the official game left the coins as they
// were. One with a table pays its show list.
func TestEngine_Siren_TaskWithoutDropPaysNothing(t *testing.T) {
	withEngineWorldLoot(t)
	// a task with a table whose progress is the one saved
	var paying uint32
	for _, id := range slices.Sorted(maps.Keys(worldTasks)) {
		config := worldTasks[id]
		if config.Drop != 0 && len(config.Show) > 0 && config.CompleteCondition != worldTaskSubmitItem && config.CompleteCondition != worldTaskPressing {
			paying = id
			break
		}
	}
	if paying == 0 {
		t.Fatal("no task with a drop table")
	}
	for _, c := range []struct {
		task uint32
		pays bool
	}{{2050, false}, {2004, false}, {3101, false}, {paying, true}} {
		config, ok := worldTasks[c.task]
		if !ok {
			t.Fatalf("no task %d in world_task_data", c.task)
		}
		if (config.Drop != 0) != c.pays {
			t.Fatalf("task %d: drop %d in the table", c.task, config.Drop)
		}
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now())
		worldOfTest(t, game, commander.ID, 32, worldTask{ID: c.task, AcceptTime: 1, Progress: max(config.CompleteParameterNum, 1)})
		client := fakeClient(commander.ID)
		if err := game.handleWorldSubmitTask(client, &protobuf.CS_33207{TaskId: proto.Uint32(c.task)}); err != nil {
			t.Fatal(err)
		}
		reply := firstOne[*protobuf.SC_33208](t, client, 33208)
		if reply.GetResult() != 0 {
			t.Fatalf("task %d: result %d", c.task, reply.GetResult())
		}
		shown := 0
		for _, drop := range reply.GetDrops() {
			for _, show := range config.Show {
				// META Coordinates are shown as an item and are a virtual one
				if kind, id := placeholderDrop(show[0], show[1]); drop.GetType() == kind && drop.GetId() == id {
					shown++
				}
			}
		}
		if c.pays && shown != len(config.Show) {
			t.Errorf("task %d (drop %d): %d of its %d shown rewards paid", c.task, config.Drop, shown, len(config.Show))
		}
		if !c.pays && shown != 0 {
			t.Errorf("task %d (no drop table): paid %v", c.task, reply.GetDrops())
		}
	}
}

// The tutorial's loot as in a recording of the official game: its hidden
// node (the plain C1 node drop, 1100100) gave 20 coins, its crate (effect
// 410121, drop 1480001) an Emergency Repair Pack and 28 coins.
func TestEngine_Siren_TutorialNodeAndCrate(t *testing.T) {
	withEngineWorldLoot(t)
	rng := rand.New(rand.NewPCG(7, 7))
	coinsOf := func(drops []*protobuf.DROPINFO) (coins, repairs uint32) {
		for _, drop := range drops {
			if drop.GetType() != dropTypeWorldItem {
				continue
			}
			switch drop.GetId() {
			case worldItemCoins:
				coins += drop.GetNumber()
			case worldItemRepair:
				repairs += drop.GetNumber()
			}
		}
		return coins, repairs
	}
	for range 200 {
		coins, _ := coinsOf(worldEventLoot(rng, 1100100, 1, worldZoneExplorable))
		if coins < 18 || coins > 22 {
			t.Fatalf("C1 node: %d coins, expected 20 give or take a tenth", coins)
		}
		coins, repairs := coinsOf(worldEventLoot(rng, worldDropEventGeneric, 1, worldZoneExplorable))
		if coins < 25 || coins > 30 || repairs != 1 {
			t.Fatalf("C1 crate: %d coins and %d repair packs, expected about 28 and one", coins, repairs)
		}
	}
	// the effect the tutorial's crate runs is that drop
	if effect := worldEffects[410121]; paramUints(effectParams(effect))[0] != worldDropEventGeneric {
		t.Errorf("effect 410121 drops %v", paramUints(effectParams(effect)))
	}
}

// withEngineWorldLoot leaves the Siren loot as the engine draws it.
func withEngineWorldLoot(t *testing.T) {
	t.Helper()
	before := worldLootExt
	worldLootExt = func(loot []worldLoot) []worldLoot { return loot }
	t.Cleanup(func() { worldLootExt = before })
}
