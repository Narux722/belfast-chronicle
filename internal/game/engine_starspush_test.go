package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Stars_OnlyTheWonChapterGoesAgain: after a sortie the client hears
// of the won chapter alone, not of the others (it would forget the ships it
// knew they drop), with the rest of the message whole.
func TestEngine_Stars_OnlyTheWonChapterGoesAgain(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	for _, id := range []uint32{101, 102, 103} {
		if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: commander.ID, ChapterID: id, Progress: 100, KillBossCount: id}); err != nil {
			t.Fatal(err)
		}
		if err := game.DB.SaveChapterAutoRecord(ctx, db.SaveChapterAutoRecordParams{CommanderID: commander.ID, Type: chapterAutoCampaign, ChapterID: id, Seconds: 60}); err != nil {
			t.Fatal(err)
		}
	}
	client := fakeClient(commander.ID)
	if err := pushChapterStars(ctx, game.DB.Queries, client, 102); err != nil {
		t.Fatal(err)
	}
	// a push waits for the reply of the request that caused it
	if err := client.Send(&protobuf.SC_13104{Result: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	msg := firstOne[*protobuf.SC_13001](t, client, 13001)
	var ids []uint32
	for _, chapter := range msg.GetChapterList() {
		ids = append(ids, chapter.GetId())
	}
	if !slices.Equal(ids, []uint32{102}) || msg.GetChapterList()[0].GetKillBossCount() != 102 {
		t.Errorf("the client heard of chapters %v, not of the won one alone", ids)
	}
	if records := len(msg.GetChapterAutoRecordList()); records != 3 {
		t.Errorf("%d handover records went, not all 3", records)
	}
}

// TestEngine_Stars_ClientCountsItsOwn: the stars won by their rules raise the
// counters, and the client, which judges them by the same rules, is not told.
func TestEngine_Stars_ClientCountsItsOwn(t *testing.T) {
	defer extDefaults["allStarsExt"]()()
	var id uint32
	var place int
	for chapter, rules := range chapterStarRules() {
		if chapterTemplates[chapter] == nil || id != 0 && chapter > id {
			continue
		}
		if at := slices.IndexFunc(rules[:], func(rule [2]uint32) bool { return rule[0] == starAllEnemies }); at >= 0 {
			id, place = chapter, at
		}
	}
	if id == 0 {
		t.Fatal("no chapter asks to defeat all enemies")
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	session := &chapterSession{template: chapterTemplates[id], info: &protobuf.CURRENTCHAPTERINFO{InitShipCount: proto.Uint32(1)}}
	progress := &db.ChapterProgress{CommanderID: commander.ID, ChapterID: id}
	tell, err := recordChapterStars(context.Background(), game.DB.Queries, commander.ID, session, progress)
	if err != nil {
		t.Fatal(err)
	}
	if counters := [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}; counters[place] == 0 {
		t.Errorf("chapter %d: no enemy left and the star was not recorded: %v", id, counters)
	}
	if tell {
		t.Error("the client is told of stars it counted itself")
	}
}
