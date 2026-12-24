package game

// The map's retreat: finishing a won sortie
// (ChapterLevelData:UpdateProgressOnRetreat) adds progress_boss to the
// progress up to 100, counts the victory of the total and of the day and,
// when the stage was already at 100, one more pass; a sortie without a win
// counts nothing; removing one fleet of several removes only it.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// stageByBosses is the first stage won by defeated bosses (condition 1) and
// that adds progress per boss, with how many bosses it asks for.
func stageByBosses(t *testing.T) (uint32, uint32) {
	t.Helper()
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
		template := chapterTemplates[id]
		if template.progressBoss == 0 {
			continue
		}
		for _, c := range template.winConditions {
			if c.kind == 1 && c.param > 0 {
				return id, c.param
			}
		}
	}
	t.Fatal("no stage is won by defeated bosses")
	return 0, 0
}

// TestEngine_Map_RetreatWon: each won sortie adds progress_boss (up to 100)
// and a victory of the total and of the day; from 100, also a pass.
func TestEngine_Map_RetreatWon(t *testing.T) {
	id, bosses := stageByBosses(t)
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	ctx := context.Background()
	step := chapterTemplates[id].progressBoss
	expected, passes := uint32(0), uint32(0)
	for attempt := uint32(1); attempt <= 100/step+2; attempt++ {
		if expected >= 100 {
			passes++
		}
		expected = min(expected+step, 100)
		session := mapBuilt(t, id)
		for i := range bosses { // the bosses, defeated (Chapter:CheckChapterWin)
			session.info.CellList = append(session.info.CellList, &protobuf.CHAPTERCELLINFO_P13{
				Pos: cellPos(99, i), ItemType: proto.Uint32(attachBoss), ItemFlag: proto.Uint32(cellFlagDisabled)})
		}
		if !session.won() {
			t.Fatalf("stage %d with %d bosses defeated is not won", id, bosses)
		}
		if err := game.retreat(ctx, fakeClient(cmd), session, 0, false); err != nil {
			t.Fatal(err)
		}
		p, err := chapterProgress(ctx, game.DB.Queries, cmd, id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Progress != expected || p.DefeatCount != attempt || p.TodayDefeatCount != attempt || p.PassCount != passes {
			t.Fatalf("sortie %d: progress %d (%d), wins %d/%d (%d), passes %d (%d)", attempt, p.Progress, expected, p.DefeatCount, p.TodayDefeatCount, attempt, p.PassCount, passes)
		}
	}
}

// TestEngine_Map_RetreatWithoutWin: retreating without winning adds no
// progress or victories; removing one of two fleets leaves the other on the map.
func TestEngine_Map_RetreatWithoutWin(t *testing.T) {
	id, _ := stageByBosses(t)
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	ctx := context.Background()

	session := mapBuilt(t, id)
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{fleetOfTest(1, 1), fleetOfTest(2, 2)}
	if err := game.retreat(ctx, fakeClient(cmd), session, 2, false); err != nil {
		t.Fatal(err)
	}
	if got := session.info.GetMainGroupList(); len(got) != 1 || got[0].GetId() != 1 {
		t.Errorf("removing fleet 2 left %v", got)
	}
	// the submarines, all sunk, with one fleet on the map: the sortie goes on
	session.info.SubmarineGroupList = []*protobuf.GROUPINCHAPTER_P13{fleetOfTest(11, 3)}
	if err := game.retreat(ctx, fakeClient(cmd), session, 11, false); err != nil {
		t.Fatal(err)
	}
	if got := session.info; len(got.GetSubmarineGroupList()) != 0 || len(got.GetMainGroupList()) != 1 {
		t.Errorf("removing the submarines left %v and %v", got.GetMainGroupList(), got.GetSubmarineGroupList())
	}
	if _, err := game.DB.GetChapterState(ctx, cmd); err != nil {
		t.Errorf("removing the submarines ended the sortie: %v", err)
	}

	if session.won() {
		t.Fatal("the freshly built sortie is already won")
	}
	if err := game.retreat(ctx, fakeClient(cmd), session, 0, false); err != nil {
		t.Fatal(err)
	}
	p, err := chapterProgress(ctx, game.DB.Queries, cmd, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Progress != 0 || p.DefeatCount != 0 || p.TodayDefeatCount != 0 {
		t.Errorf("retreat without winning: progress %d, victories %d/%d", p.Progress, p.DefeatCount, p.TodayDefeatCount)
	}
}

// fleetOfTest is a map fleet with the fields the protocol requires.
func fleetOfTest(id, col uint32) *protobuf.GROUPINCHAPTER_P13 {
	zero := func() *uint32 { return proto.Uint32(0) }
	return &protobuf.GROUPINCHAPTER_P13{Id: proto.Uint32(id), Pos: cellPos(1, col), StartPos: cellPos(1, col),
		StepCount: zero(), Bullet: zero(), MoveStepDown: zero(), KillCount: zero(), FleetId: proto.Uint32(id), VisionLv: zero()}
}
