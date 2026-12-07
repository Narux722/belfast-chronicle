package game

// Pruebas de los premios del plan de alta eficiencia.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// batallaConPlan gana una batalla contra un enemigo común de 1-2 (o el jefe)
// con la salida marcada con los beneficios del plan (o sin ellos) y da el
// SC_40004.
func batallaConPlan(t *testing.T, plan, jefe bool) *protobuf.SC_40004 {
	t.Helper()
	ctx := context.Background()
	game, cid, flota := salidaDePrueba(t, 102, []uint32{101171, 101171}, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	if plan {
		session.info.OperationBuff = []uint32{5, 8, 9, 47, 48}
	}
	var objetivo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			objetivo = cell
			break
		}
	}
	if objetivo == nil {
		t.Fatal("1-2 sin enemigos")
	}
	if jefe {
		setCell(objetivo, attachBoss, session.template.bosses[0], cellFlagActive)
	}
	session.info.MainGroupList[0].Pos = cellPos(objetivo.GetPos().GetRow(), objetivo.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, ShipIdList: flota}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range flota {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = clienteFalso(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	r := primero[*protobuf.SC_40004](t, client, 40004)
	if r.GetResult() != 0 {
		t.Fatalf("CS_40003: %d", r.GetResult())
	}
	return r
}

// TestMotor_Plan_Premios: con el plan (chapter_up 100, extra_drop 1)
// la EXP de las naves y la del capitán son el doble que sin él, el afecto
// también, y SC_40004.extra_drop_info trae una segunda tirada de los drops
// al azar (sin oro ni Specialized Core); sin el plan no hay drops extra.
func TestMotor_Plan_Premios(t *testing.T) {
	sin := batallaConPlan(t, false, true)
	con := batallaConPlan(t, true, true)
	if len(sin.GetShipExpList()) == 0 || len(con.GetShipExpList()) != len(sin.GetShipExpList()) {
		t.Fatalf("ship_exp_list: %d y %d", len(sin.GetShipExpList()), len(con.GetShipExpList()))
	}
	for i := range sin.GetShipExpList() {
		if a, b := sin.GetShipExpList()[i].GetExp(), con.GetShipExpList()[i].GetExp(); b != 2*a {
			t.Errorf("EXP de la nave %d: %d sin el plan, %d con él (el doble)", i, a, b)
		}
	}
	if a, b := sin.GetPlayerExp(), con.GetPlayerExp(); b != 2*a {
		t.Errorf("EXP del capitán: %d sin el plan, %d con él (el doble)", a, b)
	}
	if len(sin.GetExtraDropInfo()) != 0 {
		t.Errorf("sin el plan hay drops extra: %v", sin.GetExtraDropInfo())
	}
	if len(con.GetExtraDropInfo()) == 0 {
		t.Error("con el plan no hay drops extra (el jefe de 1-2 siempre tira algo)")
	}
	for _, d := range con.GetExtraDropInfo() {
		if d.GetType() == dropTypeResource && d.GetId() == ResourceGold || d.GetType() == dropTypeVItem && d.GetId() == vitemSpecializedCore {
			t.Errorf("drop extra fijo: %v (solo los al azar se sortean de nuevo)", d)
		}
	}
}

// TestMotor_Plan_Afecto: chapter_up dobla el afecto ganado, con el
// tope del afecto.
func TestMotor_Plan_Afecto(t *testing.T) {
	ships := battleShips{
		exps:    []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(1), Intimacy: proto.Uint32(maxIntimacy + 6)}, {ShipId: proto.Uint32(2), Intimacy: proto.Uint32(maxIntimacy)}},
		updated: nil,
	}
	ships.updated = append(ships.updated, dbShip(1, 5006), dbShip(2, maxIntimacy))
	raiseAffinity(&ships, 2)
	if ships.exps[0].GetIntimacy() != maxIntimacy+12 || ships.updated[0].Intimacy != 5012 {
		t.Errorf("afecto con el plan: %d / %d (el doble de 6)", ships.exps[0].GetIntimacy(), ships.updated[0].Intimacy)
	}
	if ships.exps[1].GetIntimacy() != maxIntimacy || ships.updated[1].Intimacy != maxIntimacy {
		t.Errorf("una nave sin afecto ganado: %d / %d", ships.exps[1].GetIntimacy(), ships.updated[1].Intimacy)
	}
}

// dbShip es una nave con su afecto.
func dbShip(id, intimacy uint32) db.Ship { return db.Ship{ID: id, Intimacy: intimacy} }
