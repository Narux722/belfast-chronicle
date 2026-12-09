//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_TemplePaysWithRoyalCoinsOf2024: From Zero to Hero's temple
// (5264, pools 17-19) charges the coin the 2024 run pays, resource 401 (the
// missions' item 59542, PT 5274), not the rerun's (625) that client 9.3.397
// has. The map's counter reads the same field.
func TestEngine_TemplePaysWithRoyalCoinsOf2024(t *testing.T) {
	config := openTestActivity(t, 5264, activityTypeLottery)
	for _, id := range lotteryPoolIDs(config) {
		if got := lotteryPools()[id].ResourceType; got != 401 {
			t.Errorf("pool %d charges resource %d; the missions and the boss pay 401", id, got)
		}
	}
	if kind, id := placeholderDrop(dropTypeItem, 59542); kind != dropTypeResource || id != 401 {
		t.Fatalf("the missions' item 59542 gives %d/%d, not resource 401", kind, id)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 59542, 100}})) // what a mission pays
	})
	r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1), Arg2: proto.Uint32(17)})
	if r.GetResult() != 0 || len(r.GetAwardList()) == 0 {
		t.Fatalf("praying with 100 Royal Coins from missions: result %d, %d rewards", r.GetResult(), len(r.GetAwardList()))
	}
	if n := resources(t, game, c.ID)[401]; n != 0 {
		t.Errorf("%d Royal Coins left after praying once (100)", n)
	}
}
