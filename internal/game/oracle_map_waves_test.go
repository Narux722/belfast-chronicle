package game

// Oracles of the map's waves.

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// TestOracle_Map_Waves: the first wave puts enemy_refresh[1] common enemies
// on type 6 points and elite_refresh[1] elites on type 4 points (the
// client's), from expedition_id_weight_list and elite_expedition_list.
func TestOracle_Map_Waves(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	checked := 0
	for _, id := range numericKeys(chapters) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		row := chapters[strconv.Itoa(id)].(map[string]any)
		common, _ := elementLua(row["enemy_refresh"], 1)
		elites, _ := elementLua(row["elite_refresh"], 1)
		if common == 0 {
			continue
		}
		commonPoints, pointsElite := cellsOfType(row, gridEnemy), cellsOfType(row, gridElite)
		commonList, listElites := map[uint32]bool{}, map[uint32]bool{}
		for _, e := range listLua(row["expedition_id_weight_list"]) {
			commonList[uint32(listLua(e)[0].(float64))] = true
		}
		for _, e := range listLua(row["elite_expedition_list"]) {
			listElites[uint32(e.(float64))] = true
		}
		commonGot, gotElites := 0, 0
		session := &chapterSession{template: template, info: newChapter(template, sortieFleets{}, 0)}
		for _, cell := range session.fleetsOnMap() {
			// the ones that move are AI fleets (chapterchampionmove.go), as the
			// waves' Siren fleets, which aren't counted here
			moves := cell.GetItemType() == attachChampion && !slices.Contains(template.champions, cell.GetItemId())
			if cell.GetItemType() != attachEnemy && !moves {
				continue
			}
			pos := [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			switch {
			case commonPoints[pos]:
				commonGot++
				if !commonList[cell.GetItemId()] {
					t.Errorf("%d: common %d outside expedition_id_weight_list", id, cell.GetItemId())
				}
			case pointsElite[pos]:
				gotElites++
				if !listElites[cell.GetItemId()] {
					t.Errorf("%d: elite %d outside elite_expedition_list", id, cell.GetItemId())
				}
			default:
				t.Errorf("%d: enemy at %v, which is not a spawn point", id, pos)
			}
		}
		if want := int(math.Min(common, float64(len(commonPoints)))); commonGot != want {
			t.Errorf("%d: %d common, enemy_refresh[1] %v with %d points", id, commonGot, common, len(commonPoints))
		}
		if want := int(math.Min(elites, float64(len(pointsElite)))); len(listElites) > 0 && gotElites != want {
			t.Errorf("%d: %d elites, elite_refresh[1] %v with %d points", id, gotElites, elites, len(pointsElite))
		}
		checked++
	}
	if checked < 100 {
		t.Errorf("only %d stages checked", checked)
	}
}

// TestEngine_Map_Weights: the common one comes out of
// expedition_id_weight_list with its weight's chance (the data read directly).
func TestEngine_Map_Weights(t *testing.T) {
	theEnemies := chapterTemplates[304].enemies
	total := 0.0
	for _, e := range theEnemies {
		total += float64(e.weight)
	}
	n := 60000
	countRows := make([]int, len(theEnemies))
	for range n {
		if pick := weightedPick(rand.Uint32N, theEnemies, func(e weightedExpedition) uint32 { return e.weight }); pick >= 0 {
			countRows[pick]++
		}
	}
	for i, e := range theEnemies {
		want := float64(n) * float64(e.weight) / total
		if e.weight >= 10 && math.Abs(float64(countRows[i])-want) > want*0.2 {
			t.Errorf("3-4: expedition %d (weight %d) came out %d times, about %.0f expected", e.id, e.weight, countRows[i], want)
		}
	}
}
