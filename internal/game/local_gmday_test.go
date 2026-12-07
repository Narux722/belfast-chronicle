//go:build !core

package game

// "$ dia" (capa, local_gmday.go) y eventos desbloqueados desde el primer día
// (capa, gamedata/local_eventunlock.go), 2026-12-04.

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_EventosDesbloqueados_VentanaAtras: con event_unlock.json
// prendido, las ventanas que abre la rotación activa empiezan days días antes
// de su activación y terminan igual (5273, la construcción de From Zero to
// Hero en r05). Apagado, empiezan el día de la activación.
func TestLocal_EventosDesbloqueados_VentanaAtras(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		config string
		dias   int
	}{
		{"prendido", `{"enabled": true, "days": 60}`, 60},
		{"apagado", `{"enabled": false, "days": 60}`, 0},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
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
			delete(rotacion, "resumed_at")
			nuevo, err := json.Marshal(rotacion)
			if err != nil {
				t.Fatal(err)
			}
			if !enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo)), "event_unlock.json": texto(caso.config)}) {
				return
			}
			config, ok := activityConfigs[5273]
			if !ok {
				t.Fatal("falta la actividad 5273")
			}
			activada, err := time.ParseInLocation(time.DateOnly, hoyDelServidor(), gamedata.Zone())
			if err != nil {
				t.Fatal(err)
			}
			if want := activada.AddDate(0, 0, -caso.dias); !config.Time.Start.Equal(want) {
				t.Errorf("5273 empieza %s, se esperaba %s", config.Time.Start, want)
			}
			if !config.Time.End.After(time.Now().AddDate(0, 0, 300)) {
				t.Errorf("5273 termina %s: el fin no debía moverse", config.Time.End)
			}
			if _, abierta := openActivity(5273, time.Now()); !abierta {
				t.Error("5273 no está abierta")
			}
		})
	}
}
