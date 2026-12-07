package game

// "Help me, Miss Lala!" (tipo 1001).

import (
	"math"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestOraculo_PuzzleConnect_DiaDelCliente: el día de la actividad es el de
// Activity:getDayIndex, TimeMgr:DiffDay(inicio, ahora) + 1 con el ancla de
// días del servidor.
func TestOraculo_PuzzleConnect_DiaDelCliente(t *testing.T) {
	ancla := float64(mondayReference())
	cliente := func(inicio, ahora int64) int {
		return int(math.Floor((float64(ahora)-ancla)/86400)-math.Floor((float64(inicio)-ancla)/86400)) + 1
	}
	// un inicio a mitad del día: el día cambia a medianoche, no 24 h después
	inicio := startOfDay(time.Now()).Add(-3*day + 5*time.Hour)
	config := activityConfig{Time: gamedata.Window{Start: inicio, End: inicio.Add(20 * day)}}
	for _, dt := range []time.Duration{0, time.Second, 18*time.Hour + 59*time.Minute, 19 * time.Hour, 20 * time.Hour, day, day + 20*time.Hour, 6*day + 5*time.Hour} {
		ahora := inicio.Add(dt)
		if got, want := activityDayIndex(config, ahora), cliente(inicio.Unix(), ahora.Unix()); got != want {
			t.Errorf("%v después del inicio: día %d, el cliente dice %d", dt, got, want)
		}
	}
}

