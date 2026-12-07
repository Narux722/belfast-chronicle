//go:build !core

package game

import "testing"

func questsJSON(lax bool) *string {
	if lax {
		return texto(`{"enabled": true, "live_counters": true, "derived": true, "manual_autocomplete": true, "lax_counts": true}`)
	}
	return texto(`{"enabled": true, "live_counters": true, "derived": true, "manual_autocomplete": true, "lax_counts": false}`)
}

// TestLocal_Misiones_ConteoLaxo: con lax_counts, 1026 cuenta las estrellas
// de todos los mapas y 1027 las naves con cualquier Limit Break; sin la
// opción, como el motor (TestMotor_Misiones_EstrellasYLimitBreak).
func TestLocal_Misiones_ConteoLaxo(t *testing.T) {
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"quests.json": questsJSON(false)}) {
			return
		}
		got := misionesM10(t)
		if got != [4]uint32{3, 2, 1, 1} {
			t.Errorf("1026, 1027 x3: %v; el oficial cuenta [3 2 1 1] (estrellas de la campaña normal; LB1+, LB2+, LB3)", got)
		}
	})
	t.Run("prendida", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"quests.json": questsJSON(true)}) {
			return
		}
		got := misionesM10(t)
		if got[0] != 6 || got[1] != 2 || got[2] != 2 || got[3] != 2 {
			t.Errorf("lax_counts: %v; como antes, [6 2 2 2]", got)
		}
	})
}
