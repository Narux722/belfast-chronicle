package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_CluesOfPuzzleInMap: with Golden Awakening (5267) open, 1-2, 2-2,
// 1-4 and 2-4 bring their clue's box while it is not owned; opening it gives
// the clue (a virtual item), which is placed with cmd 2. Completing (cmd 1)
// gives Prototype Bulin MKII's skin.
func TestEngine_CluesOfPuzzleInMap(t *testing.T) {
	openTestActivity(t, 5267, activityTypePuzzle)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	chapterMap := func(chapter uint32) *chapterSession {
		t.Helper()
		session := &chapterSession{template: chapterTemplateFor(chapter, false)}
		session.info = newChapter(session.template, sortieFleets{}, uint32(time.Now().Unix()))
		if err := placePuzzleClues(ctx, game.DB.Queries, c.ID, session, time.Now()); err != nil {
			t.Fatal(err)
		}
		return session
	}
	// another puzzle open in the data's rotation has clue boxes of its own on
	// the same stages (5879, in r10, on 1-4 and 2-4): only this one's count
	mine := map[uint32]bool{}
	for _, clue := range puzzleClueRows()[5267].Clues {
		mine[clue.Box] = true
	}
	theBox := func(s *chapterSession) uint32 {
		for _, cell := range s.info.CellList {
			if cell.GetItemType() == attachBox && mine[cell.GetItemId()] {
				return cell.GetItemId()
			}
		}
		return 0
	}
	if theBox(chapterMap(101)) != 0 {
		t.Error("1-1 brings a clue box")
	}
	for _, p := range []struct{ chapter, clue uint32 }{{102, 60471}, {202, 60473}, {104, 60475}, {204, 60477}} {
		box := theBox(chapterMap(p.chapter))
		drops := puzzleClueDrops(box)
		if box == 0 || len(drops) != 1 || drops[0].GetType() != dropTypeVItem || drops[0].GetId() != p.clue {
			t.Errorf("chapter %d: box %d gives %v, expected clue %d", p.chapter, box, drops, p.clue)
			continue
		}
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(2), Arg1: proto.Uint32(p.clue)}).GetResult(); r != 0 {
			t.Errorf("placing clue %d: result %d", p.clue, r)
		}
		if theBox(chapterMap(p.chapter)) != 0 {
			t.Errorf("chapter %d: the box comes back with the clue already owned", p.chapter)
		}
	}
	for _, p := range []uint32{60472, 60474, 60476, 60478, 60479, 60480, 60481} {
		if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(2), Arg1: proto.Uint32(p)}).GetResult(); r != 0 {
			t.Fatalf("placing the screen clue %d: result %d", p, r)
		}
	}
	end := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(1)})
	if end.GetResult() != 0 || len(end.GetAwardList()) != 1 || end.GetAwardList()[0].GetType() != 7 || end.GetAwardList()[0].GetId() != 100011 {
		t.Errorf("completing: result %d, rewards %v", end.GetResult(), end.GetAwardList())
	}
}

// TestEngine_DepotEggShowsItsPrize: Veritas Academy's easter eggs (51413). The
// Depot's one answers with the item it found: the screen scrolls to the first
// award, and without one it stays loading. The others show nothing.
func TestEngine_DepotEggShowsItsPrize(t *testing.T) {
	openTestActivity(t, 51413, activityTypePuzzle)
	const depot, memories, toy = 68772, 68774, 81471
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	find := func(piece uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(51413), Cmd: proto.Uint32(puzzleActivate), Arg1: proto.Uint32(piece)})
	}
	reply := find(depot)
	if reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != toy {
		t.Fatalf("the Depot's egg: result %d, %v", reply.GetResult(), reply.GetAwardList())
	}
	if n := amountItem(t, game, c.ID, toy); n != 1 {
		t.Errorf("%d toys in the bag", n)
	}
	if reply := find(memories); reply.GetResult() != 0 || len(reply.GetAwardList()) != 0 {
		t.Errorf("the Memories' egg: result %d, %v", reply.GetResult(), reply.GetAwardList())
	}
	if find(depot).GetResult() == 0 {
		t.Error("gave the toy twice")
	}
}

// TestEngine_TheFourPawsGiveTheirReward: finding the four and claiming gives the
// Guardian's Heart (91420), once, and not before.
func TestEngine_TheFourPawsGiveTheirReward(t *testing.T) {
	openTestActivity(t, 51413, activityTypePuzzle)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	do := func(cmd, piece uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(51413), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(piece)})
	}
	for _, paw := range []uint32{68771, 68772, 68773} {
		do(puzzleActivate, paw)
	}
	if do(puzzleComplete, 0).GetResult() == 0 {
		t.Error("claimed with three")
	}
	do(puzzleActivate, 68774)
	reply := do(puzzleComplete, 0)
	if reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 {
		t.Fatalf("claiming: result %d, %v", reply.GetResult(), reply.GetAwardList())
	}
	if got := reply.GetAwardList()[0]; got.GetType() != dropTypeEquip || got.GetId() != 91420 || got.GetNumber() != 1 {
		t.Errorf("gave %v", got)
	}
	if do(puzzleComplete, 0).GetResult() == 0 {
		t.Error("claimed twice")
	}
}
