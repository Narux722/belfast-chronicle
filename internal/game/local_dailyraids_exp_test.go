//go:build !core

package game

// Capa de Daily Raids: EXP del capitán
// y el motor con C/D.

import (
	"testing"
)

// TestMotor_Experiencia_CapitanCD: con rango C o D el capitán no gana EXP
// (sin fuente; sin el aviso del log).
func TestMotor_Experiencia_CapitanCD(t *testing.T) {
	var expedition expeditionTemplate
	for _, e := range expeditionTemplates {
		expedition = e
		break
	}
	for _, score := range []uint32{0, scoreC} {
		if got := playerBattleExpBase(expedition, score, 6, 50); got != 0 {
			t.Errorf("rango %d: %d de EXP de capitán, se esperaba 0", score, got)
		}
	}
}

