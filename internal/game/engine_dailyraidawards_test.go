package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_DailyRaids_Awards: a raid stage gives the coins the wiki
// lists for its level, a tenth either way (Escort Mission at level 95:
// 1170 to 1430), and a won raid gives the commander its EXP (60 with an S:
// oracle_battleexp_test.go).
func TestEngine_DailyRaids_Awards(t *testing.T) {
	stage := dailyStages[2010]
	if stage == nil {
		t.Fatal("no Escort Mission stage 2010")
	}
	found := false
	for _, award := range stage.awards {
		if award.kind == dropTypeResource && award.id == ResourceGold {
			found = true
			if award.min != 1170 || award.max != 1430 {
				t.Errorf("coins %d to %d, expected 1170 to 1430", award.min, award.max)
			}
		}
	}
	if !found {
		t.Error("Escort Mission at level 95 gives no coins")
	}
	expedition, ok := expeditionTemplates[2010]
	if !ok {
		t.Fatal("no expedition 2010")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	reply := &protobuf.SC_40004{}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.dailyRaidCommanderExp(reply, expedition, scoreS, 0)
	})
	if want := playerBattleExpExt(expedition.Level, scoreS, battleExp.playerRaid, c.Level, battleExp.playerGaps, 1); want == 0 || reply.GetPlayerExp() != want {
		t.Errorf("player_exp %d, the raid gives %d", reply.GetPlayerExp(), want)
	}
}
