package game

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_FleetsSiren_FirstWave: A Legend Reenacted (1750001, ai_refresh
// [1]; the EN wiki: SirenSpawnOrder 1) starts with a Siren fleet on a type
// 12 cell, taken from ai_expedition_list. A fleet standing on it fights it,
// the path ends at it and, won, it stops counting among the enemies left.
func TestEngine_FleetsSiren_FirstWave(t *testing.T) {
	template := chapterTemplates[1750001]
	if template == nil || len(template.champions) == 0 {
		t.Skip("no chapter 1750001 or no Siren fleets")
	}
	session := &chapterSession{template: template}
	session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	if got := len(session.info.GetAiList()); got != 1 {
		t.Fatalf("Siren fleets at the start: %d (ai_refresh %v)", got, template.aiRefresh)
	}
	siren := session.info.GetAiList()[0]
	if siren.GetItemType() != attachChampion || siren.GetItemFlag() != cellFlagActive || !slices.Contains(template.champions, siren.GetItemId()) {
		t.Fatalf("the Siren fleet: %v", siren)
	}
	inGrid := false
	for _, grid := range template.grids {
		if grid.kind == gridChampion && grid.row == siren.GetPos().GetRow() && grid.column == siren.GetPos().GetColumn() {
			inGrid = true
		}
	}
	if !inGrid {
		t.Errorf("the Siren fleet is not on a type 12 cell: %v", siren.GetPos())
	}
	before := session.enemiesLeft()
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(siren.GetPos().GetRow(), siren.GetPos().GetColumn())}}
	if got := session.battleCell(siren.GetItemId(), nil); got != siren {
		t.Errorf("the battle is not against the Siren fleet: %v", got)
	}
	siren.ItemFlag = proto.Uint32(cellFlagDisabled) // the victory (handleFinishStage)
	if session.champion(siren.GetPos().GetRow(), siren.GetPos().GetColumn()) != nil || session.enemiesLeft() != before-1 {
		t.Errorf("won, the Siren fleet still counts: %d left (before %d)", session.enemiesLeft(), before)
	}
}

// TestEngine_FleetsSiren_ByWave: a map with ai_refresh [2, 0, 1] brings two
// Siren fleets with the first wave and one more with the third, which
// SC_13105 carries in ai_list; never two on the same cell.
func TestEngine_FleetsSiren_ByWave(t *testing.T) {
	var template *chapterTemplate
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) { // always the same map
		candidate := chapterTemplates[id]
		cells := 0
		for _, grid := range candidate.grids {
			if grid.kind == gridChampion {
				cells++
			}
		}
		if slices.Equal(candidate.aiRefresh, []int{2, 0, 1}) && len(candidate.enemyRefresh) >= 3 && cells >= 3 && len(candidate.champions) > 0 {
			template = candidate
			break
		}
	}
	if template == nil {
		t.Skip("no map with ai_refresh [2, 0, 1]")
	}
	session := &chapterSession{template: template}
	session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	if got := len(session.info.GetAiList()); got != 2 {
		t.Fatalf("%d: %d Siren fleets with the first wave", template.id, got)
	}
	session.newChampions = nil
	session.spawnChampions(1, false)
	if got := session.takeNewChampions(); len(got) != 0 {
		t.Errorf("%d: the second wave (0) brought %d", template.id, len(got))
	}
	session.spawnChampions(2, false)
	fresh := session.takeNewChampions()
	if len(fresh) != 1 || len(session.info.GetAiList()) != 3 {
		t.Fatalf("%d: the third wave brought %d (%d in all)", template.id, len(fresh), len(session.info.GetAiList()))
	}
	views := map[[2]uint32]bool{}
	for _, siren := range session.info.GetAiList() {
		pos := [2]uint32{siren.GetPos().GetRow(), siren.GetPos().GetColumn()}
		if views[pos] {
			t.Errorf("%d: two Siren fleets at %v", template.id, pos)
		}
		views[pos] = true
	}
}

// TestEngine_FleetsSiren_OnStartInAllMaps: every map with Siren fleets in
// its first wave (the client's ai_refresh[1]) starts with them, also those
// that bring no enemies in that wave (enemy_refresh[1] = 0).
func TestEngine_FleetsSiren_OnStartInAllMaps(t *testing.T) {
	checked, withoutEnemies := 0, 0
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
		template := chapterTemplates[id]
		if len(template.champions) == 0 || len(template.aiRefresh) == 0 || template.aiRefresh[0] <= 0 || len(template.enemyRefresh) == 0 {
			continue
		}
		cells := 0
		for _, grid := range template.grids {
			if grid.kind == gridChampion {
				cells++
			}
		}
		session := &chapterSession{template: template}
		session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		got, want := 0, min(template.aiRefresh[0], cells)
		for _, fleet := range session.info.GetAiList() { // the common fleets that move are there too (chapterchampionmove.go)
			if slices.Contains(template.champions, fleet.GetItemId()) {
				got++
			}
		}
		if got != want {
			t.Errorf("%d: %d Siren fleets at the start, ai_refresh[1] says %d (enemy_refresh %v)", id, got, want, template.enemyRefresh)
		}
		checked++
		if template.enemyRefresh[0] == 0 {
			withoutEnemies++
		}
	}
	if checked < 30 || withoutEnemies == 0 {
		t.Errorf("%d maps checked, %d without enemies in the first wave", checked, withoutEnemies)
	}
}
