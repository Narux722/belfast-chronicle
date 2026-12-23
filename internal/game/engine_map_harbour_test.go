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
					if act.TargetPos == nil {
						before += len(act.GetMapUpdate()) // one Illustrious launched
					}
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

// TestEngine_Map_HarbourSquadrons: Illustrious stands among the AI fleets of A2
// and C2 of Empyreal Tragicomedy, where no fleet goes; every second friendly
// move a squadron comes out next to her, with the boss on the map too, and none
// in Clearing Mode. She keeps nobody waiting for the boss.
func TestEngine_Map_HarbourSquadrons(t *testing.T) {
	official(t)
	for _, id := range []uint32{2100162, 2100172} {
		for _, loop := range []bool{false, true} {
			session := stageLaidOut(t, id, loop)
			at := slices.IndexFunc(session.info.GetAiList(), untouchable)
			if at < 0 {
				t.Errorf("%d (loop %v): she isn't there: %v", id, loop, session.info.GetAiList())
				continue
			}
			lair := session.info.GetAiList()[at].GetPos()
			if left := session.championsLeft(); left != len(session.info.GetAiList())-1 {
				t.Errorf("%d (loop %v): %d fleets left of %d", id, loop, left, len(session.info.GetAiList()))
			}
			if !session.blocked(lair.GetRow(), lair.GetColumn()) {
				t.Errorf("%d (loop %v): a fleet can go onto her", id, loop)
			}
			for _, boss := range []bool{false, true} {
				if boss {
					session.info.KillCount = proto.Uint32(session.template.bossRefresh)
					if session.spawnBoss() == nil {
						t.Fatalf("%d (loop %v): no boss", id, loop)
					}
				}
				for move := 1; move <= 6; move++ {
					// alone with her: the harbour isn't what is looked at
					session.info.AiList = slices.DeleteFunc(session.info.AiList, func(fleet *protobuf.CHAPTERCELLINFO_P13) bool { return !untouchable(fleet) })
					acts := harbourMoves(session, 1)
					if want := !loop && move%2 == 0; !want {
						if len(acts) != 0 {
							t.Errorf("%d (loop %v), move %d: %v", id, loop, move, acts)
						}
						continue
					}
					if len(acts) != 1 || !proto.Equal(acts[0].GetAiPos(), lair) || len(acts[0].GetMovePath()) != 0 || len(acts[0].GetMapUpdate()) != 1 {
						t.Fatalf("%d, move %d: %v", id, move, acts)
					}
					squadron := acts[0].GetMapUpdate()[0]
					if expeditionTemplates[squadron.GetItemId()].Type != expeditionTypeAir || squadron.GetItemType() != attachChampion || absDiff(squadron.GetPos().GetRow(), lair.GetRow())+absDiff(squadron.GetPos().GetColumn(), lair.GetColumn()) != 1 {
						t.Errorf("%d, move %d: %v next to %v", id, move, squadron, lair)
					}
				}
			}
		}
	}
}

// TestEngine_Map_SquadronPace: an air squadron goes two cells with each friendly
// move, and the other fleets that go for a harbour one.
func TestEngine_Map_SquadronPace(t *testing.T) {
	official(t)
	for expedition, want := range map[uint32]int{1250231: 2, 1250241: 2, 1250831: 2, 1250841: 2, 1250101: 1, 1250109: 1} {
		if got := chaseSteps(expedition); got != want {
			t.Errorf("%d: %d cells", expedition, got)
		}
	}
	session := stageLaidOut(t, 2100172, false)
	session.info.AiList, session.info.MainGroupList = nil, nil
	session.addChampion(2, 4, 1250831)
	acts := harbourMoves(session, 1)
	if len(acts) != 1 || len(acts[0].GetMovePath()) != 2 {
		t.Errorf("the squadron: %v", acts)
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
