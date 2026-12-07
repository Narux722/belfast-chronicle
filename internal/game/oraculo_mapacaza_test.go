package game

// Oráculos y pruebas del radio de caza del submarino y el apoyo sin límite.

import (
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOraculo_Mapa_RadioDeCaza: para cada nave con hunting_range en la
// tabla del cliente, el nivel de una nave sin habilidades ni equipo es
// huntingrange_level hasta #hunting_range (getHuntingLv, getMaxHuntingLv), y
// el radio a cada nivel es la fila 1 más las filas 2 a ese nivel
// (Ship:getHuntingRange).
func TestOraculo_Mapa_RadioDeCaza(t *testing.T) {
	tabla := tablaCliente(t, "ship_data_statistics")
	revisadas := 0
	for _, id := range clavesNumericas(tabla) {
		fila := tabla[strconv.Itoa(id)].(map[string]any)
		filas := listaLua(fila["hunting_range"])
		if len(filas) == 0 {
			continue
		}
		ship := db.Ship{TemplateID: uint32(id)}
		base, _ := fila["huntingrange_level"].(float64)
		if got, want := shipHuntingLv(ship, nil, make([]uint32, shipEquipSlots), 1), min(int(base), len(filas)); got != want {
			t.Errorf("%d: nivel de caza %d, el cliente %d", id, got, want)
		}
		centro := cellPos(10, 10)
		for nivel := 1; nivel <= len(filas); nivel++ {
			want := map[[2]int]bool{}
			for i := 1; i <= nivel; i++ {
				for _, par := range listaLua(filas[i-1]) {
					p := listaLua(par)
					want[[2]int{10 + int(p[0].(float64)), 10 + int(p[1].(float64))}] = true
				}
			}
			got := huntingRange(ship, nivel, centro)
			if len(got) != len(want) {
				t.Errorf("%d nivel %d: %d casillas, el cliente %d", id, nivel, len(got), len(want))
				continue
			}
			for c := range want {
				if !got[c] {
					t.Errorf("%d nivel %d: falta %v", id, nivel, c)
				}
			}
		}
		revisadas++
	}
	if revisadas < 50 {
		t.Errorf("solo %d naves con radio de caza", revisadas)
	}
}

