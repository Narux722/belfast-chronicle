package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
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

// harbourMoves plays the enemy's side of n moves of the player's, whose
// fleets stay where they started.
func harbourMoves(session *chapterSession, n int) []*protobuf.AI_ACT_P13 {
	var acts []*protobuf.AI_ACT_P13
	for range n {
		session.info.Round = proto.Uint32(session.info.GetRound() + 1)
		reply := opReply(nil)
		session.chaseFleets(reply)
		acts = append(acts, reply.GetAiActList()...)
		session.info.Round = proto.Uint32(session.info.GetRound() + 1)
	}
	return acts
}

// TestEngine_Map_HarbourRaided: on every harbour stage the enemy fleets that
// go to the harbour get there, take HP off it, 3 the ones of damage_by_id and
// 1 the others, and as many come in their place; the acts are the ones the
// client can play. In Clearing Mode nothing moves.
func TestEngine_Map_HarbourRaided(t *testing.T) {
	official(t)
	for _, id := range slices.Sorted(maps.Keys(harbourStages())) {
		if chapterTemplates[id] == nil {
			continue
		}
		session, row := stageLaidOut(t, id, false), harbourStages()[id]
		port := session.harbourCell()
		if port == nil {
			t.Errorf("%d: no harbour on the map", id)
			continue
		}
		// the player's fleets out of the way, and the guns, which may leave no
		// squadron
		session.info.MainGroupList = nil
		for _, cell := range session.info.GetCellList() {
			if cell.GetItemType() == attachLandBase && landBases()[cell.GetItemId()].Type == landBaseAntiAir {
				cell.ItemFlag = proto.Uint32(cellFlagDisabled)
			}
		}
		hp, raids := session.info.GetChapterHp(), 0
		for range 40 {
			before := len(session.info.GetAiList())
			for _, act := range harbourMoves(session, 1) {
				if act.GetHpDel() == 0 {
					continue
				}
				raids++
				if !proto.Equal(act.GetAiPos(), port.GetPos()) || !proto.Equal(act.GetTargetPos(), port.GetPos()) || act.GetHpDel() != 1 && act.GetHpDel() != 3 {
					t.Errorf("%d: the harbour's act %v", id, act)
				}
				if len(act.GetMapUpdate()) != row.Refresh || act.GetMapUpdate()[0].GetItemType() != attachChampion || !slices.Contains(row.Reinforce, act.GetMapUpdate()[0].GetItemId()) {
					t.Errorf("%d: in its place %v", id, act.GetMapUpdate())
				}
				hp -= min(hp, act.GetHpDel())
			}
			if session.info.GetChapterHp() != hp || len(session.info.GetAiList()) > before {
				t.Fatalf("%d: %d HP left (%d), %d fleets of %d", id, session.info.GetChapterHp(), hp, len(session.info.GetAiList()), before)
			}
			if hp == 0 {
				break
			}
		}
		if raids == 0 {
			t.Errorf("%d: nobody got to the harbour", id)
		}
		if chapterLoopTemplates[id] == nil {
			continue
		}
		clearing := stageLaidOut(t, id, true)
		if acts := harbourMoves(clearing, 12); len(acts) != 0 || clearing.info.GetChapterHp() != row.HP {
			t.Errorf("%d in Clearing Mode: %d acts, %d HP", id, len(acts), clearing.info.GetChapterHp())
		}
	}
}

// TestEngine_Map_HarbourGun: a gun of Empyreal Tragicomedy shoots down the
// squadron in its range and needs 3 turns after it.
func TestEngine_Map_HarbourGun(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 2100162, false)
	session.info.AiList = nil
	for range 3 {
		session.addChampion(6, 6, 1250231) // next to the gun on (7, 7)
	}
	session.addChampion(2, 2, 1250231) // out of its range
	var turns []uint32
	for range 8 {
		for _, act := range session.fireGuns() {
			if len(act.GetMapUpdate()) != 1 || act.GetAiPos().GetRow() != 7 || act.GetTargetPos().GetRow() != 6 {
				t.Errorf("the gun's act %v", act)
			}
			turns = append(turns, session.info.GetRound()/2)
		}
		session.info.Round = proto.Uint32(session.info.GetRound() + 2)
	}
	if !slices.Equal(turns, []uint32{0, 3, 6}) || len(session.info.GetAiList()) != 1 {
		t.Errorf("it shoots on turns %v and leaves %d fleets", turns, len(session.info.GetAiList()))
	}
}

// TestEngine_Map_HarbourPrize: what is left of the harbour pays score's
// marks, and a harbour that was hit down to 0 stays lost.
func TestEngine_Map_HarbourPrize(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1920004, false)
	for hp, want := range map[uint32]uint32{8: 20, 7: 8, 4: 8, 3: 0, 1: 0, 0: 0} {
		session.info.ChapterHp = proto.Uint32(hp)
		got := uint32(0)
		for _, drop := range session.harbourPrize() {
			got += drop.GetNumber()
		}
		if got != want {
			t.Errorf("%d HP left pays %d (%d)", hp, got, want)
		}
	}
	session.info.ChapterHp = proto.Uint32(0)
	session.setMarker(markHarbour, 1)
	if session.mendHarbour(); session.info.GetChapterHp() != 0 {
		t.Errorf("a harbour destroyed comes back with %d HP", session.info.GetChapterHp())
	}
}
