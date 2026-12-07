//go:build !core

package game

// Lo que la capa le manda al juego en sus tablas (ClientDerived, lo
// que da `client-tables`) tiene que tener el tipo de la tabla del cliente: el Lua
// del juego no lo convierte (el usage_arg de los libros META mandado
// como lista; MetaQuickTacticsLayer hace tonumber y se cae con nil).

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// tipoJSON es la clase de un valor como lo ve el Lua del juego.
func tipoJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return "?"
	}
	switch raw[0] {
	case '"':
		return "texto"
	case '[', '{':
		return "tabla"
	case 't', 'f':
		return "bool"
	case 'n':
		return "nil"
	}
	return "número"
}

// vacio es el texto vacío, como el cliente escribe "nada" en un campo.
func vacio(v any) bool {
	s, ok := v.(string)
	return ok && s == ""
}

func TestLocal_ClientSync_TiposDelCliente(t *testing.T) {
	derivado := ClientDerived(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if len(derivado) == 0 {
		t.Fatal("ClientDerived no devolvió nada")
	}
	if got := derivado["item_data_statistics"]["16031"]["usage_arg"]; got != nil {
		if s, ok := got.(string); !ok || s == "" {
			t.Errorf("libro META 16031: usage_arg %#v, el cliente lo tiene como texto ('100')", got)
		}
	}
	for tabla, filas := range derivado {
		t.Run(tabla, func(t *testing.T) {
			cliente := tablaCliente(t, tabla)
			for clave, campos := range filas {
				fila, ok := cliente[clave].(map[string]any)
				if !ok {
					continue // fila que el cliente no tiene: no hay tipo con qué comparar
				}
				for campo, valor := range campos {
					if strings.Contains(campo, ".") {
						continue // un campo dentro de otro (config_client.x)
					}
					oficial, ok := fila[campo]
					if !ok {
						continue
					}
					if campo == "time" {
						continue // pg.TimeMgr:inTime toma 'always', 'stop' o las fechas
					}
					if vacio(oficial) || vacio(valor) {
						continue // "" es "nada" (otras filas lo usan): el cliente mira el tipo antes de usarlo (pt_drop_display, limit_period)
					}
					if a, b := tipoJSON(oficial), tipoJSON(valor); a != b {
						t.Errorf("%s %s.%s: el cliente tiene %s (%v), el servidor manda %s (%v)", tabla, clave, campo, a, oficial, b, valor)
					}
				}
			}
		})
	}
}

// TestLocal_Eventos_PTSinClienteEnElJuego: con la página 5185 abierta, el
// juego ve antes del combate los Festive Shooting Stars que paga el jefe de
// 3-1, con el multiplicador de la capa.
func TestLocal_Eventos_PTSinClienteEnElJuego(t *testing.T) {
	now := time.Now()
	if _, open := openActivity(5185, now); !open {
		t.Skip("la página 5185 está cerrada en los datos de prueba")
	}
	fila := ClientDerived(now)["expedition_activity_template"]["301000"]["pt_drop_display"]
	want := fmt.Sprint([]uint32{5185, dropTypeResource, 391, uint32(70*clientTableScale() + 0.5)})
	if !strings.Contains(fmt.Sprint(fila), want) {
		t.Errorf("3-1 en el juego: pt_drop_display %v, falta %s", fila, want)
	}
}
