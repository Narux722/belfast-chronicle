//go:build !core

package game

// La cuenta del Operational Handover al terminar (local_handover.go).

import "testing"

// TestLocal_Handover_MenorCuenta: con chapter_handover.json prendido, de las
// salidas con permiso que el servidor dio por terminadas se pagan a lo sumo
// las num que cuenta el juego; las sin permiso no cuentan; apagado, todas.
func TestLocal_Handover_MenorCuenta(t *testing.T) {
	t.Run("prendida", func(t *testing.T) {
		pagadas := uint32(0)
		var pasadas []bool
		for range 4 {
			pasadas = append(pasadas, localHandoverPastClient(true, &pagadas, 2))
		}
		if pasadas[0] || pasadas[1] || !pasadas[2] || !pasadas[3] {
			t.Errorf("con num 2: %v (las dos primeras se pagan, las demás no)", pasadas)
		}
		if localHandoverPastClient(false, &pagadas, 0) {
			t.Error("una salida sin permiso quedó fuera de la cuenta")
		}
	})
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"chapter_handover.json": texto(`{"enabled": false}`)}) {
			return
		}
		pagadas := uint32(0)
		for range 3 {
			if localHandoverPastClient(true, &pagadas, 0) {
				t.Fatal("con la opción apagada se descontó una salida")
			}
		}
	})
}
