package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_GatoEnFlotaDelDesafio: un gato que manda la flota 1 también
// puede ir en la flota del Extreme Challenge (102), porque el cliente mira
// las flotas regulares y las del desafío por separado; antes el servidor lo
// rechazaba y el gato no quedaba en la flota del desafío. Dentro de cada
// conjunto sigue en una sola flota.
func TestMotor_GatoEnFlotaDelDesafio(t *testing.T) {
	var template uint32
	for id := range meowfficerTemplates {
		template = id
		break
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	var gato uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		row, err := tx.CreateMeowfficer(tx.ctx, db.CreateMeowfficerParams{CommanderID: c.ID, TemplateID: template})
		gato = row.ID
		return err
	})
	// la pantalla del desafío guarda sus flotas antes que sus gatos
	for _, flota := range []uint32{fleetChallenge, fleetChallengeSubmarine} {
		client := clienteFalso(c.ID)
		if err := game.handleUpdateFleet(client, &protobuf.CS_12102{Id: proto.Uint32(flota)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_12103](t, client, 12103).GetResult(); r != 0 {
			t.Fatalf("flota %d: SC_12103 result %d", flota, r)
		}
	}
	equipar := func(flota uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		req := &protobuf.CS_25006{Groupid: proto.Uint32(flota), Pos: proto.Uint32(1), Commanderid: proto.Uint32(gato)}
		if err := game.handleEquipMeowfficer(client, req); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_25007](t, client, 25007).GetResult()
	}
	if r := equipar(fleetRegular); r != 0 {
		t.Fatalf("el gato en la flota 1: result %d", r)
	}
	if r := equipar(fleetChallenge); r != 0 {
		t.Errorf("el gato de la flota 1 en la flota del desafío: result %d", r)
	}
	if r := equipar(2); r == 0 {
		t.Error("el mismo gato quedó en las flotas 1 y 2")
	}
	if r := equipar(fleetChallengeSubmarine); r == 0 {
		t.Error("el mismo gato quedó en las dos flotas del desafío")
	}
	lista, err := fleetList(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	con := map[uint32]bool{}
	for _, group := range lista.GetGroupList() {
		for _, cat := range group.GetCommanders() {
			if cat.GetId() == gato {
				con[group.GetId()] = true
			}
		}
	}
	if !con[fleetRegular] || !con[fleetChallenge] || len(con) != 2 {
		t.Errorf("SC_12101 tiene el gato en las flotas %v, se esperaban 1 y 102", con)
	}
}
