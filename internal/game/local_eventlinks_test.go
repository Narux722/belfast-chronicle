//go:build !core

package game

// Los botones "a los mapas del evento" y "a la tienda de evento" (capa,
// local_mapeventsall.go clientEventLinks, 2026-12-04).

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_EnlacesDeEvento_R05: con r05 activa y todos los mapas a la vez,
// cada actividad de un evento lleva en local_event los mapas y la tienda de
// su evento: la tienda por el PT de sus páginas (Heart-Linking Harmony, 5317
// con el PT 407 de 5308, aunque su grupo tiene otras páginas), la única del
// grupo (Rising of the Ship Heroes, 5245) y map 0 en un evento sin mapas
// (Spring Festive Fiasco: sus páginas de PT se ganan en la campaña).
func TestLocal_EnlacesDeEvento_R05(t *testing.T) {
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var rotacion map[string]any
	if err := json.Unmarshal(raw, &rotacion); err != nil {
		t.Fatal(err)
	}
	rotacion["active"] = "r05"
	rotacion["activated_at"] = hoyDelServidor()
	rotacion["all_map_events"] = true
	delete(rotacion, "resumed_at")
	nuevo, err := json.Marshal(rotacion)
	if err != nil {
		t.Fatal(err)
	}
	if !enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo))}) {
		return
	}
	filas := ClientDerived(time.Now())["activity_template"]
	for actividad, quiere := range map[string]map[string]uint32{
		"5308":  {"map": 5301, "shop": 5317},   // IdolV3PtPage
		"5310":  {"map": 5301, "shop": 5317},   // la plaza de Heart-Linking Harmony
		"5247":  {"map": 0, "shop": 5245},      // MonopolyPtPage (Rising of the Ship Heroes)
		"5185":  {"map": 0, "shop": 0},         // Spring Blossoms in the Sky
		"50321": {"map": 50326, "shop": 50330}, // el marco de avatar de Light-Chasing
		"50463": {"map": 50461, "shop": 50464}, // la página de PT de Snowrealm
	} {
		got, ok := filas[actividad]["local_event"].(map[string]uint32)
		if !ok {
			t.Errorf("%s: sin local_event (%v)", actividad, filas[actividad])
			continue
		}
		if got["map"] != quiere["map"] || got["shop"] != quiere["shop"] {
			t.Errorf("%s: local_event %v, se esperaba %v", actividad, got, quiere)
		}
	}
}
