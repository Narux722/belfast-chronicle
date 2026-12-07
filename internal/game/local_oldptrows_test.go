//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_FilasDePTViejasConvertidas: las filas de PT de formato viejo
// ({actividad, recurso, cantidad}) van al juego en el formato actual
// ({actividad, 1, recurso, cantidad}) por `client-tables`, y ninguna salida se
// manda a modo limpieza por ellas (antes la r05 cronológica dejaba 80 etapas de
// campaña y los mapas de evento sin emboscadas ni submarinos).
func TestLocal_FilasDePTViejasConvertidas(t *testing.T) {
	filas := oldPTClientRows()
	if len(filas) == 0 {
		t.Skip("sin filas de formato viejo en expedition_activity_template")
	}
	derivadas := ClientDerived(time.Now())["expedition_activity_template"]
	for id, entradas := range filas {
		for _, e := range entradas {
			if len(e) != 4 || e[1] != dropTypeResource {
				t.Fatalf("expedición %d: entrada %v sin convertir", id, e)
			}
		}
		if _, ok := derivadas[itoa(id)]; !ok {
			t.Fatalf("expedición %d: no va a client-tables", id)
		}
	}
	if oldPTChapter(chapterTemplates[304], time.Now()) {
		t.Error("la 3-4 sigue en modo limpieza forzado")
	}
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
