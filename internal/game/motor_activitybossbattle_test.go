package game

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestOraculo_JefesDeEvento_DatosCompletos: cada jefe de evento (tipo 52)
// tiene en activity_boss_drops.json todas sus etapas (normales y EX), y cada
// premio es un ítem que existe en el cliente (un id que no existe no cae
// nunca: 1789003/1789004 tenían el del equipo, 55000, en vez del plano 11049).
func TestOraculo_JefesDeEvento_DatosCompletos(t *testing.T) {
	filas := activityBossDropRows()
	items := map[uint32]bool{}
	for _, tabla := range []string{"item_data_statistics", "item_virtual_data_statistics"} {
		rows, err := gamedata.Table[struct{}](tabla)
		if err != nil {
			t.Fatal(err)
		}
		for id := range rows {
			items[id] = true
		}
	}
	// los jefes de las rotaciones: las actividades tipo 52 de event_rotation.json
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("sin event_rotation.json")
	}
	var rot struct {
		Rotations []struct {
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &rot); err != nil {
		t.Fatal(err)
	}
	actividades, err := gamedata.Table[struct {
		Type     uint32 `json:"type"`
		ConfigID uint32 `json:"config_id"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	configs := actBossConfigs()
	n := 0
	for _, r := range rot.Rotations {
		for _, ev := range r.Events {
			for _, a := range ev.Activities {
				fila, ok := actividades[a]
				if !ok || fila.Type != 52 {
					continue
				}
				config := configs[fila.ConfigID]
				for _, etapa := range append(slices.Clone(config.NormalStages), config.ExExpedition) {
					if etapa == 0 {
						continue
					}
					n++
					datos, ok := filas[etapa]
					if !ok {
						t.Errorf("jefe de la actividad %d: la etapa %d no tiene datos (sin contribución ni premios)", a, etapa)
						continue
					}
					for _, roll := range datos.Rolls {
						if len(roll) >= 2 && uint32(roll[0]) == dropTypeItem && !items[uint32(roll[1])] {
							t.Errorf("etapa %d: el premio %v no es un ítem del cliente", etapa, roll[1])
						}
					}
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("sin jefes de evento en las rotaciones")
	}
}
