package game

// El tablero de Monopoly (tipo 51).

import (
	"math"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOraculo_Monopoly_Tiradas: las tiradas que quedan son las de la
// página (monopolyworldgame.lua activityDataUpdata, rapidseasidemonopolypage
// UpdateTurnAwards): ceil((ahora - data1) / 86400) * daily_time +
// data1_list[1] - data1_list[2].
func TestOraculo_Monopoly_Tiradas(t *testing.T) {
	cliente := func(now, data1, daily, extra, used int64) int64 {
		return int64(math.Ceil(float64(now-data1)/86400))*daily + extra - used
	}
	row := monopolyConfig{DailyTime: 3}
	const data1 = 1_780_000_000
	for _, caso := range []struct{ dt, extra, used int64 }{
		{0, 0, 0}, {1, 0, 0}, {86399, 0, 0}, {86400, 0, 0}, {86401, 0, 0},
		{5*86400 + 7, 2, 4}, {3 * 86400, 0, 9}, {-1, 0, 0}, {-86401, 0, 0},
	} {
		s := monopolyState{CommanderActivity: db.CommanderActivity{Data1: data1, Data1List: db.IDList{uint32(caso.extra), uint32(caso.used), 1, 0, 0, 0}}}
		now := time.Unix(data1+caso.dt, 0)
		if got, want := s.rollsLeft(row, now), cliente(data1+caso.dt, data1, 3, caso.extra, caso.used); got != want {
			t.Errorf("dt %d extra %d usadas %d: %d, el cliente cuenta %d", caso.dt, caso.extra, caso.used, got, want)
		}
	}
}

