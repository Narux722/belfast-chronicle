package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_Afinidad_PorMoralYJuramento: una victoria sube la afinidad con
// moral de 31 o más (también por encima de 100 con juramento, hasta 200), no
// la cambia de 1 a 30 y la baja con 0; SHIP_EXP la lleva como 10000 ± el
// cambio. Una nave hundida pierde 10 de moral, que va en SHIP_EXP.energy.
func TestMotor_Afinidad_PorMoralYJuramento(t *testing.T) {
	casos := []struct {
		nombre          string
		moral, afinidad uint32
		juramento       uint32
		hp              uint32
		sube, baja      bool
		moralFinal      uint32
	}{
		{"moral alta", 120, 5000, 0, 100, true, false, 120},
		{"juramentada sobre 100", 120, 15000, 1, 100, true, false, 120},
		{"sin juramento en 100", 120, 10000, 0, 100, false, false, 120},
		{"moral baja", 20, 5000, 0, 100, false, false, 20},
		{"moral 0", 0, 5000, 0, 100, false, true, 0},
		{"hundida", 50, 5000, 0, 0, true, false, 40},
	}
	for _, caso := range casos {
		ship := db.Ship{ID: 1, Energy: caso.moral, Intimacy: caso.afinidad, Propose: caso.juramento}
		exp := &protobuf.SHIP_EXP{ShipId: proto.Uint32(1)}
		settleBattleAffinity(&ship, exp, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(1), HpRest: proto.Uint32(caso.hp)}, true, 5)
		cambio := int64(exp.GetIntimacy()) - intimacyOffset
		switch {
		case caso.sube && (ship.Intimacy <= caso.afinidad || cambio != int64(ship.Intimacy)-int64(caso.afinidad)):
			t.Errorf("%s: afinidad %d -> %d (SHIP_EXP %d)", caso.nombre, caso.afinidad, ship.Intimacy, exp.GetIntimacy())
		case caso.baja && (ship.Intimacy != caso.afinidad-moraleZeroAffinityLoss || cambio != -moraleZeroAffinityLoss):
			t.Errorf("%s: afinidad %d -> %d (SHIP_EXP %d)", caso.nombre, caso.afinidad, ship.Intimacy, exp.GetIntimacy())
		case !caso.sube && !caso.baja && (ship.Intimacy != caso.afinidad || cambio != 0):
			t.Errorf("%s: afinidad %d -> %d (SHIP_EXP %d)", caso.nombre, caso.afinidad, ship.Intimacy, exp.GetIntimacy())
		}
		if ship.Energy != caso.moralFinal || exp.GetEnergy() != caso.moral-caso.moralFinal {
			t.Errorf("%s: moral %d (SHIP_EXP.energy %d)", caso.nombre, ship.Energy, exp.GetEnergy())
		}
	}
	// Operación Sirena: ni afinidad ni moral
	antes := map[uint32]db.Ship{1: {ID: 1, Energy: 50, Intimacy: 5000}}
	ships := battleShips{exps: []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(1), Intimacy: proto.Uint32(10010), Energy: proto.Uint32(10)}}, updated: []db.Ship{{ID: 1, Energy: 40, Intimacy: 5010}}}
	ships.keepAffinityAndMorale(antes)
	if ships.exps[0].GetIntimacy() != intimacyOffset || ships.exps[0].GetEnergy() != 0 || ships.updated[0].Intimacy != 5000 || ships.updated[0].Energy != 50 {
		t.Errorf("Sirena: %v %+v", ships.exps[0], ships.updated[0])
	}
}

// TestMotor_Afinidad_Secretaria: la secretaria principal gana 1,00 cada 300
// minutos hasta 90,00.
func TestMotor_Afinidad_Secretaria(t *testing.T) {
	oficial(t)
	antes, despues := secretariaTrasDosPeriodos(t)
	if esperado := min(antes+200, secretaryAffinityCap); despues != esperado {
		t.Errorf("secretaria: %d -> %d, se esperaba %d", antes, despues, esperado)
	}
}

// secretariaTrasDosPeriodos es la afinidad de la secretaria principal de un
// comandante nuevo antes y después de dos períodos de 300 minutos.
func secretariaTrasDosPeriodos(t *testing.T) (antes, despues uint32) {
	t.Helper()
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	ahora := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	secretarias, err := store.Queries.ListSecretaries(ctx, commander.ID)
	if err != nil || len(secretarias) == 0 {
		t.Skip("el comandante nuevo no tiene secretaria")
	}
	nave, err := store.Queries.GetShip(ctx, db.GetShipParams{ID: secretarias[0].ShipID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.secretaryAffinity(ahora); err != nil {
		t.Fatal(err)
	}
	if err := tx.SetActivityKeyValue(ctx, commander.ID, secretaryStore, secretaryList, 0, uint32(ahora.Unix()-2*secretaryAffinityEvery-60)); err != nil {
		t.Fatal(err)
	}
	if err := tx.secretaryAffinity(ahora); err != nil {
		t.Fatal(err)
	}
	ahoraNave, err := store.Queries.GetShip(ctx, db.GetShipParams{ID: nave.ID, CommanderID: commander.ID})
	if err != nil {
		t.Fatal(err)
	}
	return nave.Intimacy, ahoraNave.Intimacy
}
