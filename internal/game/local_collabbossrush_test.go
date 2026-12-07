//go:build !core

package game

// La colaboración de boss rush para un jugador (capa, local_collabbossrush.go).

import "testing"

// TestLocal_ColabDAL_CaeEnTresVictorias: con collab_boss_rush.json prendido
// (clears_per_sector 3) el jefe de un sector de 7000 HP cae en 3 victorias
// propias y no antes; apagado, cada victoria le saca 1 HP, como el motor.
func TestLocal_ColabDAL_CaeEnTresVictorias(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		config string
		tres   uint32 // la vida que queda (bossHpRate) tras 3 victorias
	}{
		{"prendido", `{"enabled": true, "clears_per_sector": 3}`, 0},
		{"apagado", `{"enabled": false, "clears_per_sector": 3}`, bossHpRate(7000, 3)},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			if !enProcesoAparte(t, map[string]*string{"collab_boss_rush.json": texto(caso.config)}) {
				return
			}
			if got := bossHpRate(7000, localCollabClears(7000, 3)); got != caso.tres {
				t.Errorf("tras 3 victorias queda %d, se esperaba %d", got, caso.tres)
			}
			if caso.tres == 0 {
				if got := bossHpRate(7000, localCollabClears(7000, 2)); got == 0 {
					t.Error("con 2 victorias el jefe ya cayó")
				}
			}
			if got := localCollabClears(300, 0); got != 0 {
				t.Errorf("sin victorias cuenta %d", got)
			}
		})
	}
}
