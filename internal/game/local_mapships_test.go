//go:build !core

package game

import (
	"testing"
)

// TestLocal_Mapa_NavesDeLaCapa: con map_ships.json como
// viene, el jefe suelta nave con cualquier rango y las comunes cerca del
// 20 %; las rarezas siguen sus pesos (la SR solo del jefe).
func TestLocal_Mapa_NavesDeLaCapa(t *testing.T) {
	template := chapterTemplates[304]
	jefe := expeditionTemplates[template.bosses[0]]
	comun := expeditionTemplates[template.enemies[0].id]
	if got := soltadas(template, jefe, scoreA, 300); got != 300 {
		t.Errorf("jefe con A: %d naves en 300 (cualquier rango)", got)
	}
	n := 4000
	if got := soltadas(template, comun, scoreS, n); got < n*15/100 || got > n*25/100 {
		t.Errorf("flota común: %d naves en %d (20 %%)", got, n)
	}
	porRareza := map[uint32]int{}
	for range n {
		for _, d := range scenarioShipDrop(template, jefe, scoreS) {
			porRareza[shipTemplateOf(d.GetId()).Rarity]++
		}
	}
	if porRareza[5] == 0 || porRareza[5] > n*10/100 || porRareza[2] < n*35/100 {
		t.Errorf("rarezas del jefe en %d: %v (pesos N 45 / R 35 / E 15 / SR 5)", n, porRareza)
	}
}
