package game

// Oleadas por batalla y misil en área (wiki JP 効率的な海域攻略 y notas oficiales JP del 2022-01-27).

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapaArmado es la sesión de una salida recién armada, como la arma la salida.
func mapaArmado(t *testing.T, id uint32) *chapterSession {
	t.Helper()
	template := chapterTemplates[id]
	if template == nil {
		t.Fatalf("sin plantilla %d", id)
	}
	session := &chapterSession{template: template, info: newChapter(template, sortieFleets{}, 0)}
	session.startWaves()
	return session
}

// enemigosDelMapa cuenta los enemigos puestos en casillas de enemigo y de
// élite: los que siguen en pie y todos.
func enemigosDelMapa(session *chapterSession) (enPie, todos int) {
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy {
			todos++
			if cell.GetItemFlag() != cellFlagDisabled {
				enPie++
			}
		}
	}
	return
}

// ganarContra gana la batalla contra un enemigo en pie, como battle.go.
func ganarContra(t *testing.T, session *chapterSession) {
	t.Helper()
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy && cell.GetItemFlag() != cellFlagDisabled {
			session.mapFleetBattleWon(cell)
			cell.ItemFlag = protoU32(cellFlagDisabled)
			return
		}
	}
	t.Fatal("no hay enemigo en pie")
}

func protoU32(v uint32) *uint32 { return &v }

// TestMotor_Mapa_OleadaTrasCadaBatalla: en 2-1 (enemy_refresh 2, 2, 2) la
// oleada n llega después de la n-ésima batalla ganada aunque quede en pie un
// enemigo de la anterior: 2 al empezar, 2 más tras la primera, 2 más tras la
// segunda; después, nada más (la tabla de la wiki JP para 2-1).
func TestMotor_Mapa_OleadaTrasCadaBatalla(t *testing.T) {
	session := mapaArmado(t, 201)
	if enPie, todos := enemigosDelMapa(session); enPie != 2 || todos != 2 {
		t.Fatalf("al empezar: %d en pie de %d (2)", enPie, todos)
	}
	ganarContra(t, session)
	if got := len(session.spawnWave()); got != 2 {
		t.Errorf("tras la 1.ª batalla llegaron %d (2), con uno de la oleada 0 en pie", got)
	}
	if enPie, todos := enemigosDelMapa(session); enPie != 3 || todos != 4 {
		t.Errorf("tras la 1.ª: %d en pie de %d (3 de 4)", enPie, todos)
	}
	if got := len(session.spawnWave()); got != 0 {
		t.Errorf("sin otra batalla llegaron %d (0)", got)
	}
	ganarContra(t, session)
	if got := len(session.spawnWave()); got != 2 {
		t.Errorf("tras la 2.ª batalla llegaron %d (2)", got)
	}
	ganarContra(t, session)
	if got := len(session.spawnWave()); got != 0 {
		t.Errorf("tras la 3.ª batalla llegaron %d: no quedan oleadas", got)
	}
	if _, todos := enemigosDelMapa(session); todos != 6 {
		t.Errorf("en total %d (6, la suma de enemy_refresh)", todos)
	}
}

// TestMotor_Mapa_EliteSinCasilla: 4-1 (enemy_refresh 2, 2, 1, 1;
// elite_refresh 1, 0, 0) no tiene casillas de élite: la oleada 0 cuenta como
// puesta y la primera batalla trae la oleada 1, no la 0 otra vez.
func TestMotor_Mapa_EliteSinCasilla(t *testing.T) {
	session := mapaArmado(t, 401)
	ganarContra(t, session)
	session.spawnWave()
	if n, _ := session.marker(markWaves); n != 2 {
		t.Errorf("oleadas puestas %d (2)", n)
	}
	// una salida de antes de los marcadores lo cuenta por las casillas
	session.ambushed = nil
	if got := session.wavesPlaced(); got != 2 {
		t.Errorf("deducidas %d oleadas (2): la élite sin casilla no cuenta", got)
	}
	if got := session.mapFleetBattles(); got != 1 {
		t.Errorf("deducidas %d batallas (1)", got)
	}
}

// TestMotor_Mapa_MisilEnArea: el misil daña a cada flota del 3×3 alrededor de
// la casilla, una vez por flota, nunca al jefe ni fuera del área. Cuánto
// daña no tiene fuente oficial: lo dice el punto de extensión, que acá pone
// la prueba.
func TestMotor_Mapa_MisilEnArea(t *testing.T) {
	oficial(t)
	conVariable(t, &missileDamageExt, func() uint32 { return fullHP / 10 })
	session := mapaArmado(t, 201)
	for _, cell := range session.info.CellList {
		setCell(cell, attachNone, 0, 0)
	}
	en := func(r, c, kind uint32) *protobuf.CHAPTERCELLINFO_P13 {
		cell := session.cell(r, c)
		if cell == nil {
			t.Fatalf("sin casilla %d,%d", r, c)
		}
		setCell(cell, kind, 1, cellFlagActive)
		return cell
	}
	var celdas [][2]uint32
	for _, cell := range session.info.CellList {
		celdas = append(celdas, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
	}
	// un centro con sus ocho vecinas y una casilla a dos de distancia
	var centro [2]uint32
	hay := map[[2]uint32]bool{}
	for _, p := range celdas {
		hay[p] = true
	}
	encontrado := false
	for _, p := range celdas {
		if p[0] == 0 || p[1] < 1 {
			continue
		}
		if hay[[2]uint32{p[0] - 1, p[1] - 1}] && hay[[2]uint32{p[0] + 1, p[1] + 1}] && hay[[2]uint32{p[0], p[1] + 2}] && hay[[2]uint32{p[0] - 1, p[1]}] {
			centro, encontrado = p, true
			break
		}
	}
	if !encontrado {
		t.Skip("2-1 sin un 3×3 completo")
	}
	r, c := centro[0], centro[1]
	diagonal := en(r-1, c-1, attachEnemy)
	lado := en(r+1, c+1, attachEnemy)
	jefe := en(r-1, c, attachBoss)
	lejos := en(r, c+2, attachEnemy)
	got := session.missileStrike(r, c).GetAiActList()[0].GetMapUpdate()
	if len(got) != 2 {
		t.Errorf("el misil dañó %d flotas (2: las dos del 3×3)", len(got))
	}
	if diagonal.GetItemData() == 0 || lado.GetItemData() == 0 {
		t.Error("una flota del 3×3 quedó sin daño")
	}
	if jefe.GetItemData() != 0 || lejos.GetItemData() != 0 {
		t.Error("dañó al jefe o a una flota fuera del 3×3")
	}
	antes := diagonal.GetItemData()
	if again := session.missileStrike(r, c).GetAiActList()[0].GetMapUpdate(); len(again) != 0 || diagonal.GetItemData() != antes {
		t.Errorf("un segundo misil dañó otra vez a las mismas flotas: %d", len(again))
	}
}
