package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_ShrineGivesItsBlessing: the commander's shrine wish ({game, 2,
// blessing}) gives the chosen blessing of its config_data[2] for its
// max_time; one that is not on the list gives nothing.
func TestEngine_ShrineGivesItsBlessing(t *testing.T) {
	var game miniGameConfig
	for _, config := range miniGames {
		if config.Type == miniGameTypeShrine && len(config.shrineBuffs) > 0 {
			if _, ok := benefitBuffs()[config.shrineBuffs[0]]; ok {
				game = config
				break
			}
		}
	}
	if game.ID == 0 {
		t.Skip("no shrine with known blessings")
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	now := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	if err := tx.AddResource(ResourceGold, 1000); err != nil {
		t.Fatal(err)
	}
	for range 2 { // its visits are earned: by two games, or by two cards
		if err := tx.addShrineVisits(miniGameHub[game.HubID], !shrineByPlaying(game)); err != nil {
			t.Fatal(err)
		}
	}
	blessing := game.shrineBuffs[0]
	if _, err := miniGameSpecialOp(tx, game, true, []uint32{game.ID, miniGameRequestSave, blessing}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := miniGameSpecialOp(tx, game, true, []uint32{game.ID, miniGameRequestSave, 999999}, now); err != nil {
		t.Fatal(err)
	}
	info, err := playerBuffInfo(ctx, store.Queries, commander.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.GetBuffList()) != 1 || info.GetBuffList()[0].GetId() != blessing || int64(info.GetBuffList()[0].GetTimestamp()) <= now.Unix() {
		t.Errorf("player buffs: %v (%d expected)", info.GetBuffList(), blessing)
	}
}
