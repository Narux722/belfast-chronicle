package game

// Pruebas del turno propio del submarino en modo ataque:
// submarine_act_list en la respuesta de OpMove.

import (
	"testing"
)

// TestMotor_Mapa_SubmarinoDanio: el daño del ataque en el mapa es
// 0,15·√poder + 0,25·(nivel promedio − nivel del enemigo) %, entre 3 y 20
// (wiki EN, Combat § Attack Mode), en diezmilésimos de item_data.
func TestMotor_Mapa_SubmarinoDanio(t *testing.T) {
	casos := []struct {
		hunter subHunter
		nivel  uint32
		want   uint32
	}{
		{subHunter{power: 10000, level: 100}, 100, 1500},
		{subHunter{power: 10000, level: 100}, 80, 2000},
		{subHunter{power: 1, level: 1}, 120, 300},
		{subHunter{power: 2500, level: 90}, 70, 1250},
	}
	for _, c := range casos {
		if got := subStrikeRate(c.hunter, c.nivel); got != c.want {
			t.Errorf("poder %.0f, nivel %.0f contra %d: %d, la wiki %d", c.hunter.power, c.hunter.level, c.nivel, got, c.want)
		}
	}
}

