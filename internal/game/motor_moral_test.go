package game

import (
	"context"
	"testing"
	"time"
)

// TestMotor_MoralSeRecupera: un tick sube 2 hasta 119 (3 con
// juramento); en el 2.º piso del dormitorio suma 3 más hasta 150, como
// BayProxy:recoverAllShipEnergy. Al entrar, la nave recupera los ticks que
// pasaron desde la última vez.
func TestMotor_MoralSeRecupera(t *testing.T) {
	casos := []struct{ moral, punto, extra, tope, esperado uint32 }{
		{100, 2, 0, 119, 102},
		{118, 2, 0, 119, 119},
		{119, 2, 0, 119, 119},
		{118, 3, 0, 119, 119},
		{140, 2, 3, 150, 145},
		{149, 2, 3, 150, 150},
	}
	for _, caso := range casos {
		if got := moraleTick(caso.moral, caso.punto, caso.extra, caso.tope, 150); got != caso.esperado {
			t.Errorf("%+v: %d", caso, got)
		}
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	ahora := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	ship, err := tx.AddShip(201211)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.SetShipEnergy(ctx, commander.ID, ship.GetId(), 50); err != nil {
		t.Fatal(err)
	}
	if err := tx.recoverMorale(commander, ahora); err != nil {
		t.Fatal(err)
	}
	tick := energyTick(commander, ahora.Unix()).GetEnergyAutoIncreaseTime()
	if err := tx.SetActivityKeyValue(ctx, commander.ID, moraleStore, moraleList, 0, tick-10*energyRecoverTime); err != nil {
		t.Fatal(err)
	}
	if err := tx.recoverMorale(commander, ahora); err != nil {
		t.Fatal(err)
	}
	ships, err := store.Queries.ListShipsByCommander(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ships {
		if s.ID == ship.GetId() && s.Energy != 70 {
			t.Errorf("moral después de 10 ticks: %d, se esperaba 70", s.Energy)
		}
	}
}
