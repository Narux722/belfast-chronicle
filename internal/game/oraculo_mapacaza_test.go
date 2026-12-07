package game

// Oráculos y pruebas del radio de caza del submarino y el apoyo sin límite.

import (
	"context"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Mapa_RadioDeCaza: para cada nave con hunting_range en la
// tabla del cliente, el nivel de una nave sin habilidades ni equipo es
// huntingrange_level hasta #hunting_range (getHuntingLv, getMaxHuntingLv), y
// el radio a cada nivel es la fila 1 más las filas 2 a ese nivel
// (Ship:getHuntingRange).
func TestOraculo_Mapa_RadioDeCaza(t *testing.T) {
	tabla := tablaCliente(t, "ship_data_statistics")
	revisadas := 0
	for _, id := range clavesNumericas(tabla) {
		fila := tabla[strconv.Itoa(id)].(map[string]any)
		filas := listaLua(fila["hunting_range"])
		if len(filas) == 0 {
			continue
		}
		ship := db.Ship{TemplateID: uint32(id)}
		base, _ := fila["huntingrange_level"].(float64)
		if got, want := shipHuntingLv(ship, nil, make([]uint32, shipEquipSlots), 1), min(int(base), len(filas)); got != want {
			t.Errorf("%d: nivel de caza %d, el cliente %d", id, got, want)
		}
		centro := cellPos(10, 10)
		for nivel := 1; nivel <= len(filas); nivel++ {
			want := map[[2]int]bool{}
			for i := 1; i <= nivel; i++ {
				for _, par := range listaLua(filas[i-1]) {
					p := listaLua(par)
					want[[2]int{10 + int(p[0].(float64)), 10 + int(p[1].(float64))}] = true
				}
			}
			got := huntingRange(ship, nivel, centro)
			if len(got) != len(want) {
				t.Errorf("%d nivel %d: %d casillas, el cliente %d", id, nivel, len(got), len(want))
				continue
			}
			for c := range want {
				if !got[c] {
					t.Errorf("%d nivel %d: falta %v", id, nivel, c)
				}
			}
		}
		revisadas++
	}
	if revisadas < 50 {
		t.Errorf("solo %d naves con radio de caza", revisadas)
	}
}

// TestMotor_Mapa_ApoyoSinLimite: si el submarino apoyó una batalla
// fuera de su radio (desde su start_pos), writeBack le gasta un "Apoyo sin
// límite" (10) a su flota (ship_strategy_list); dentro del radio, o con un
// gato en la flota de submarinos (sus habilidades de caza no están en los
// datos del motor), no.
func TestMotor_Mapa_ApoyoSinLimite(t *testing.T) {
	sub, _ := naveConEstrategia(t, strategyCallSubOutOfRange)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var flota []uint32
	var submarino uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		flota = append(flota, ship.GetId())
		if ship, err = tx.AddShip(sub); err != nil {
			return err
		}
		submarino = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := clienteFalso(c.ID)
	if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: flota}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarino}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("salida: %d", r.GetResult())
	}
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	subGroup := session.info.GetSubmarineGroupList()[0]
	ships, err := shipsByID(ctx, game.DB.Queries, c.ID, []uint32{submarino})
	if err != nil {
		t.Fatal(err)
	}
	aiding := map[uint32]db.Ship{submarino: ships[submarino]}
	usados := func() uint32 { return strategyList(subGroup.GetShipStrategyList())[strategyCallSubOutOfRange] }

	dentro := subGroup.GetStartPos()
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, dentro, aiding); err != nil {
		t.Fatal(err)
	}
	if usados() != 0 {
		t.Errorf("dentro del radio se gastó el apoyo sin límite")
	}
	lejos := cellPos(dentro.GetRow()+20, dentro.GetColumn()+20)
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, lejos, aiding); err != nil {
		t.Fatal(err)
	}
	if usados() != 1 {
		t.Errorf("fuera del radio: usados %d, el cliente gasta 1", usados())
	}
	subGroup.CommanderList = []*protobuf.COMMANDERSINFO{{Id: proto.Uint32(1), Pos: proto.Uint32(1)}}
	if err := game.useUnrestrictedSupport(ctx, c.ID, session, lejos, aiding); err != nil {
		t.Fatal(err)
	}
	if usados() != 1 {
		t.Errorf("con un gato: usados %d (no se puede saber su radio)", usados())
	}
}
