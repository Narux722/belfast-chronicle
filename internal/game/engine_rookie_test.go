package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// setCommanderLevel puts the commander at level.
func setCommanderLevel(t *testing.T, game *Game, commanderID, level uint32) {
	t.Helper()
	if err := game.DB.Queries.SetCommanderExp(context.Background(), db.SetCommanderExpParams{Level: level, Exp: 0, ID: commanderID}); err != nil {
		t.Fatal(err)
	}
}

// closeRookieEvents closes every activity that brings rookie_battle_exp, the
// ones of the rotation on included, for the test.
func closeRookieEvents(t *testing.T) {
	t.Helper()
	now := time.Now()
	for id, config := range activityConfigs {
		if config.Type != activityTypeBuff {
			continue
		}
		for _, buff := range activityBuffIDs(config, nil, now) {
			if benefitBuffs()[buff].kind == benefitRookieBattleExp {
				old := config
				t.Cleanup(func() { activityConfigs[id] = old })
				config.Time = gamedata.Window{Start: now.Add(-2 * day), End: now.Add(-day)}
				activityConfigs[id] = config
				break
			}
		}
	}
}

// TestEngine_Buffs_RookieBattleExp: the new commander's rookie_battle_exp
// (benefit_buff_template 4, +100 % below level 80) is there while the activity
// that brings it runs, with its own level condition, and once when two
// activities do; without them it is not there.
func TestEngine_Buffs_RookieBattleExp(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	now := time.Now()
	const act = 5347 // a buff activity (type 30) that brings buff 4
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeBuff || old.ConfigID != 4 {
		t.Fatalf("%d: %+v, the client says type 30 with buff 4", act, old)
	}
	t.Cleanup(func() { activityConfigs[act] = old })
	closeRookieEvents(t)
	sum := func(kind string, open bool) float64 {
		t.Helper()
		config := old
		config.Time = gamedata.Window{Start: now.Add(-2 * day), End: now.Add(-day)}
		if open {
			config.Time = gamedata.Window{Start: now.Add(-day), End: now.Add(day)}
		}
		activityConfigs[act] = config
		got, err := benefitSum(ctx, game.DB.Queries, c.ID, kind, 1101, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	setCommanderLevel(t, game, c.ID, 50)
	if got := sum(benefitRookieBattleExp, true) - sum(benefitRookieBattleExp, false); got != 100 {
		t.Fatalf("level 50: the activity adds %v, expected 100", got)
	}
	if got := sum(benefitShipBattleExp, true) - sum(benefitShipBattleExp, false); got != 0 {
		t.Fatalf("another kind: the activity adds %v", got)
	}
	const another = 51161 // the one of a later event
	other := activityConfigs[another]
	both := other
	both.Time = gamedata.Window{Start: now.Add(-day), End: now.Add(day)}
	activityConfigs[another] = both
	if got := sum(benefitRookieBattleExp, true); got != 100 {
		t.Fatalf("level 50, two activities: %v, 100 was expected", got)
	}
	activityConfigs[another] = other
	setCommanderLevel(t, game, c.ID, 80)
	if got := sum(benefitRookieBattleExp, true) - sum(benefitRookieBattleExp, false); got != 0 {
		t.Fatalf("level 80: the activity adds %v, the buff's condition is lv < 80", got)
	}
}
