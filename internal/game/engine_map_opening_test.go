package game

// The opening battle of the support submarines (16-1, 16-2).

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_OpeningBattleOnce: the opening battle is over once its score
// is told, fought or not: the reply and the sortie carry the flag the client
// looks for (StatusSupportSubmarineFinish), once.
func TestEngine_Map_OpeningBattleOnce(t *testing.T) {
	official(t)
	for _, id := range []uint32{1601, 1602} {
		for _, support := range []bool{false, true} {
			session := stageLaidOut(t, id, false)
			score := uint32(scoreC)
			if support {
				score = scoreS
				session.info.SupportGroupList = []*protobuf.GROUPINCHAPTER_P13{newGroup(&protobuf.TEAM_INFO{ShipList: []uint32{3}}, supportGroupID, cellPos(0, 0), 0)}
			}
			if slices.Contains(session.info.GetExtraFlagList(), flagOpeningDone) {
				t.Fatalf("%d: the map opens with its opening battle done", id)
			}
			if got := session.subStrike(score).GetAddFlagList(); !slices.Equal(got, []uint32{flagOpeningDone}) {
				t.Errorf("%d support %v: add_flag_list %v", id, support, got)
			}
			if got := session.subStrike(score).GetAddFlagList(); len(got) != 0 {
				t.Errorf("%d support %v: told twice, %v", id, support, got)
			}
			if got := session.info.GetExtraFlagList(); !slices.Equal(got, []uint32{flagOpeningDone}) {
				t.Errorf("%d support %v: the sortie keeps the flags %v", id, support, got)
			}
		}
	}
}

// TestEngine_Map_OpeningBossSunk: sinking the opening battle's boss (S) takes
// one battle off the ones the stage's boss asks for: 5 instead of 6 (the EN
// and CN wikis); with an A, or without the support fleet, 6.
func TestEngine_Map_OpeningBossSunk(t *testing.T) {
	official(t)
	for _, opening := range []struct {
		support bool
		score   uint32
		battles int
	}{{true, scoreS, 5}, {true, scoreS - 1, 6}, {false, scoreC, 6}, {false, scoreS, 6}} {
		session := stageLaidOut(t, 1601, false)
		if opening.support {
			session.info.SupportGroupList = []*protobuf.GROUPINCHAPTER_P13{newGroup(&protobuf.TEAM_INFO{ShipList: []uint32{3}}, supportGroupID, cellPos(0, 0), 0)}
		}
		session.subStrike(opening.score)
		if kills := session.info.GetKillCount(); kills != 0 {
			t.Errorf("the opening battle counts as %d of the sortie's", kills)
		}
		for battle := 1; ; battle++ {
			standing := escortCells(session)
			if len(standing) == 0 {
				t.Fatalf("score %d: nothing left to fight after %d battles", opening.score, battle-1)
			}
			beatCell(t, session, session.info.MainGroupList[0], standing[0][0], standing[0][1])
			if _, there := session.bossCell(); there {
				if battle != opening.battles {
					t.Errorf("support %v, score %d: the boss after %d battles (%d)", opening.support, opening.score, battle, opening.battles)
				}
				break
			}
		}
	}
	// kept with the sortie
	session := stageLaidOut(t, 1601, false)
	session.info.SupportGroupList = []*protobuf.GROUPINCHAPTER_P13{newGroup(&protobuf.TEAM_INFO{ShipList: []uint32{3}}, supportGroupID, cellPos(0, 0), 0)}
	session.subStrike(scoreS)
	session.info.KillCount = proto.Uint32(5)
	reloaded := &chapterSession{template: session.template, info: session.info, ambushed: session.ambushed}
	if reloaded.spawnBoss() == nil {
		t.Error("the sortie loaded again forgets the opening boss was sunk")
	}
}
