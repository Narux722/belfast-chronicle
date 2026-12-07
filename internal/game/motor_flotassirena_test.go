package game

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_FlotasSirena_PrimeraOleada: A Legend Reenacted (1750001,
// ai_refresh [1]; la wiki EN: SirenSpawnOrder 1) empieza con una flota Sirena
// en una casilla de tipo 12, sacada de ai_expedition_list. Una flota parada
// encima pelea contra ella, el camino termina en ella y, ganada, deja de
// contar entre los enemigos que quedan.
func TestMotor_FlotasSirena_PrimeraOleada(t *testing.T) {
	template := chapterTemplates[1750001]
	if template == nil || len(template.champions) == 0 {
		t.Skip("sin el capítulo 1750001 o sin flotas Sirena")
	}
	session := &chapterSession{template: template}
	session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	if got := len(session.info.GetAiList()); got != 1 {
		t.Fatalf("flotas Sirena al empezar: %d (ai_refresh %v)", got, template.aiRefresh)
	}
	sirena := session.info.GetAiList()[0]
	if sirena.GetItemType() != attachChampion || sirena.GetItemFlag() != cellFlagActive || !slices.Contains(template.champions, sirena.GetItemId()) {
		t.Fatalf("la flota Sirena: %v", sirena)
	}
	enGrilla := false
	for _, grid := range template.grids {
		if grid.kind == gridChampion && grid.row == sirena.GetPos().GetRow() && grid.column == sirena.GetPos().GetColumn() {
			enGrilla = true
		}
	}
	if !enGrilla {
		t.Errorf("la flota Sirena no está en una casilla de tipo 12: %v", sirena.GetPos())
	}
	antes := session.enemiesLeft()
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(sirena.GetPos().GetRow(), sirena.GetPos().GetColumn())}}
	if got := session.battleCell(sirena.GetItemId()); got != sirena {
		t.Errorf("la batalla no es contra la flota Sirena: %v", got)
	}
	sirena.ItemFlag = proto.Uint32(cellFlagDisabled) // la victoria (handleFinishStage)
	if session.champion(sirena.GetPos().GetRow(), sirena.GetPos().GetColumn()) != nil || session.enemiesLeft() != antes-1 {
		t.Errorf("ganada, la flota Sirena sigue contando: quedan %d (antes %d)", session.enemiesLeft(), antes)
	}
}

// TestMotor_FlotasSirena_PorOleada: un mapa con ai_refresh [2, 0, 1]
// trae dos flotas Sirena con la primera oleada y una más con la tercera, que
// SC_13105 lleva en ai_list; nunca dos en la misma casilla.
func TestMotor_FlotasSirena_PorOleada(t *testing.T) {
	var template *chapterTemplate
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) { // siempre el mismo mapa
		candidate := chapterTemplates[id]
		casillas := 0
		for _, grid := range candidate.grids {
			if grid.kind == gridChampion {
				casillas++
			}
		}
		if slices.Equal(candidate.aiRefresh, []int{2, 0, 1}) && len(candidate.enemyRefresh) >= 3 && casillas >= 3 && len(candidate.champions) > 0 {
			template = candidate
			break
		}
	}
	if template == nil {
		t.Skip("sin un mapa con ai_refresh [2, 0, 1]")
	}
	session := &chapterSession{template: template}
	session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	if got := len(session.info.GetAiList()); got != 2 {
		t.Fatalf("%d: %d flotas Sirena con la primera oleada", template.id, got)
	}
	session.newChampions = nil
	session.spawnChampions(1, false)
	if got := session.takeNewChampions(); len(got) != 0 {
		t.Errorf("%d: la segunda oleada (0) trajo %d", template.id, len(got))
	}
	session.spawnChampions(2, false)
	nuevas := session.takeNewChampions()
	if len(nuevas) != 1 || len(session.info.GetAiList()) != 3 {
		t.Fatalf("%d: la tercera oleada trajo %d (en total %d)", template.id, len(nuevas), len(session.info.GetAiList()))
	}
	vistas := map[[2]uint32]bool{}
	for _, sirena := range session.info.GetAiList() {
		pos := [2]uint32{sirena.GetPos().GetRow(), sirena.GetPos().GetColumn()}
		if vistas[pos] {
			t.Errorf("%d: dos flotas Sirena en %v", template.id, pos)
		}
		vistas[pos] = true
	}
}

// TestMotor_FlotasSirena_AlEmpezarEnTodosLosMapas: todo mapa con flotas Sirena en su
// primera oleada (ai_refresh[1] del cliente) empieza con ellas, también los
// que no traen enemigos en esa oleada (enemy_refresh[1] = 0).
func TestMotor_FlotasSirena_AlEmpezarEnTodosLosMapas(t *testing.T) {
	revisados, sinEnemigos := 0, 0
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
		template := chapterTemplates[id]
		if len(template.champions) == 0 || len(template.aiRefresh) == 0 || template.aiRefresh[0] <= 0 || len(template.enemyRefresh) == 0 {
			continue
		}
		casillas := 0
		for _, grid := range template.grids {
			if grid.kind == gridChampion {
				casillas++
			}
		}
		session := &chapterSession{template: template}
		session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		if got, want := len(session.info.GetAiList()), min(template.aiRefresh[0], casillas); got != want {
			t.Errorf("%d: %d flotas Sirena al empezar, ai_refresh[1] dice %d (enemy_refresh %v)", id, got, want, template.enemyRefresh)
		}
		revisados++
		if template.enemyRefresh[0] == 0 {
			sinEnemigos++
		}
	}
	if revisados < 30 || sinEnemigos == 0 {
		t.Errorf("%d mapas revisados, %d sin enemigos en la primera oleada", revisados, sinEnemigos)
	}
}
