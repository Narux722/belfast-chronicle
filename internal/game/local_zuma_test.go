//go:build !core

package game

import (
	"slices"
	"testing"
)

// TestLocal_Zuma_LoQueDaCadaRonda: zuma.json dice que da cada ronda del Zuma
// del Youkai Resort (4990): las de historia, la exclusiva, la invitacion y
// los escalones de puntaje.
func TestLocal_Zuma_LoQueDaCadaRonda(t *testing.T) {
	config := abrirDesde(t, 4990, activityTypeZuma, 3)
	reglas := zumaRulesOf(config)
	for _, id := range append(append(slices.Clone(reglas.story), reglas.exclusiveDrop, reglas.invitation), reglas.scores[0][1], reglas.scores[7][1]) {
		if len(localZumaDrops(id)) == 0 {
			t.Errorf("zuma.json no dice que da el drop %d", id)
		}
	}
}
