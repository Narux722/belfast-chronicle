//go:build !core

package gamedata

// El período de una rotación: del estreno de su primer evento a la víspera
// del estreno del primer evento de la rotación siguiente. Las filas de las
// actividades no lo dicen (el cliente guarda las de la última corrida).

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/region"
)

func rotacionDePrueba(id string, eventos ...RotationEvent) RotationEntry {
	return RotationEntry{ID: id, Events: eventos}
}

func estreno(dia string, actividades ...uint32) RotationEvent {
	return RotationEvent{Name: "evento del " + dia, OfficialStart: dia, Activities: actividades}
}

func dia(t *testing.T, texto string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, texto, Zone())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// datosConActividades deja en una carpeta de datos temporal un
// activity_template con esas filas.
func datosConActividades(t *testing.T, filas string) {
	t.Helper()
	dir := t.TempDir()
	tablas := filepath.Join(dir, region.Current(), "ShareCfg")
	if err := os.MkdirAll(tablas, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tablas, "activity_template.json"), []byte(filas), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
}

// TestLocal_PeriodoDeLaRotacion_HastaLaVisperaDeLaSiguiente: el período
// empieza el día del primer estreno y termina al empezar el día del primer
// estreno de la rotación que sigue, esté donde esté en el archivo. Ni el
// estreno tardío de un evento de la propia rotación ni las filas de un
// rerun de años después lo mueven.
func TestLocal_PeriodoDeLaRotacion_HastaLaVisperaDeLaSiguiente(t *testing.T) {
	// la fila 5796 es la del rerun de 2025 de un evento que la primera
	// rotación juega en su estreno de 2022
	datosConActividades(t, `{"5796": {"id": 5796, "type": 2, "time": ["timer", [[2025, 2, 6], [0, 0, 0]], [[2025, 2, 19], [23, 59, 59]]]}}`)
	config := RotationConfig{Rotations: []RotationEntry{
		rotacionDePrueba("segunda", estreno("2022-11-24"), estreno("2023-05-18")),
		rotacionDePrueba("tercera", estreno("2023-05-25")),
		rotacionDePrueba("primera", estreno("2022-08-18", 5796), estreno("2022-07-21"), estreno("2022-11-17")),
	}}
	casos := []struct{ id, desde, hasta string }{
		{"primera", "2022-07-21", "2022-11-24"},
		{"segunda", "2022-11-24", "2023-05-25"},
	}
	for _, caso := range casos {
		rotacion, _ := config.Find(caso.id)
		desde, hasta, ok := RotationPeriod(config, rotacion)
		if !ok || !desde.Equal(dia(t, caso.desde)) || !hasta.Equal(dia(t, caso.hasta)) {
			t.Errorf("%s: %s a %s (ok %v), quería %s a %s", caso.id, desde.Format(time.DateOnly), hasta.Format(time.DateOnly), ok, caso.desde, caso.hasta)
		}
	}
	// los bordes: el primer día entra entero; el del estreno siguiente ya no
	primera, _ := config.Find("primera")
	desde, hasta, _ := RotationPeriod(config, primera)
	dentro := func(momento time.Time) bool { return !momento.Before(desde) && momento.Before(hasta) }
	for texto, quiere := range map[string]bool{
		"2022-07-20 23:59:59": false,
		"2022-07-21 00:00:00": true,
		"2022-11-23 23:59:59": true,
		"2022-11-24 00:00:00": false,
		"2025-02-06 00:00:00": false, // el día del rerun
	} {
		momento, err := time.ParseInLocation(time.DateTime, texto, Zone())
		if err != nil {
			t.Fatal(err)
		}
		if dentro(momento) != quiere {
			t.Errorf("%s dentro del período: %v, quería %v", texto, dentro(momento), quiere)
		}
	}
}

