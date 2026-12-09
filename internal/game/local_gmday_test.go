//go:build !core

package game

// "$ day" (capa, local_gmday.go) y eventos desbloqueados desde el primer día
// (capa, gamedata/local_eventunlock.go), 2026-12-04.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_DiaGM_DiaSiguienteConLaMismaHoraDeCorte: "$ day" pasa al día
// siguiente del servidor corriendo días enteros, así el día sigue empezando a
// la medianoche de la zona (01:00 UTC con UTC-1, las 22:00 de Uruguay; pedido
// del usuario del 2026-12-07). Un corrimiento viejo que no es de días enteros
// (321480 s, 3d17:18, el que quedó en el principal) pasa al día entero siguiente.
func TestLocal_DiaGM_DiaSiguienteConLaMismaHoraDeCorte(t *testing.T) {
	anterior := gamedata.Zone()
	t.Cleanup(func() { region.SetZone(anterior) })
	base := -60
	for _, inicial := range []int64{0, 64800, 321480, 345600} {
		total := inicial
		for _, hora := range []string{"2026-12-07T04:40:00Z", "2026-12-07T00:59:30Z", "2026-12-07T01:00:00Z", "2026-12-08T23:17:42Z"} {
			ahora, err := time.Parse(time.RFC3339, hora)
			if err != nil {
				t.Fatal(err)
			}
			region.SetZone(region.ShiftedZone(region.ClockName(base), base, total))
			antes := ahora.In(gamedata.Zone()).Format(time.DateOnly)
			nuevoTotal := dayShiftTotal(ahora, base, total)
			if nuevoTotal%86400 != 0 || nuevoTotal <= total-86400 {
				t.Fatalf("%d, %s: total %d no es de días enteros o va para atrás", inicial, hora, nuevoTotal)
			}
			total = nuevoTotal
			region.SetZone(region.ShiftedZone(region.ClockName(base), base, total))
			dia := startOfDay(ahora)
			if got := ahora.In(gamedata.Zone()).Format(time.DateOnly); got != mustDate(t, antes).AddDate(0, 0, 1).Format(time.DateOnly) {
				t.Errorf("%d, %s: el día del servidor pasó de %s a %s, no al siguiente", inicial, hora, antes, got)
			}
			if !sameServerDay(dia, ahora) || dia.After(ahora) {
				t.Errorf("%d, %s: ahora no está en el día nuevo (%s)", inicial, hora, dia.UTC())
			}
			if h, m, _ := dia.UTC().Clock(); h != 1 || m != 0 {
				t.Errorf("%d, %s: el día empieza a las %02d:%02d UTC, no a las 01:00", inicial, hora, h, m)
			}
			if got := nextDay(ahora).Sub(dia); got != 24*time.Hour {
				t.Errorf("%d, %s: el día siguiente empieza %s después, no 24 h", inicial, hora, got)
			}
		}
	}
}

// mustDate lee una fecha del servidor (AAAA-MM-DD).
func mustDate(t *testing.T, s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestLocal_DiaGM_ArchivoDelReloj: el corrimiento se guarda en
// server_clock.json después de utc_offset_minutes, sin tocar el resto, y se
// acumula.
func TestLocal_DiaGM_ArchivoDelReloj(t *testing.T) {
	original := "{\n  \"_comment\": \"x\",\n  \"enabled\": true,\n  \"utc_offset_minutes\": -60,\n  \"display_utc_offset_minutes\": -180\n}\n"
	if got := currentDayShift([]byte(original)); got != 0 {
		t.Fatalf("sin corrimiento lee %d", got)
	}
	uno, err := withDayShift([]byte(original), 64800)
	if err != nil {
		t.Fatal(err)
	}
	if got := currentDayShift(uno); got != 64800 {
		t.Fatalf("después del primero lee %d, no 64800", got)
	}
	dos, err := withDayShift(uno, 64800+86400)
	if err != nil {
		t.Fatal(err)
	}
	if got := currentDayShift(dos); got != 151200 {
		t.Fatalf("después del segundo lee %d, no 151200", got)
	}
	var campos map[string]any
	if err := json.Unmarshal(dos, &campos); err != nil {
		t.Fatalf("el archivo dejó de ser JSON: %v\n%s", err, dos)
	}
	for _, clave := range []string{"_comment", "enabled", "utc_offset_minutes", "display_utc_offset_minutes"} {
		if _, ok := campos[clave]; !ok {
			t.Errorf("se perdió %s", clave)
		}
	}
	if strings.Count(string(dos), "day_shift_seconds") != 1 {
		t.Errorf("day_shift_seconds repetido:\n%s", dos)
	}
}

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
