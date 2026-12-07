//go:build !core

package game

import (
	"testing"
	"time"
)

// TestMotor_Monopoly_VueltasEnOrden: la página de 2024
// (5460, MonopolyCar2024Page) cobra sus tres premios de vuelta en orden, con
// arg1 = cobrados + 1; la de r13 (51111) sigue con las vueltas de
// MONOPOLY_AWARD_LIST.
func TestMotor_Monopoly_VueltasEnOrden(t *testing.T) {
	if !monopolyLapsInOrder()[5460] || monopolyLapsInOrder()[51111] {
		t.Fatalf("páginas en orden: %v", monopolyLapsInOrder())
	}
	tablas, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	row := tablas.configs[8]
	for n, esperado := range [][]uint32{{1, 1, 2000}, {1, 2, 200}, {5, 282, 1}} {
		got, ok := row.lapAwardAt(uint32(n+1), uint32(n))
		if !ok || len(got) != 3 || got[0] != esperado[0] || got[1] != esperado[1] || got[2] != esperado[2] {
			t.Errorf("premio %d: %v %v", n+1, got, ok)
		}
	}
	if _, ok := row.lapAwardAt(3, 0); ok {
		t.Error("cobró el tercero sin los anteriores")
	}
	if _, ok := row.lapAwardAt(4, 3); ok {
		t.Error("hay un cuarto premio")
	}
}

// TestLocal_Monopoly_SinTiradasNegativas: el tablero
// 8 (5460, r06) jugado antes del tope de 14 días tenía 51 tiradas usadas y la
// página daba 42 - 51 = -9; ahora quedan 0, y con usadas dentro del tope no
// cambia nada.
func TestLocal_Monopoly_SinTiradasNegativas(t *testing.T) {
	ahora := time.Now()
	config := activityConfig{ID: 5460, ConfigID: 8}
	for _, caso := range []struct{ usadas, quedan uint32 }{{51, 0}, {40, 2}} {
		s := monopolyState{}
		s.Data1 = uint32(ahora.AddDate(0, 0, -60).Unix())
		s.Data1List = []uint32{0, caso.usadas}
		s.normalize(config)
		tablas, err := monopolyTables()
		if err != nil {
			t.Fatal(err)
		}
		if got := s.rollsLeft(tablas.configs[8], ahora); got != int64(caso.quedan) {
			t.Errorf("%d usadas: quedan %d, se esperaban %d", caso.usadas, got, caso.quedan)
		}
	}
}

