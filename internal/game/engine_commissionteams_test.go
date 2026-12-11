package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_CommissionTeams: two commissions run at once when they open,
// three once 2-4 is cleared and four once 3-4 is (chapter_template
// collection_team), whatever the commander's level; SC_13002 says so.
func TestEngine_CommissionTeams(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	teams := func() uint32 {
		t.Helper()
		got, err := commissionTeams(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	clear := func(chapter uint32) {
		t.Helper()
		if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: chapter, Progress: 100}); err != nil {
			t.Fatal(err)
		}
	}
	if chapterCommissionTeams()[204] != 3 || chapterCommissionTeams()[304] != 4 {
		t.Fatalf("chapter_template collection_team: 2-4 %d, 3-4 %d", chapterCommissionTeams()[204], chapterCommissionTeams()[304])
	}
	setCommanderLevel(t, game, c.ID, 120)
	if got := teams(); got != 2 {
		t.Errorf("no chapter cleared, level 120: %d teams, expected 2", got)
	}
	clear(104)
	if got := teams(); got != 2 {
		t.Errorf("1-4 cleared: %d teams, expected 2", got)
	}
	clear(204)
	if got := teams(); got != 3 {
		t.Errorf("2-4 cleared: %d teams, expected 3", got)
	}
	clear(304)
	clear(1104)
	if got := teams(); got != 4 {
		t.Errorf("3-4 and later cleared: %d teams, expected 4", got)
	}
	list, err := commissionList(ctx, game.DB.Queries, c.ID, 120)
	if err != nil {
		t.Fatal(err)
	}
	if list.GetMaxTeam() != 4 {
		t.Errorf("SC_13002 max_team %d, expected 4", list.GetMaxTeam())
	}
}
