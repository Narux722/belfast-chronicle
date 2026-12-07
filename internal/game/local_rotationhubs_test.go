//go:build !core

package game

// El hub de un minijuego compartido por dos eventos apunta a la
// actividad de la rotación activa (capa, gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
)

// conRotacionActiva corre el resto de la prueba en otro proceso con rotacion activa
// desde hoy; false en el proceso que la lanzó.
func conRotacionActiva(t *testing.T, rotacion string, extra ...map[string]*string) bool {
	t.Helper()
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["active"] = rotacion
	config["activated_at"] = hoyDelServidor()
	nuevo, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	archivos := map[string]*string{"event_rotation.json": texto(string(nuevo))}
	for _, m := range extra {
		for k, v := range m {
			archivos[k] = v
		}
	}
	return enProcesoAparte(t, archivos)
}

// rotacionCon es el id de la rotación de event_rotation.json que abre la
// actividad ("" si ninguna): las pruebas no dependen de cómo estén numeradas
// las rotaciones (la línea cronológica las renumera).
func rotacionCon(t *testing.T, actividad uint32, sin ...uint32) string {
	t.Helper()
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	for _, r := range config.Rotations {
		tiene, excluida := false, false
		for _, e := range r.Events {
			for _, a := range e.Activities {
				if a == actividad {
					tiene = true
				}
				for _, x := range sin {
					if a == x {
						excluida = true
					}
				}
			}
		}
		if tiene && !excluida {
			return r.ID
		}
	}
	return ""
}

// conRotacionDe deja activa desde el día `desde` la rotación que abre la
// actividad y corre el resto de la prueba en otro proceso (false en el que la
// lanzó). Si ninguna rotación la abre, la prueba sigue en este proceso con los
// datos como están.
func conRotacionDe(t *testing.T, actividad uint32, desde string) bool {
	t.Helper()
	if esHijo {
		return true
	}
	rot := rotacionCon(t, actividad)
	if rot == "" {
		return true
	}
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["active"] = rot
	config["activated_at"] = desde
	delete(config, "resumed_at")
	delete(config, "started")
	nuevo, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo))})
}

// TestLocal_Rotacion_HubDeSailBoatEnR03: el hub 50 (Sail Boat) apunta a 5626
// (Tempesta and the Sleeping Sea, r06) en el cliente 9.3.397; con r03 activa
// su minijuego es 5047 (Fountain of Youth) y el hub pasa a 5047, así el
// servidor da tickets y el juego no se queda en la ronda 0
// (SailBoatEquipUI:showUI, game_equip_round[0]).
func TestLocal_Rotacion_HubDeSailBoatEnR03(t *testing.T) {
	rot := rotacionCon(t, 5047, 5626) // la de Fountain of Youth (r03 en la numeración vieja)
	if rot == "" {
		t.Skip("ninguna rotación abre 5047 sin 5626")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	if got := miniGameHub[50].ActID; got != 5047 {
		t.Fatalf("hub 50 con %s: act_id %d, se esperaba 5047", rot, got)
	}
}

// TestLocal_Rotacion_HubDeSailBoatEnR06: con r06 (donde 5626 está abierta)
// el hub queda como en el cliente.
func TestLocal_Rotacion_HubDeSailBoatEnR06(t *testing.T) {
	rot := rotacionCon(t, 5626) // la de Tempesta and the Sleeping Sea (r06 en la numeración vieja)
	if rot == "" {
		t.Skip("ninguna rotación abre 5626")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	if got := miniGameHub[50].ActID; got != 5626 {
		t.Fatalf("hub 50 con %s: act_id %d, se esperaba 5626 (la del cliente)", rot, got)
	}
}
