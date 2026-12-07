//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_Monopoly_TableroR06: el
// tablero de Manjuu Grand Prix Season 3 (5460 de r06, config 8) no estaba en
// monopoly.json y sus casillas no tenían evento: se tiraba pero no daba nada.
// Sus eventos 601-625 son los de r13 (mismas historias) y dan lo mismo.
func TestLocal_Monopoly_TableroR06(t *testing.T) {
	for icon, rango := range map[string][2]uint32{"icon_2": {601, 603}, "icon_5": {604, 606}, "icon_4": {607, 622}, "icon_1": {623, 625}, "icon_3": {601, 625}} {
		for range 20 {
			if e := localMonopolyEvent(8, icon); e < rango[0] || e > rango[1] {
				t.Fatalf("casilla %s del tablero 8: evento %d, se esperaba %d-%d", icon, e, rango[0], rango[1])
			}
		}
	}
	for drop, esperado := range map[uint32][3]uint32{902792: {1, 1, 100}, 902799: {2, 15008, 10}, 902814: {2, 15003, 1}} {
		got := localMonopolyDrops(drop)
		if len(got) != 1 || got[0].GetType() != esperado[0] || got[0].GetId() != esperado[1] || got[0].GetNumber() != esperado[2] {
			t.Errorf("drop %d: %v, se esperaba %v", drop, got, esperado)
		}
	}
}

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

// TestLocal_Monopoly_TopeDeDias: con max_days 14, las tiradas del
// tablero 8 cuentan como mucho 14 días: data1 no queda antes de 13 días
// atrás; un inicio más nuevo queda igual; el tablero 9, sin tope, igual.
func TestLocal_Monopoly_TopeDeDias(t *testing.T) {
	ahora := time.Now()
	viejo := uint32(ahora.AddDate(0, 0, -60).Unix())
	got := localMonopolyRollStart(8, viejo, ahora)
	dias := (ahora.Unix() - int64(got) + 86399) / 86400
	if dias != 14 {
		t.Errorf("tablero 8 con inicio hace 60 días: %d días de tiradas, se esperaban 14", dias)
	}
	nuevo := uint32(ahora.AddDate(0, 0, -3).Unix())
	if got := localMonopolyRollStart(8, nuevo, ahora); got != nuevo {
		t.Errorf("inicio de hace 3 días movido a %d", got)
	}
	if got := localMonopolyRollStart(9, viejo, ahora); got != viejo {
		t.Errorf("tablero 9 sin tope movido")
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

// TestLocal_Monopoly_TableroR01 (auditoría de clases de falla, 2026-12-06):
// el tablero de Akashi's Gratitude (4538 de r01, config 7) tampoco estaba en
// monopoly.json. Sus casillas dan lo que dicen sus historias.
func TestLocal_Monopoly_TableroR01(t *testing.T) {
	for icon, rango := range map[string][2]uint32{"icon_2": {504, 506}, "icon_5": {508, 510}, "icon_1": {511, 526}, "icon_6": {529, 531}} {
		for range 20 {
			if e := localMonopolyEvent(7, icon); e < rango[0] || e > rango[1] {
				t.Fatalf("casilla %s del tablero 7: evento %d, se esperaba %d-%d", icon, e, rango[0], rango[1])
			}
		}
	}
	for drop, esperado := range map[uint32][3]uint32{98219: {1, 1, 100}, 98228: {2, 15008, 150}, 98241: {2, 15003, 1}} {
		got := localMonopolyDrops(drop)
		if len(got) != 1 || got[0].GetType() != esperado[0] || got[0].GetId() != esperado[1] || got[0].GetNumber() != esperado[2] {
			t.Errorf("drop %d: %v, se esperaba %v", drop, got, esperado)
		}
	}
}
