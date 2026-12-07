package game

// La retirada del mapa: terminar una salida ganada
// (ChapterLevelData:UpdateProgressOnRetreat) suma progress_boss al progreso
// hasta 100, cuenta la victoria del total y del día y, cuando la etapa ya
// estaba al 100, una pasada más; una salida sin ganar no cuenta nada; sacar
// una flota de varias solo la saca a ella.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// etapaPorJefes es la primera etapa que se gana por jefes derrotados
// (condición 1) y suma progreso por jefe, con cuántos jefes pide.
func etapaPorJefes(t *testing.T) (uint32, uint32) {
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
	t.Fatal("ninguna etapa se gana por jefes derrotados")
	return 0, 0
}

// TestMotor_Mapa_RetiradaGanada: cada salida ganada suma progress_boss (hasta
// 100) y una victoria del total y del día; desde el 100, también una pasada.
func TestMotor_Mapa_RetiradaGanada(t *testing.T) {
	id, jefes := etapaPorJefes(t)
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	ctx := context.Background()
	paso := chapterTemplates[id].progressBoss
	esperado, pasadas := uint32(0), uint32(0)
	for vez := uint32(1); vez <= 100/paso+2; vez++ {
		if esperado >= 100 {
			pasadas++
		}
		esperado = min(esperado+paso, 100)
		session := mapaArmado(t, id)
		for i := range jefes { // los jefes, derrotados (Chapter:CheckChapterWin)
			session.info.CellList = append(session.info.CellList, &protobuf.CHAPTERCELLINFO_P13{
				Pos: cellPos(99, i), ItemType: proto.Uint32(attachBoss), ItemFlag: proto.Uint32(cellFlagDisabled)})
		}
		if !session.won() {
			t.Fatalf("etapa %d con %d jefes derrotados no está ganada", id, jefes)
		}
		if err := game.retreat(ctx, clienteFalso(cmd), session, 0, false); err != nil {
			t.Fatal(err)
		}
		p, err := chapterProgress(ctx, game.DB.Queries, cmd, id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Progress != esperado || p.DefeatCount != vez || p.TodayDefeatCount != vez || p.PassCount != pasadas {
			t.Fatalf("salida %d: progreso %d (%d), victorias %d/%d (%d), pasadas %d (%d)", vez, p.Progress, esperado, p.DefeatCount, p.TodayDefeatCount, vez, p.PassCount, pasadas)
		}
	}
}

// TestMotor_Mapa_RetiradaSinGanar: retirarse sin ganar no suma progreso ni
// victorias; sacar una de dos flotas deja la otra en el mapa.
func TestMotor_Mapa_RetiradaSinGanar(t *testing.T) {
	id, _ := etapaPorJefes(t)
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	ctx := context.Background()

	session := mapaArmado(t, id)
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{flotaDePrueba(1, 1), flotaDePrueba(2, 2)}
	if err := game.retreat(ctx, clienteFalso(cmd), session, 2, false); err != nil {
		t.Fatal(err)
	}
	if got := session.info.GetMainGroupList(); len(got) != 1 || got[0].GetId() != 1 {
		t.Errorf("sacar la flota 2 dejó %v", got)
	}

	if session.won() {
		t.Fatal("la salida recién armada ya está ganada")
	}
	if err := game.retreat(ctx, clienteFalso(cmd), session, 0, false); err != nil {
		t.Fatal(err)
	}
	p, err := chapterProgress(ctx, game.DB.Queries, cmd, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Progress != 0 || p.DefeatCount != 0 || p.TodayDefeatCount != 0 {
		t.Errorf("retirada sin ganar: progreso %d, victorias %d/%d", p.Progress, p.DefeatCount, p.TodayDefeatCount)
	}
}

// flotaDePrueba es una flota del mapa con los campos que el protocolo exige.
func flotaDePrueba(id, columna uint32) *protobuf.GROUPINCHAPTER_P13 {
	cero := func() *uint32 { return proto.Uint32(0) }
	return &protobuf.GROUPINCHAPTER_P13{Id: proto.Uint32(id), Pos: cellPos(1, columna), StartPos: cellPos(1, columna),
		StepCount: cero(), Bullet: cero(), MoveStepDown: cero(), KillCount: cero(), FleetId: proto.Uint32(id), VisionLv: cero()}
}
