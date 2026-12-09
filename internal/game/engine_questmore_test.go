package game

// Event missions with a sub_type the server did not count (questmore.go and
// events 14, 82, 122 and 123).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// progressOf is the progress the server computes for a mission.
func progressOf(t *testing.T, game *Game, commanderID, task uint32) uint32 {
	t.Helper()
	config, ok := taskConfigs[task]
	if !ok {
		t.Fatalf("mission %d is not in task_data_template", task)
	}
	value, _, err := newQuestState(context.Background(), game.DB.Queries, commanderID).progress(config)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// TestEngine_MissionsOfEventCounted: 122 (gold spent), 123 (coin spent in the
// event shop) and 82 (event commissions) are counted as they happen.
func TestEngine_MissionsOfEventCounted(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{19532, 20866, 25514}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	// 122: "Spend 5,000 Coins during the collab event period" (19532)
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddResource(ResourceGold, 1000); err != nil {
			return err
		}
		return tx.SpendResource(ResourceGold, 700)
	})
	// 123: "Spend 1,000 Energy Stones in the event exchange" (20866, shop 5686)
	shop := openTestActivity(t, 5686, activityTypeEventShop)
	spent := uint32(0)
	for _, id := range gamedata.IDs(shop.ConfigData) {
		goods, ok := eventPages().goods[id]
		if !ok || goods.Activity != 5686 || len(gamedata.IDs(goods.LimitArgs)) > 0 || goods.ResourceNum == 0 {
			continue
		}
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{goods.ResourceCategory, goods.ResourceType, goods.ResourceNum}}))
		})
		r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5686), Cmd: proto.Uint32(1), Arg1: proto.Uint32(id), Arg2: proto.Uint32(1)})
		if r.GetResult() != 0 {
			t.Fatalf("buying %d in 5686: result %d", id, r.GetResult())
		}
		spent = goods.ResourceNum
		break
	}
	if spent == 0 {
		t.Fatal("5686 without items to test")
	}
	// 82: "Complete 1 event commission" (25514, comisiones 50001-50014)
	openCommissions(t)
	ships := newShips(t, game, c.ID, 4)
	if r := operateCommission(t, game, c.ID, 1, 50005, ships); r.GetResult() != 0 {
		t.Fatalf("unirse a 50005: result %d", r.GetResult())
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50801, eventCommissionRun, 2, uint32(time.Now().Add(-time.Second).Unix()))
	})
	if r := operateCommission(t, game, c.ID, 2, 50005, nil); r.GetResult() != 0 {
		t.Fatalf("submitting 50005: result %d", r.GetResult())
	}
	for theTask, want := range map[uint32]uint32{19532: 700, 20866: min(spent, taskConfigs[20866].TargetNum), 25514: 1} {
		task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: theTask})
		if err != nil {
			t.Fatal(err)
		}
		if task.Progress != want {
			t.Errorf("mission %d: progress %d, expected %d", theTask, task.Progress, want)
		}
	}
}
