package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_FlotasSirena_Persiguen (la regla de la
// wiki JP): en A Legend Reenacted (1750001) la flota Sirena (ai 3, ai_mov 2)
// se mueve cada 2 movimientos de la flota, hasta 2 casillas hacia ella, y el
// cliente lo recibe en ai_act_list; con 1 movimiento o en modo de repetición
// no se mueve, y parada sobre la flota (enfrentada) tampoco.
func TestMotor_FlotasSirena_Persiguen(t *testing.T) {
	template := chapterTemplates[1750001]
	if template == nil || len(template.champions) == 0 {
		t.Skip("sin el capítulo 1750001 o sin flotas Sirena")
	}
	nueva := func() (*chapterSession, *protobuf.CHAPTERCELLINFO_P13) {
		session := &chapterSession{template: template}
		session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		sirena := session.info.GetAiList()[0]
		if championPeriod(sirena.GetItemId()) != 2 {
			t.Fatalf("la flota Sirena %d no persigue cada 2: período %d", sirena.GetItemId(), championPeriod(sirena.GetItemId()))
		}
		// la flota en la casilla transitable más lejana de la Sirena
		var lejos chapterGrid
		mejor := -1
		for _, grid := range template.grids {
			if !grid.walkable || session.enemyAt(grid.row, grid.column) != nil {
				continue
			}
			d := int(absDiff(grid.row, sirena.GetPos().GetRow()) + absDiff(grid.column, sirena.GetPos().GetColumn()))
			if d > mejor {
				mejor, lejos = d, grid
			}
		}
		session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(lejos.row, lejos.column)}}
		return session, sirena
	}
	distancia := func(s *chapterSession, c *protobuf.CHAPTERCELLINFO_P13) int {
		g := s.info.MainGroupList[0].GetPos()
		return int(absDiff(g.GetRow(), c.GetPos().GetRow()) + absDiff(g.GetColumn(), c.GetPos().GetColumn()))
	}

	session, sirena := nueva()
	antes := distancia(session, sirena)
	session.info.Round = proto.Uint32(1)
	reply := opReply(nil)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 0 {
		t.Fatalf("con 1 movimiento se movió: %v", reply.GetAiActList())
	}
	session.info.Round = proto.Uint32(2)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 1 {
		t.Fatalf("con 2 movimientos no se movió (distancia %d)", antes)
	}
	act := reply.GetAiActList()[0]
	if n := len(act.GetMovePath()); n == 0 || n > 2 {
		t.Errorf("camino de %d casillas", n)
	}
	if despues := distancia(session, sirena); despues >= antes {
		t.Errorf("no se acercó: %d -> %d", antes, despues)
	}

	repeticion, _ := nueva()
	repeticion.info.LoopFlag = proto.Uint32(1)
	repeticion.info.Round = proto.Uint32(2)
	r2 := opReply(nil)
	repeticion.chaseFleets(r2)
	if len(r2.GetAiActList()) != 0 {
		t.Error("en modo de repetición persiguió")
	}

	enfrentada, s3 := nueva()
	enfrentada.info.MainGroupList[0].Pos = cellPos(s3.GetPos().GetRow(), s3.GetPos().GetColumn())
	enfrentada.info.Round = proto.Uint32(2)
	r3 := opReply(nil)
	enfrentada.chaseFleets(r3)
	if len(r3.GetAiActList()) != 0 {
		t.Error("enfrentada con la flota se movió")
	}
}
