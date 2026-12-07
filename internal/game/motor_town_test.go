package game

// La posada de Springtide Inn (tipo 135).

import (
	"testing"
	"time"
)

// TestOraculo_Town_Nivel: el nivel de la posada es TownActivity2:TownLevel
// (copiada paso a paso), con sus bordes: el primer nivel cuya suma de
// level_up_gold no alcanza el oro ganado; pasado el último, uno más;
// justo en el último, 0.
func TestOraculo_Town_Nivel(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town := tables.configs[50434]
	cliente := func(oro uint64) uint32 {
		var lista []uint64
		suma := uint64(0)
		for _, g := range town.LevelUpGold {
			suma += g
			lista = append(lista, suma)
		}
		nivel, i := uint32(0), 0
		for {
			if oro < lista[i] {
				nivel = uint32(i + 1)
				break
			} else if i+1 < len(lista) {
				i++
			} else {
				break
			}
		}
		if oro > lista[len(lista)-1] {
			nivel = uint32(len(lista) + 1)
		}
		return nivel
	}
	total := uint64(0)
	for _, g := range town.LevelUpGold {
		total += g
	}
	for _, oro := range []uint64{0, 7999, 8000, 23999, 24000, 1_000_000, total - 1, total, total + 1, 99_999_999_999} {
		if got, want := town.townLevel(oro), cliente(oro); got != want {
			t.Errorf("oro %d: nivel %d, el cliente dice %d", oro, got, want)
		}
	}
}

// TestOraculo_Town_Produccion: un local produce type_param por segundo
// desde su inicio hasta gold_time_limit (6 h; TownWorkplace2:OnStartTime);
// el oro usable es el guardado hasta el tope del depósito (GetTotalGold).
func TestOraculo_Town_Produccion(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town, rows := tables.configs[50434], tables.places
	ahora := time.Now()
	s := townState{places: map[uint32]uint32{1: 2, 2: 21}, starts: map[uint32]uint32{1: uint32(ahora.Add(-10 * time.Hour).Unix())}, stored: 50000}
	if got := s.produced(1, town, rows, ahora); got != 100*21600 {
		t.Errorf("10 h del restaurante 2: %d (100 × 21.600, el tope de 6 h)", got)
	}
	s.starts[1] = uint32(ahora.Add(-time.Hour).Unix())
	if got := s.produced(1, town, rows, ahora); got != 100*3600 {
		t.Errorf("1 h: %d (360.000)", got)
	}
	if got := s.usable(rows); got != 20000 {
		t.Errorf("usable con 50.000 guardados y el depósito 1: %d (20.000)", got)
	}
}

