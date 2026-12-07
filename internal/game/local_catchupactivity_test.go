//go:build !core

package game

import (
	"testing"
)

// TestLocal_CatchupActivity: la capa decide cuántos planos da un proyecto
// (uno cada 2 h, como mínimo uno); apagada, 0.
func TestLocal_CatchupActivity(t *testing.T) {
	seisHoras := researchConfig{Time: 21600}
	unaHora := researchConfig{Time: 3600}
	if err := conConfig(t, catchupActivityFile, texto(`{"enabled": true, "hours_per_blueprint": 2}`), loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(seisHoras); got != 3 {
		t.Errorf("6 h: %d planos, se esperaban 3", got)
	}
	if got := catchupActivityUnits(unaHora); got != 1 {
		t.Errorf("1 h: %d planos, se esperaba 1 (el mínimo)", got)
	}
	if err := conConfig(t, catchupActivityFile, texto(`{"enabled": false, "hours_per_blueprint": 2}`), loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(seisHoras); got != 0 {
		t.Errorf("apagada: %d planos, el motor no da ninguno", got)
	}
	if err := conConfig(t, catchupActivityFile, nil, loadCatchupActivity); err != nil {
		t.Fatal(err)
	}
	if got := catchupActivityUnits(seisHoras); got != 0 {
		t.Errorf("sin el archivo: %d planos", got)
	}
}
