//go:build !core

package game

// Eventos borrados (capa, gamedata/local_deletedevents.go, 2026-12-02): las
// filas de las corridas que el cliente 9.3.397 borró, recuperadas de la
// historia EN de AzurLaneData (data/EN/server/deleted_events.json).

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_EventosBorrados_RotacionLosAbre: con deleted_events.json prendido,
// la actividad 4482 (la página principal del 2022-08-11, borrada del cliente)
// existe con sus tareas (17834) y los capítulos de Violet Tempest (1460001), y
// una rotación que la nombra la abre como a las del cliente. Su ventana oficial
// terminó en 2022: sin la rotación queda cerrada.
func TestLocal_EventosBorrados_RotacionLosAbre(t *testing.T) {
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
	lista, _ := rotacion["rotations"].([]any)
	rotacion["rotations"] = append(lista, map[string]any{
		"id":   "zz-borrados",
		"name": "prueba de eventos borrados",
		"events": []any{map[string]any{
			"name":       "Filas del 2022-08-11",
			"activities": []any{4482, 4483, 4484},
		}},
	})
	rotacion["active"] = "zz-borrados"
	rotacion["activated_at"] = hoyDelServidor()
	nuevo, err := json.Marshal(rotacion)
	if err != nil {
		t.Fatal(err)
	}
	if !enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo))}) {
		return
	}
	if _, abierta := openActivity(4482, time.Now()); !abierta {
		t.Fatal("4482 no está abierta con la rotación que la nombra")
	}
	if _, ok := taskConfigs[17834]; !ok {
		t.Error("falta la tarea 17834 de la actividad borrada 4482")
	}
	if _, ok := chapterTemplates[1460001]; !ok {
		t.Error("falta el capítulo 1460001 (Violet Tempest)")
	}
}

// TestLocal_EventosBorrados_Apagado: con "enabled": false las tablas quedan
// como las del cliente (la actividad 4482 no existe).
func TestLocal_EventosBorrados_Apagado(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"deleted_events.json": texto(`{"enabled": false, "tables": {"activity_template": {"4482": {"id": 4482}}}}`)}) {
		return
	}
	if _, ok := activityConfigs[4482]; ok {
		t.Error("con enabled false la actividad 4482 no tiene que existir")
	}
	if _, ok := taskConfigs[17834]; ok {
		t.Error("con enabled false la tarea 17834 no tiene que existir")
	}
}
