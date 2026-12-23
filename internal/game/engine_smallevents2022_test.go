package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openOldActivity opens an activity of 2022 as its row of then said it was: the
// client's table no longer has it.
func openOldActivity(t *testing.T, config activityConfig) activityConfig {
	t.Helper()
	old, existed := activityConfigs[config.ID]
	config.Time = gamedata.Window{Always: true}
	activityConfigs[config.ID] = config
	t.Cleanup(func() {
		if existed {
			activityConfigs[config.ID] = old
		} else {
			delete(activityConfigs, config.ID)
		}
	})
	return config
}

func givenOf(drops []*protobuf.DROPINFO, kind, id uint32) uint32 {
	return dropCounts(drops)[[2]uint32{kind, id}]
}

// TestEngine_DarknessWithinDawn_AKeyIsAGrid: the hub of Darkness Within Dawn has no daily
// tickets: the Info Pts of its missions are, one a grid. Every ten grids give their
// reward and the 60 of them the Intel Report. Before, no grid could be opened.
func TestEngine_DarknessWithinDawn_AKeyIsAGrid(t *testing.T) {
	openOldActivity(t, activityConfig{ID: 4263, Type: 57, ConfigID: 31})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	send := func(cmd uint32) *protobuf.SC_26104 {
		client := fakeClient(c.ID)
		if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(31), Cmd: proto.Uint32(cmd)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_26104](t, client, 26104)
	}
	left := func() uint32 {
		states, err := miniGameHubStates(context.Background(), game.DB.Queries, c.ID, 31, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return states[31].tickets(time.Now())
	}
	if left() != 0 || send(miniGameComplete).GetResult() == 0 {
		t.Error("a grid opened without a key")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 60234, 60}})) })
	if left() != 60 {
		t.Fatalf("%d keys, 60 given", left())
	}
	rewards := 0
	for grid := range 60 {
		reply := send(miniGameComplete)
		if reply.GetResult() != 0 {
			t.Fatalf("grid %d: %d", grid+1, reply.GetResult())
		}
		if gave := len(reply.GetAwardList()) > 0; gave != ((grid+1)%10 == 0) {
			t.Errorf("grid %d: %v", grid+1, reply.GetAwardList())
		} else if gave {
			rewards++
		}
	}
	if rewards != 6 || left() != 0 {
		t.Errorf("%d rewards, %d keys left", rewards, left())
	}
	if reply := send(miniGameUltimate); reply.GetResult() != 0 || givenOf(reply.GetAwardList(), dropTypeEquip, 980) != 1 {
		t.Errorf("the final reward: %v", reply)
	}
}
