package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Cattery_LevelAtLogin: the login sends a housed cat at the level
// it earned while the commander was away. The game then asks for the cattery
// and takes level and EXP from the answer without working the cat's stats
// out again, so with the older level here the stats stayed behind until the
// next login.
func TestEngine_Cattery_LevelAtLogin(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	var cat db.Meowfficer
	now := time.Now()
	inTx(t, game, commander.ID, func(tx *Tx) error {
		var err error
		if cat, err = tx.CreateMeowfficer(ctx, db.CreateMeowfficerParams{CommanderID: tx.commanderID, TemplateID: 10011}); err != nil {
			return err
		}
		return saveCatterySlot(tx, db.MeowfficerCattery{SlotID: 1, MeowfficerID: cat.ID, Style: 1, ExpTime: now.Add(-20 * 24 * time.Hour).Unix()})
	})
	list, err := meowfficerList(ctx, game.DB.Queries, commander.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	sent := uint32(0)
	for _, info := range list.GetCommanders() {
		if info.GetId() == cat.ID {
			sent = info.GetLevel()
		}
	}
	client := fakeClient(commander.ID)
	if err := game.handleCommanderHome(client, &protobuf.CS_25026{}); err != nil {
		t.Fatal(err)
	}
	settled := uint32(0)
	for _, packet := range sentPackets(t, client) {
		if home, ok := packet.Msg.(*protobuf.SC_25027); ok {
			settled = home.GetSlots()[0].GetCommanderLevel()
		}
	}
	if settled <= cat.Level {
		t.Fatalf("20 days in the cattery left the cat at level %d: the test needs a level up", settled)
	}
	if sent != settled {
		t.Errorf("the login sends the cat at level %d and the cattery at %d", sent, settled)
	}
}
