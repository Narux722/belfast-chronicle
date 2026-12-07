package game

// Oráculos de las oleadas del mapa.

import (
	"math"
	"math/rand/v2"
	"testing"
)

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
