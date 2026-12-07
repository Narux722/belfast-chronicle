//go:build !core

package game

// Tiempos casi instantáneos (fasttimers.go y los bloques
// que reenvían el estado o responden 0 al temporizador viejo en fleettech.go,
// blueprintresearch.go, commissions_run.go, technology.go, guildevents.go y
// shopping.go).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestCaract_TiemposRapidos_PorSistema(t *testing.T) {
	t.Run("config_real", func(t *testing.T) {
		// seconds 5 para todos los sistemas
		for _, sys := range fastSystems {
			if !fastOn(sys) {
				t.Errorf("%s apagado", sys)
				continue
			}
			for _, c := range [][2]int64{{3600, 5}, {6, 5}, {5, 5}, {3, 3}, {1, 1}, {0, 0}} {
				if got := fastTime64(sys, c[0]); got != c[1] {
					t.Errorf("%s: %d s -> %d, se esperaba %d", sys, c[0], got, c[1])
				}
			}
			if got := fastDuration(sys, time.Hour+300*time.Millisecond); got != 5*time.Second {
				t.Errorf("%s: 1 h -> %v", sys, got)
			}
			if got := fastTime(sys, 7200); got != 5 {
				t.Errorf("%s: fastTime 7200 -> %d", sys, got)
			}
		}
	})
	t.Run("por_sistema", func(t *testing.T) {
		config := `{"enabled": true, "seconds": 5, "systems": {
			"build": {"enabled": false},
			"lesson": {"seconds": 60},
			"research": {"seconds": 0, "factor": 0.5},
			"commission": {"factor": 0.1}}}`
		if err := conConfig(t, "fast_timers.json", texto(config), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		casos := map[string]int64{
			timerBuild:      3600, // apagado: igual
			timerLesson:     60,   // su tope
			timerResearch:   1800, // su factor, sin tope
			timerCommission: 5,    // factor 0.1 (360) y el tope general
			timerFleetTech:  5,    // el general
		}
		for sys, want := range casos {
			if got := fastTime64(sys, 3600); got != want {
				t.Errorf("%s: 3600 s -> %d, se esperaba %d", sys, got, want)
			}
		}
		if fastOn(timerBuild) || !fastOn(timerLesson) {
			t.Error("encendidos mal")
		}
	})
	t.Run("factor_redondea_arriba_y_minimo_1", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": true, "factor": 0.1}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		for _, c := range [][2]int64{{3600, 360}, {15, 2}, {2, 1}, {1, 1}} {
			if got := fastTime64(timerBuild, c[0]); got != c[1] {
				t.Errorf("%d s -> %d, se esperaba %d", c[0], got, c[1])
			}
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": false, "seconds": 5}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		for _, sys := range fastSystems {
			if fastOn(sys) || fastTime64(sys, 3600) != 3600 || fastDuration(sys, time.Hour) != time.Hour {
				t.Errorf("%s acortado con la función apagada", sys)
			}
		}
	})
}

// El temporizador viejo de Fleet Technology (CS_64003 de una investigación
// que el servidor ya terminó): con tiempos rápidos responde 0 y reenvía el
// estado (SC_64000) después; sin ellos, el rechazo de siempre.
func TestCaract_TiemposRapidos_FinFlotaTecnica(t *testing.T) {
	finalizar := func(t *testing.T) (uint32, []int) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		client := clienteFalso(c.ID)
		if err := game.handleFinishFleetTech(client, &protobuf.CS_64003{TechGroupId: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_64004](t, client, 64004).GetResult(), idsEnviados(t, client)
	}
	t.Run("encendido", func(t *testing.T) {
		r, ids := finalizar(t)
		if r != 0 || len(ids) != 2 || ids[0] != 64004 || ids[1] != 64000 {
			t.Fatalf("result %d, enviados %v; se esperaba 0 y SC_64004, SC_64000", r, ids)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": true, "seconds": 5, "systems": {"fleet_tech": {"enabled": false}}}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		r, ids := finalizar(t)
		if r == 0 || len(ids) != 1 {
			t.Fatalf("result %d, enviados %v; se esperaba el rechazo solo", r, ids)
		}
	})
}

// Al entrar, las construcciones en curso se acortan (shorten_running); sin
// shorten_running o con la función apagada, quedan como estaban.
func TestCaract_TiemposRapidos_AlEntrar(t *testing.T) {
	const plantilla = 101171
	caso := func(t *testing.T, acorta bool) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ctx := context.Background()
		ahora := time.Now().Unix()
		// una construcción empezada hace 10 s que dura una hora
		b, err := game.DB.CreateBuild(ctx, db.CreateBuildParams{CommanderID: c.ID, PoolID: 2, TemplateID: plantilla, Duration: 3600, FinishTime: ahora - 10 + 3600})
		if err != nil {
			t.Fatal(err)
		}
		if err := game.shortenRunningTimers(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		builds, err := game.DB.ListBuilds(ctx, c.ID)
		if err != nil || len(builds) != 1 {
			t.Fatalf("%v %v", builds, err)
		}
		got := builds[0]
		if !acorta {
			if got.Duration != 3600 || got.FinishTime != b.FinishTime {
				t.Fatalf("cambió: %+v", got)
			}
			return
		}
		want := fastTime(timerBuild, buildTimes[plantilla])
		if buildTimes[plantilla] == 0 {
			want = fastTime(timerBuild, 3600)
		}
		if got.Duration != want || got.FinishTime != buildStartTime(b)+int64(want) {
			t.Fatalf("duración %d fin %d; se esperaba %d y %d", got.Duration, got.FinishTime, want, buildStartTime(b)+int64(want))
		}
	}
	t.Run("encendido", func(t *testing.T) {
		if !fastTimers.shortenRunning {
			t.Fatal("shorten_running apagado en la configuración real")
		}
		caso(t, true)
	})
	t.Run("sin_shorten_running", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": true, "seconds": 5, "shorten_running": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		caso(t, false)
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "fast_timers.json", texto(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		caso(t, false)
	})
}
