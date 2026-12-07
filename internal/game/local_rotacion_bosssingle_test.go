//go:build !core

package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_BatallasDeEtapasDeJefe: las fortalezas de From Zero to Hero (5260,
// r05) se pelean con SYSTEM_BOSS_SINGLE (16). El servidor contestaba SC_40004
// vacío: sin EXP, premios, etapa ganada ni misiones (auditoría estática B).
// Ahora la victoria da los premios de la wiki, guarda la etapa y
// cuenta la pelea del día; el castillo (1004, count 1) no deja una segunda.
func TestMotor_BatallasDeEtapasDeJefe(t *testing.T) {
	rot := rotacionCon(t, 5260)
	if rot == "" {
		t.Skip("ninguna rotación abre 5260")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	config := activityConfigs[5260]
	etapas := gamedata.IDs(config.ConfigData)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	var flota []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, plantilla := range []uint32{101171, 101171, 101171} {
			ship, err := tx.AddShip(plantilla)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	pelear := func(etapa uint32, score uint32) *protobuf.SC_40004 {
		t.Helper()
		expedicion := bossSingleEnemies()[etapa].ExpeditionID
		client := clienteFalso(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemBossSingle), Data: proto.Uint32(expedicion), ShipIdList: flota}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
			return &protobuf.SC_40004{Result: proto.Uint32(r.GetResult())}
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range flota {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
		}
		client = clienteFalso(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemBossSingle), Data: proto.Uint32(expedicion), Score: proto.Uint32(score), Statistics: stats}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_40004](t, client, 40004)
	}
	// la etapa 2 pide la 1 ganada
	if r := pelear(etapas[1], scoreS); r.GetResult() == 0 {
		t.Fatal("la etapa 2 se peleó sin ganar la 1")
	}
	r := pelear(etapas[0], scoreS)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != len(flota) {
		t.Fatalf("la etapa 1: resultado %d, EXP de %d naves", r.GetResult(), len(r.GetShipExpList()))
	}
	exp := false
	for _, drop := range r.GetDropInfo() {
		if drop.GetType() == dropTypeResource && drop.GetId() == 402 && drop.GetNumber() == 30 {
			exp = true
		}
	}
	if !exp {
		t.Errorf("la etapa 1 no dio 30 de Adventure EXP (402): %v", r.GetDropInfo())
	}
	lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	bossSingleInfo(info, lists[5260])
	if len(info.GetData2List()) != 1 || info.GetData2List()[0] != bossSingleEnemies()[etapas[0]].ExpeditionID {
		t.Errorf("etapas ganadas: %v", info.GetData2List())
	}
	if cuentas := bossSingleDailyCounts(config, lists[5260], time.Now()); len(cuentas) != len(etapas) {
		t.Errorf("data1_list tiene %d lugares, el juego lee %d", len(cuentas), len(etapas))
	}
	// hasta el castillo (1004: count 1, pre 1003)
	for _, i := range []int{1, 2} {
		if r := pelear(etapas[i], scoreS); r.GetResult() != 0 {
			t.Fatalf("la etapa %d: %d", i+1, r.GetResult())
		}
	}
	if r := pelear(etapas[3], scoreA); r.GetResult() != 0 {
		t.Fatalf("el castillo: %d", r.GetResult())
	}
	lists, _ = activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if cuentas := bossSingleDailyCounts(config, lists[5260], time.Now()); cuentas[3] != 1 {
		t.Errorf("peleas del castillo hoy: %v", cuentas)
	}
	if r := pelear(etapas[3], scoreS); r.GetResult() == 0 {
		t.Error("el castillo dejó una segunda pelea el mismo día")
	}
	// una derrota no gana la etapa
	if r := pelear(etapas[4], scoreC); r.GetResult() != 0 || len(r.GetDropInfo()) != 0 {
		t.Errorf("derrota en la 5: resultado %d, premios %v", r.GetResult(), r.GetDropInfo())
	}
}
