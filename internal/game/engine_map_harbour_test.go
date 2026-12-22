package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// The harbour stages: chapter_defense's HP in the sortie, which the client
// takes as lost without it (chapterharbour.go).

// harbourLosable are the stages of chapter_template a harbour can lose:
// lose_condition 2, chapter_hp down to 0 [client: model/vo/
// chapterleveldata.lua CheckChapterLose].
func harbourLosable(t *testing.T) []uint32 {
	t.Helper()
	rows, err := gamedata.Table[struct {
		Lose [][2]uint32 `json:"lose_condition"`
	}]("chapter_template")
	if err != nil {
		t.Fatal(err)
	}
	var ids []uint32
	for _, id := range slices.Sorted(maps.Keys(rows)) {
		if slices.ContainsFunc(rows[id].Lose, func(condition [2]uint32) bool { return condition[0] == 2 }) {
			ids = append(ids, id)
		}
	}
	return ids
}

// TestEngine_Map_HarbourStagesOpen: every stage a harbour can lose starts
// with its harbour standing, chapter_defense's port_hp, in both modes; no
// other stage carries one.
func TestEngine_Map_HarbourStagesOpen(t *testing.T) {
	official(t)
	losable := harbourLosable(t)
	if len(losable) < 10 {
		t.Fatalf("only %d stages with a harbour to lose", len(losable))
	}
	for _, loop := range []bool{false, true} {
		for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
			if loop && chapterLoopTemplates[id] == nil {
				continue
			}
			hp := stageLaidOut(t, id, loop).info.GetChapterHp()
			if want := harbourStages()[id].HP; hp != want {
				t.Errorf("%d (loop %v): chapter_hp %d, chapter_defense says %d", id, loop, hp, want)
			}
			if slices.Contains(losable, id) && hp == 0 {
				t.Errorf("%d (loop %v) is lost as it opens: lose_condition 2 with chapter_hp 0", id, loop)
			}
		}
	}
}

// TestEngine_Map_HarbourSavedSortie: what is left of the harbour goes with
// the sortie, and one saved before it was kept starts with the table's.
func TestEngine_Map_HarbourSavedSortie(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	session := stageLaidOut(t, 1920004, false)
	for _, hp := range []struct{ saved, back uint32 }{{8, 8}, {5, 5}, {0, 8}} {
		session.info.ChapterHp = proto.Uint32(hp.saved)
		if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
			t.Fatal(err)
		}
		loaded, err := loadChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if got := loaded.info.GetChapterHp(); got != hp.back {
			t.Errorf("saved with %d: comes back with %d, not %d", hp.saved, got, hp.back)
		}
	}
	other := stageLaidOut(t, 101, false)
	if err := other.save(ctx, game.DB.Queries, cmd); err != nil {
		t.Fatal(err)
	}
	if loaded, err := loadChapter(ctx, game.DB.Queries, cmd); err != nil || loaded.info.GetChapterHp() != 0 {
		t.Errorf("a stage without a harbour: %v, %v", loaded.info.GetChapterHp(), err)
	}
}
