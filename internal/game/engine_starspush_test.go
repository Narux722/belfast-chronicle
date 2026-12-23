package game

import (
	"context"
	"maps"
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

// TestEngine_Stars_ToldOnAutoRepeat: the stars a build gives besides are told
// on Auto-Repeat too. A stage can be repeated before it is cleared
// (clearingModeOpenExt): its stars came with the first win and the map showed
// it without them until the next login.
func TestEngine_Stars_ToldOnAutoRepeat(t *testing.T) {
	defer extDefaults["allStarsExt"]()()
	allStarsExt = func(rules [3][2]uint32, counters [3]*uint32) bool {
		for i, rule := range rules {
			*counters[i] = max(*counters[i], starNeed(rule[0], rule[1]))
		}
		return true
	}
	id, bosses := stageByBosses(t)
	for _, repeat := range []bool{false, true} {
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now())
		session := mapBuilt(t, id)
		for i := range bosses {
			session.info.CellList = append(session.info.CellList, &protobuf.CHAPTERCELLINFO_P13{
				Pos: cellPos(99, i), ItemType: proto.Uint32(attachBoss), ItemFlag: proto.Uint32(cellFlagDisabled)})
		}
		client := fakeClient(commander.ID)
		if err := game.retreat(context.Background(), client, session, 0, repeat); err != nil {
			t.Fatal(err)
		}
		told := false
		for _, packet := range sentPackets(t, client) {
			if msg, ok := packet.Msg.(*protobuf.SC_13001); ok {
				told = len(msg.GetChapterList()) == 1 && msg.GetChapterList()[0].GetId() == id && msg.GetChapterList()[0].GetKillBossCount() > 0
			}
		}
		if !told {
			t.Errorf("Auto-Repeat %v: the stage's stars went up and the client isn't told", repeat)
		}
	}
}

// TestEngine_Stars_MoveTheirMissionsAtOnce: the stars won on leaving the map move
// the missions that count them ("Gain a total of 12 stars") with the answer, not
// with the next battle.
func TestEngine_Stars_MoveTheirMissionsAtOnce(t *testing.T) {
	defer extDefaults["allStarsExt"]()()
	const task = 22018
	var id uint32
	for _, chapter := range slices.Sorted(maps.Keys(chapterStarRules())) {
		template := chapterTemplates[chapter]
		if template == nil || template.progressBoss == 0 || !slices.ContainsFunc(template.winConditions, func(c chapterWinCondition) bool { return c.kind == 1 && c.param > 0 }) {
			continue
		}
		rules := chapterStarRules()[chapter]
		if slices.ContainsFunc(rules[:], func(rule [2]uint32) bool { return rule[0] == starAllEnemies || rule[0] == starMaxShips }) {
			id = chapter
			break
		}
	}
	if id == 0 {
		t.Fatal("no stage gives a star on leaving it")
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	startTask(t, game, commander, task)
	session := mapBuilt(t, id)
	session.info.InitShipCount = proto.Uint32(1)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			cell.ItemFlag = proto.Uint32(cellFlagDisabled)
		}
	}
	for _, win := range session.template.winConditions {
		if win.kind == 1 {
			for i := range win.param {
				session.info.CellList = append(session.info.CellList, &protobuf.CHAPTERCELLINFO_P13{
					Pos: cellPos(99, i), ItemType: proto.Uint32(attachBoss), ItemFlag: proto.Uint32(cellFlagDisabled)})
			}
		}
	}
	client := fakeClient(commander)
	if err := game.retreat(context.Background(), client, session, 0, false); err != nil {
		t.Fatal(err)
	}
	var pushes []proto.Message
	for _, sent := range sentPackets(t, client) {
		pushes = append(pushes, sent.Msg)
	}
	if got := taskPushed(pushes, task); got < 1 {
		t.Errorf("stage %d left with its stars and the mission's progress sent is %d", id, got)
	}
}
