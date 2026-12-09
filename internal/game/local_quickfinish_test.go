//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_QuickFinish_ConstructionAlreadyFinished (a log report: nine
// CS_12008 refused in a row): with 5 s constructions the server finishes
// them before the game's clock, which asks to finish them with Quick
// Finisher. With fast timers it answers done, without positions (the game
// deducts nothing) and without spending the item; without a construction
// at that position it is still refused.
func TestLocal_QuickFinish_ConstructionAlreadyFinished(t *testing.T) {
	if !fastOn(timerBuild) {
		t.Skip("fast_timers.json without fast constructions")
	}
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := game.DB.CreateBuild(ctx, db.CreateBuildParams{CommanderID: com.ID, PoolID: 2, TemplateID: 101011, Duration: 5, FinishTime: time.Now().Unix() - 2}); err != nil {
		t.Fatal(err)
	}
	request := func(pos uint32) *protobuf.SC_12009 {
		client := fakeClient(com.ID)
		if err := game.handleBuildQuickFinish(client, &protobuf.CS_12008{Type: proto.Uint32(1), PosList: []uint32{pos}}); err != nil {
			t.Fatal(err)
		}
		for _, e := range sentPackets(t, client) {
			if r, ok := e.Msg.(*protobuf.SC_12009); ok {
				return r
			}
		}
		t.Fatal("no SC_12009")
		return nil
	}
	if r := request(1); r.GetResult() != 0 || len(r.GetPosList()) != 0 {
		t.Errorf("construction already finished: result %d, pos %v", r.GetResult(), r.GetPosList())
	}
	if r := request(5); r.GetResult() == 0 {
		t.Error("a position without a construction accepted")
	}
}