// TestLocal_PeriodoDeLaRotacion_LaUltima: la rotación sin otra después
// termina con las ventanas de sus propias actividades, y nunca antes de 30
// días después de su último estreno. No cuentan una ventana que empieza
// antes del período ni una de más de un año (un sistema).
func TestLocal_PeriodoDeLaRotacion_LaUltima(t *testing.T) {
	datosConActividades(t, `{
		"1": {"id": 1, "type": 2, "time": ["timer", [[2026, 11, 24], [0, 0, 0]], [[2027, 1, 6], [23, 59, 59]]]},
		"2": {"id": 2, "type": 54, "time": ["timer", [[2026, 8, 1], [0, 0, 0]], [[2027, 3, 31], [23, 59, 59]]]},
		"3": {"id": 3, "type": 2, "time": ["timer", [[2026, 9, 1], [0, 0, 0]], [[2028, 9, 1], [0, 0, 0]]]},
		"4": {"id": 4, "type": 2, "time": "stop"}
	}`)
	anterior := rotacionDePrueba("anterior", estreno("2026-04-17"))
	ultima := rotacionDePrueba("ultima", estreno("2026-08-13", 2, 3, 4), estreno("2026-11-24", 1))
	config := RotationConfig{Rotations: []RotationEntry{anterior, ultima}}
	desde, hasta, ok := RotationPeriod(config, ultima)
	if !ok || !desde.Equal(dia(t, "2026-08-13")) || !hasta.Equal(dia(t, "2027-01-07")) {
		t.Errorf("con ventanas: %s a %s (ok %v), quería 2026-08-13 a 2027-01-07", desde.Format(time.DateOnly), hasta.Format(time.DateOnly), ok)
	}
	// sin ventanas propias: 30 días después del último estreno, ese día entero
	sola := rotacionDePrueba("ultima", estreno("2026-08-13", 4), estreno("2026-11-24"))
	config = RotationConfig{Rotations: []RotationEntry{anterior, sola}}
	if _, hasta, ok := RotationPeriod(config, sola); !ok || !hasta.Equal(dia(t, "2026-12-25")) {
		t.Errorf("sin ventanas: hasta %s (ok %v), quería 2026-12-25", hasta.Format(time.DateOnly), ok)
	}
}

// TestLocal_PeriodoDeLaRotacion_SinEstrenos: una rotación sin fechas de
// estreno toma lo que cubren las ventanas de sus actividades; sin ninguna de
// las dos cosas no tiene período.
func TestLocal_PeriodoDeLaRotacion_SinEstrenos(t *testing.T) {
	datosConActividades(t, `{
		"1": {"id": 1, "type": 2, "time": ["timer", [[2024, 5, 16], [0, 0, 0]], [[2024, 6, 12], [23, 59, 59]]]},
		"2": {"id": 2, "type": 2, "time": ["timer", [[2024, 7, 25], [0, 0, 0]], [[2024, 8, 28], [23, 59, 59]]]},
		"3": {"id": 3, "type": 2, "time": "stop"}
	}`)
	sinFechas := rotacionDePrueba("a", RotationEvent{Name: "uno", Activities: []uint32{1, 2, 3}})
	config := RotationConfig{Rotations: []RotationEntry{sinFechas, rotacionDePrueba("b", estreno("2030-01-01"))}}
	desde, hasta, ok := RotationPeriod(config, sinFechas)
	if !ok || !desde.Equal(dia(t, "2024-05-16")) || !hasta.Equal(dia(t, "2024-08-29")) {
		t.Errorf("por ventanas: %s a %s (ok %v), quería 2024-05-16 a 2024-08-29", desde.Format(time.DateOnly), hasta.Format(time.DateOnly), ok)
	}
	vacia := rotacionDePrueba("c", RotationEvent{Name: "sin nada", Activities: []uint32{3}})
	if _, _, ok := RotationPeriod(config, vacia); ok {
		t.Error("una rotación sin estrenos ni ventanas no tiene período")
	}
}

// TestLocal_PeriodoDeLaRotacion_EstrenosIguales: dos rotaciones que
// empiezan el mismo día no se toman una a la otra como la siguiente.
func TestLocal_PeriodoDeLaRotacion_EstrenosIguales(t *testing.T) {
	datosConActividades(t, `{}`)
	a := rotacionDePrueba("a", estreno("2024-05-21"))
	b := rotacionDePrueba("b", estreno("2024-05-21"))
	c := rotacionDePrueba("c", estreno("2024-08-29"))
	config := RotationConfig{Rotations: []RotationEntry{a, b, c}}
	for _, rotacion := range []RotationEntry{a, b} {
		if _, hasta, ok := RotationPeriod(config, rotacion); !ok || !hasta.Equal(dia(t, "2024-08-29")) {
			t.Errorf("%s: hasta %s (ok %v), quería 2024-08-29", rotacion.ID, hasta.Format(time.DateOnly), ok)
		}
	}
}
