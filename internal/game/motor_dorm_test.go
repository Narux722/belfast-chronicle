package game

// Los bonos de EXP del dormitorio (playerbuffs.go): las comidas dan su buff
// por SC_11015, el login lo manda, y la liquidación (SC_19027) multiplica cada
// tick por 1 + Σ benefit_effect/100 de los buffs dorm_exp activos, como
// BackYardShipCard:GetBaseExp [cliente: useitemcommand.lua, addfoodcommand.lua,
// playerproxy.lua on(11015), commonbuff.lua, activitybuff.lua, buffhelper.lua,
// backyardshipcard.lua].

import (
	"math"
	"testing"
)

// TestMotor_Dorm_TicksDeUnBuff: los ticks i (first..last) terminan en load +
// i × period y cuentan dentro de [from, to].
func TestMotor_Dorm_TicksDeUnBuff(t *testing.T) {
	const load, period, fed = 1000, 15, 40
	casos := []struct {
		buff dormBuff
		want float64
	}{
		{dormBuff{effect: 100, to: load + 10*period}, 10},
		{dormBuff{effect: 100, to: load + 10*period - 1}, 9},
		{dormBuff{effect: 100, to: load - 1}, 0},
		{dormBuff{effect: 100}, 40},
		{dormBuff{effect: 100, from: load + 20*period}, 21},
		{dormBuff{effect: 100, from: load + 20*period + 1, to: load + 30*period}, 10},
		{dormBuff{effect: 50, to: load + 2000*period}, 20},
	}
	for _, caso := range casos {
		if got := dormBuffTicks([]dormBuff{caso.buff}, load, period, 1, fed); math.Abs(got-caso.want) > 1e-9 {
			t.Errorf("%+v: %v, se esperaba %v", caso.buff, got, caso.want)
		}
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100, to: load + 10*period}}, load, period, 5, 8); got != 4 {
		t.Errorf("ticks 5..8 con el buff hasta el 10: %v, se esperaba 4", got)
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100}}, load, period, 41, 40); got != 0 {
		t.Errorf("sin ticks: %v", got)
	}
}

