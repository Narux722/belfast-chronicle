package game

// Missions the server counts.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// missionsM10 builds a commander with three stars in a normal campaign
// chapter and in a hard one, and ships at Limit Break 1 and 3, and returns
// the progress of 22018 (1026), 22031, 22044 and 22051 (1027).
func missionsM10(t *testing.T) [4]uint32 {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	var ids []uint32
	for id := range chapterStarRules() {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var normal, hard uint32
	for _, id := range ids {
		switch {
		case chapterQuotaRules()[id].mapType == mapTypeScenario && normal == 0:
			normal = id
		case chapterQuotaRules()[id].elite && hard == 0:
			hard = id
		}
	}
	if normal == 0 || hard == 0 {
		t.Fatalf("no normal (%d) and hard (%d) chapters with stars", normal, hard)
	}
	for _, id := range []uint32{normal, hard} {
		p := db.ChapterProgress{CommanderID: c.ID, ChapterID: id, Progress: 100, KillBossCount: 99, KillEnemyCount: 99, TakeBoxCount: 99, DefeatCount: 1, PassCount: 1}
		if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams(p)); err != nil {
			t.Fatal(err)
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{101172, 101174} { // Laffey LB1 y LB3
			if _, err := tx.AddShip(template); err != nil {
				return err
			}
		}
		return nil
	})
	state := newQuestState(ctx, game.DB.Queries, c.ID)
	var out [4]uint32
	for i, task := range []uint32{22018, 22031, 22044, 22051} {
		v, ok, err := state.progress(taskConfigs[task])
		if err != nil || !ok {
			t.Fatalf("mission %d: %v (%v)", task, err, ok)
		}
		out[i] = v
	}
	return out
}

// TestEngine_Missions_StarsAndLimitBreak: 1026 counts only the stars of the
// campaign's normal maps ("Main Campaign stages"); 1027 counts the ships at
// the Limit Break stage target_id asks for (3, 4, 5 = stages 1, 2, 3).
func TestEngine_Missions_StarsAndLimitBreak(t *testing.T) {
	official(t)
	got := missionsM10(t)
	if got != [4]uint32{3, 2, 1, 1} {
		t.Errorf("1026, 1027 x3: %v; the official game counts [3 2 1 1] (normal campaign stars; LB1+, LB2+, LB3)", got)
	}
}

// TestEngine_Missions_OnRandomPerDay: the engine gives one random mission per
// day (EN wiki, weak).
func TestEngine_Missions_OnRandomPerDay(t *testing.T) {
	official(t)
	if got := randomDailyPerDayExt(randomDailyPerDay); got != 1 {
		t.Errorf("%d per day, the engine gives 1", got)
	}
}

// TestEngine_Missions_OwnActivity: the missions of a mission activity the
// commander runs on its own time (a permanent one or that of a chosen
// Capsule Rerun, commanderActivities) go into the list like those of the
// ones the table opens.
func TestEngine_Missions_OwnActivity(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	now := time.Now()
	var closed activityConfig
	for _, config := range taskActivities {
		if !config.Time.Open(now) && len(activityTaskIDs(config, now)) > 0 {
			closed = config
			break
		}
	}
	if closed.ID == 0 {
		t.Fatal("no closed mission activity with missions")
	}
	has := func() bool {
		acts, err := commanderTaskActivities(ctx, game.DB.Queries, c.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range acts {
			if a.id == closed.ID {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatalf("closed activity %d is already in the list", closed.ID)
	}
	if err := game.DB.StartPermanentActivity(ctx, db.StartPermanentActivityParams{CommanderID: c.ID, ActivityID: closed.ID}); err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Errorf("activity %d the commander runs is not in the list", closed.ID)
	}
}
