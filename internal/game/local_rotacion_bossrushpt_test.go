//go:build !core

package game

import (
	"encoding/json"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestMotor_BossRush_DoodlesDeLittleAcademy:
// las series de Welcome to Little Academy (5402) pagan los
// Colorful Doodles de la wiki EN (Easy 40, Normal 140 + 25 en coalición, Hard
// 360 + 60, SP 800) y no entregan los objetos que solo pueden salir.
func TestMotor_BossRush_DoodlesDeLittleAcademy(t *testing.T) {
	rows, err := gamedata.Table[struct {
		Pass  json.RawMessage `json:"pass_awards_display"`
		Extra json.RawMessage `json:"additional_awards_display"`
	}]("activity_series_enemy")
	if err != nil {
		t.Fatal(err)
	}
	for id, esperado := range map[uint32][2]uint32{2001: {40, 0}, 2002: {140, 25}, 2003: {360, 60}, 2004: {800, 0}} {
		pase := bossRushAwards(rows[id].Pass, nil)
		if len(pase) != 1 || pase[0].GetId() != 421 || pase[0].GetNumber() != esperado[0] {
			t.Errorf("serie %d, premios al pasar: %v; se esperaban %d Doodles solos", id, pase, esperado[0])
		}
		extra := bossRushAwards(rows[id].Extra, nil)
		if esperado[1] == 0 && len(extra) != 0 || esperado[1] != 0 && (len(extra) != 1 || extra[0].GetNumber() != esperado[1]) {
			t.Errorf("serie %d, extra de coalición: %v; se esperaban %d", id, extra, esperado[1])
		}
	}
}
