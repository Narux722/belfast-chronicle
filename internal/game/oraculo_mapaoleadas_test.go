package game

// Oráculos de las oleadas del mapa.

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
)

// TestOraculo_Mapa_Oleadas: la primera oleada pone enemy_refresh[1]
// comunes en puntos de tipo 6 y elite_refresh[1] élites en puntos de tipo 4
// (los del cliente), de expedition_id_weight_list y elite_expedition_list.
func TestOraculo_Mapa_Oleadas(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	revisadas := 0
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		comunes, _ := elementoLua(fila["enemy_refresh"], 1)
		elites, _ := elementoLua(fila["elite_refresh"], 1)
		if comunes == 0 {
			continue
		}
		puntosComunes, puntosElite := casillasDeTipo(fila, gridEnemy), casillasDeTipo(fila, gridElite)
		listaComunes, listaElites := map[uint32]bool{}, map[uint32]bool{}
		for _, e := range listaLua(fila["expedition_id_weight_list"]) {
			listaComunes[uint32(listaLua(e)[0].(float64))] = true
		}
		for _, e := range listaLua(fila["elite_expedition_list"]) {
			listaElites[uint32(e.(float64))] = true
		}
		gotComunes, gotElites := 0, 0
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() != attachEnemy {
				continue
			}
			pos := [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			switch {
			case puntosComunes[pos]:
				gotComunes++
				if !listaComunes[cell.GetItemId()] {
					t.Errorf("%d: común %d fuera de expedition_id_weight_list", id, cell.GetItemId())
				}
			case puntosElite[pos]:
				gotElites++
				if !listaElites[cell.GetItemId()] {
					t.Errorf("%d: élite %d fuera de elite_expedition_list", id, cell.GetItemId())
				}
			default:
				t.Errorf("%d: enemigo en %v, que no es punto de aparición", id, pos)
			}
		}
		if want := int(math.Min(comunes, float64(len(puntosComunes)))); gotComunes != want {
			t.Errorf("%d: %d comunes, enemy_refresh[1] %v con %d puntos", id, gotComunes, comunes, len(puntosComunes))
		}
		if want := int(math.Min(elites, float64(len(puntosElite)))); len(listaElites) > 0 && gotElites != want {
			t.Errorf("%d: %d élites, elite_refresh[1] %v con %d puntos", id, gotElites, elites, len(puntosElite))
		}
		revisadas++
	}
	if revisadas < 100 {
		t.Errorf("solo %d etapas revisadas", revisadas)
	}
}

// TestMotor_Mapa_Pesos: la común sale de expedition_id_weight_list con
// la probabilidad de su peso (la lectura directa del dato).
func TestMotor_Mapa_Pesos(t *testing.T) {
	enemigos := chapterTemplates[304].enemies
	total := 0.0
	for _, e := range enemigos {
		total += float64(e.weight)
	}
	n := 60000
	cuenta := make([]int, len(enemigos))
	for range n {
		if pick := weightedPick(rand.Uint32N, enemigos, func(e weightedExpedition) uint32 { return e.weight }); pick >= 0 {
			cuenta[pick]++
		}
	}
	for i, e := range enemigos {
		want := float64(n) * float64(e.weight) / total
		if e.weight >= 10 && math.Abs(float64(cuenta[i])-want) > want*0.2 {
			t.Errorf("3-4: la expedición %d (peso %d) salió %d veces, se esperaban ~%.0f", e.id, e.weight, cuenta[i], want)
		}
	}
}
