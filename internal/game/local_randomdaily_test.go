//go:build !core

package game

import "testing"

// TestLocal_Misiones_AlAzarPorDia: apagada, la capa deja la misión al azar
// por día del motor; prendida (random_daily_tasks.json), da per_day.
func TestLocal_Misiones_AlAzarPorDia(t *testing.T) {
	conValor(t, &randomDailySettings, randomDailyConfig{})
	if got := localRandomDailyPerDay(randomDailyPerDay); got != 1 {
		t.Errorf("capa apagada: %d por día, el motor da 1", got)
	}
	conValor(t, &randomDailySettings, randomDailyConfig{on: true, perDay: 3})
	if got := localRandomDailyPerDay(randomDailyPerDay); got != 3 {
		t.Errorf("capa prendida: %d por día, se esperaban 3", got)
	}
}
