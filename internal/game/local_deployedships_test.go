//go:build !core

package game

// La estrella "Deployed ships ≤ N" con submarinos (decisión del
// usuario del 2026-12-02; local_deployedships.go).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// salidaConSubmarino sale a 3-4 con dos Laffey y una flota de un submarino y
// da el init_ship_count que manda el servidor (el orignalShipCount con el
// que el cliente evalúa la estrella de tipo 4).
func salidaConSubmarino(t *testing.T) uint32 {
	t.Helper()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	sub := submarinoDePrueba(t)
	var flota []uint32
	var submarino uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		ship, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		submarino = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := clienteFalso(c.ID)
	salida := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: flota}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarino}}},
	}}
	if err := game.handleTracking13101(client, salida); err != nil {
		t.Fatal(err)
	}
	r := primero[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 {
		t.Fatalf("salida a 3-4 con submarino rechazada: %d", r.GetResult())
	}
	return r.GetCurrentChapter().GetInitShipCount()
}

// TestLocal_Mapa_SubmarinosEnLaEstrella: con deployed_ships_count_submarines
// (prendida en chapter_stars.json) el submarino cuenta en init_ship_count;
// apagada, cuentan solo las flotas de superficie, como el motor.
func TestLocal_Mapa_SubmarinosEnLaEstrella(t *testing.T) {
	t.Run("prendida", func(t *testing.T) {
		if got := salidaConSubmarino(t); got != 3 {
			t.Errorf("init_ship_count %d, con el submarino son 3", got)
		}
	})
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"chapter_stars.json": texto(`{"enabled": true, "all_stars_on_win": true}`)}) {
			return
		}
		if got := salidaConSubmarino(t); got != 2 {
			t.Errorf("init_ship_count %d, sin la opción son las 2 de superficie", got)
		}
	})
}
