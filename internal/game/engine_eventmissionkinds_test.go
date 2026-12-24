package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Puzzle_CluesOnTheirCells: the pieces with their own cell come out
// on it: after its battles, or with the stage before cleared.
func TestEngine_Puzzle_CluesOnTheirCells(t *testing.T) {
	official(t)
	openTestActivity(t, 30027, activityTypePuzzle)
	openTestActivity(t, 30330, activityTypePuzzle)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	boxAt := func(session *chapterSession, box uint32) *protobuf.CHAPTERCELLINFO_P13 {
		for _, cell := range session.info.GetCellList() {
			if cell.GetItemType() == attachBox && cell.GetItemId() == box {
				return cell
			}
		}
		return nil
	}
	place := func(stage uint32) *chapterSession {
		t.Helper()
		session := stageLaidOut(t, stage, false)
		if err := placePuzzleClues(t.Context(), game.DB.Queries, c.ID, session, time.Now()); err != nil {
			t.Fatal(err)
		}
		return session
	}
	// Tea Time's: on 2-1, after 4 battles; on 3-4, from the start
	session := place(201)
	for battles := uint32(0); battles <= 4; battles++ {
		session.setMarker(markBattles, battles)
		session.springClues()
		if out := boxAt(session, 10001) != nil; out != (battles == 4) {
			t.Fatalf("2-1 with %d battles: the box is out: %v", battles, out)
		}
	}
	if cell := boxAt(session, 10001); cell.GetPos().GetRow() != 6 || cell.GetPos().GetColumn() != 6 {
		t.Errorf("2-1: the box on %v", cell.GetPos())
	}
	if boxAt(place(304), 10008) == nil {
		t.Error("3-4: no box as the map opens")
	}
	if chapterTemplates[1280001] == nil {
		t.Skip("the client no longer has the stages of the other events")
	}
	// Crescendo of Polaris': with Encore cleared
	if boxAt(place(1280001), 10105) != nil {
		t.Error("SP1 has its box before Encore is cleared")
	}
	if err := game.DB.SaveChapterProgress(t.Context(), db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: 1280031, Progress: 100, DefeatCount: 1}); err != nil {
		t.Fatal(err)
	}
	if cell := boxAt(place(1280001), 10105); cell == nil || cell.GetPos().GetRow() != 6 || cell.GetPos().GetColumn() != 6 {
		t.Errorf("SP1 with Encore cleared: %v", cell)
	}
}

// TestEngine_Puzzle_TeaTime: the pieces of Tea Time move its mission, once
// each, and its page, which solves the puzzle with the pieces held, gives
// Cinderella's Carriage, once.
func TestEngine_Puzzle_TeaTime(t *testing.T) {
	official(t)
	openTestActivity(t, 30027, activityTypePuzzle)
	const mission = 10064
	if _, known := taskConfigs[mission]; !known {
		t.Skip("the client no longer has its missions")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := acceptTasks(tx.ctx, tx.Queries, c.ID, []uint32{mission}, 1)
		return err
	})
	solve := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(30027), Cmd: proto.Uint32(puzzleComplete)})
	}
	for n := uint32(1); n <= 15; n++ {
		if solve().GetResult() == 0 {
			t.Fatalf("solved with %d pieces", n-1)
		}
		for range 2 { // the second is no news
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 59800 + n, 1}})) })
		}
		task, err := game.DB.GetTask(t.Context(), db.GetTaskParams{CommanderID: c.ID, TaskID: mission})
		if err != nil || task.Progress != min(n, 8) {
			t.Fatalf("%d pieces: the mission is at %d (%v)", n, task.Progress, err)
		}
	}
	if reply := solve(); reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 {
		t.Fatalf("solving it: result %d, %v", reply.GetResult(), reply.GetAwardList())
	}
	if solve().GetResult() == 0 {
		t.Error("solved twice")
	}
}

// TestEngine_Missions_HandInOfTheBag: Mikasa's repair takes the Ship Model
// Parts of the event's bag, which its missions put there, and nothing with
// fewer than it asks for.
func TestEngine_Missions_HandInOfTheBag(t *testing.T) {
	official(t)
	const parts, bag, repair = 59606, 30240, 13760 // 150 of them
	openTestActivity(t, bag, activityTypeVirtualBag)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		if _, err := acceptTasks(tx.ctx, tx.Queries, c.ID, []uint32{repair}, 1); err != nil {
			return err
		}
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, parts, 100}}))
	})
	held := func() uint32 {
		progress, ok, err := giveVItemProgress(t.Context(), game.DB.Queries, c.ID, taskConfigs[repair])
		if err != nil || !ok {
			t.Fatalf("the parts aren't in a bag (%v)", err)
		}
		return progress
	}
	if held() != 100 {
		t.Fatalf("%d parts in the bag", held())
	}
	if _, ok, err := game.taskClaim(t.Context(), c.ID, repair); ok || err != nil {
		t.Fatalf("claimed with 100 of 150 (%v)", err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, parts, 100}}))
	})
	claim, ok, err := game.taskClaim(t.Context(), c.ID, repair)
	if !ok || err != nil {
		t.Fatalf("not claimed with 200 (%v)", err)
	}
	if _, err := game.claimTasks(t.Context(), fakeClient(c.ID), []taskClaimed{claim}, nil); err != nil {
		t.Fatal(err)
	}
	if held() != 50 {
		t.Errorf("%d parts left of 200, the repair takes 150", held())
	}
}
