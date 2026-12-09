package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_FleetsSiren_Chase (the JP wiki's rule): in A Legend Reenacted
// (1750001) the Siren fleet (ai 3, ai_mov 2) moves every 2 of the fleet's
// moves, up to 2 cells toward it, and the client receives it in ai_act_list;
// with 1 move or in replay mode it does not move, nor does it when standing
// on the fleet (engaged).
func TestEngine_FleetsSiren_Chase(t *testing.T) {
	template := chapterTemplates[1750001]
	if template == nil || len(template.champions) == 0 {
		t.Skip("no chapter 1750001 or no Siren fleets")
	}
	fresh := func() (*chapterSession, *protobuf.CHAPTERCELLINFO_P13) {
		session := &chapterSession{template: template}
		session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		siren := session.info.GetAiList()[0]
		if championPeriod(siren.GetItemId()) != 2 {
			t.Fatalf("Siren fleet %d does not chase every 2: period %d", siren.GetItemId(), championPeriod(siren.GetItemId()))
		}
		// the fleet on the Siren's farthest walkable cell
		var far chapterGrid
		best := -1
		for _, grid := range template.grids {
			if !grid.walkable || session.enemyAt(grid.row, grid.column) != nil {
				continue
			}
			d := int(absDiff(grid.row, siren.GetPos().GetRow()) + absDiff(grid.column, siren.GetPos().GetColumn()))
			if d > best {
				best, far = d, grid
			}
		}
		session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(far.row, far.column)}}
		return session, siren
	}
	distance := func(s *chapterSession, c *protobuf.CHAPTERCELLINFO_P13) int {
		g := s.info.MainGroupList[0].GetPos()
		return int(absDiff(g.GetRow(), c.GetPos().GetRow()) + absDiff(g.GetColumn(), c.GetPos().GetColumn()))
	}

	session, siren := fresh()
	before := distance(session, siren)
	session.info.Round = proto.Uint32(1)
	reply := opReply(nil)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 0 {
		t.Fatalf("with 1 move it moved: %v", reply.GetAiActList())
	}
	session.info.Round = proto.Uint32(2)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 1 {
		t.Fatalf("with 2 moves it did not move (distance %d)", before)
	}
	act := reply.GetAiActList()[0]
	if n := len(act.GetMovePath()); n == 0 || n > 2 {
		t.Errorf("a path of %d cells", n)
	}
	if after := distance(session, siren); after >= before {
		t.Errorf("it did not get closer: %d -> %d", before, after)
	}

	repeticion, _ := fresh()
	repeticion.info.LoopFlag = proto.Uint32(1)
	repeticion.info.Round = proto.Uint32(2)
	r2 := opReply(nil)
	repeticion.chaseFleets(r2)
	if len(r2.GetAiActList()) != 0 {
		t.Error("in replay mode it chased")
	}

	enfrentada, s3 := fresh()
	enfrentada.info.MainGroupList[0].Pos = cellPos(s3.GetPos().GetRow(), s3.GetPos().GetColumn())
	enfrentada.info.Round = proto.Uint32(2)
	r3 := opReply(nil)
	enfrentada.chaseFleets(r3)
	if len(r3.GetAiActList()) != 0 {
		t.Error("engaged with the fleet it moved")
	}
}
