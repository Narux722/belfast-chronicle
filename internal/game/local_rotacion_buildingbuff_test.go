//go:build !core

package game

// Los edificios del evento (tipo 67, 30412 en r02).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_BuildingBuff_Subir: el material 59164 (virtual_type 12) suma
// a la lista 1 de la página; subir un edificio toma material[nivel] (10 y
// 15, de activity_event_building) y sube su nivel en la lista 2, como lo
// hace el cliente (activityoperationcommand.lua); en su tope (#buff = 3),
// sin material o con un edificio ajeno, rechaza; SC_11200 trae las dos
// listas que el cliente indexa.
func TestOraculo_BuildingBuff_Subir(t *testing.T) {
	// 30412 (Iris of Light and Dark) con su rotación activa, si alguna la abre
	if !conRotacionDe(t, 30412, "2026-11-29") {
		return
	}
	cafe := buildingConfigs()[1]
	if len(cafe.Buff) != 3 || len(cafe.Material) != 2 || cafe.Material[0][0][2] != 10 || cafe.Material[1][0][2] != 15 {
		t.Fatalf("edificio 1: %+v, el cliente dice 3 buffs y material 10 y 15 de 59164", cafe)
	}
	const act = 30412
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeBuildingBuff {
		t.Fatalf("30412: %+v, el cliente dice tipo 67", viejo)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildingBuff, ConfigData: viejo.ConfigData, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = viejo }()
	config := activityConfigs[act]

	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(59164), Number: proto.Uint32(25)}})
	})
	listas := func() (material, nivel uint32) {
		reply, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range reply.GetActivityList() {
			if info.GetId() != act {
				continue
			}
			claves := map[uint32]bool{}
			for _, list := range info.GetDate1KeyValueList() {
				claves[list.GetKey()] = true
				for _, kv := range list.GetValueList() {
					switch {
					case list.GetKey() == 1 && kv.GetKey() == 59164:
						material = kv.GetValue()
					case list.GetKey() == 2 && kv.GetKey() == 1:
						nivel = kv.GetValue()
					}
				}
			}
			if !claves[1] || !claves[2] {
				t.Fatalf("SC_11200 de 30412 sin las listas 1 y 2: %v", info.GetDate1KeyValueList())
			}
		}
		return material, nivel
	}
	subir := func(edificio uint32) error {
		var err error
		enTx(t, game, c.ID, func(tx *Tx) error {
			if err = tx.raiseBuilding(config, edificio); refused(err) {
				return nil
			}
			return err
		})
		return err
	}
	if m, _ := listas(); m != 25 {
		t.Fatalf("material tras el drop: %d, se esperaba 25", m)
	}
	if err := subir(1); err != nil {
		t.Fatal(err)
	}
	if m, n := listas(); m != 15 || n != 2 {
		t.Errorf("tras subir a 2: material %d nivel %d, se esperaba 15 y 2", m, n)
	}
	if err := subir(1); err != nil {
		t.Fatal(err)
	}
	if m, n := listas(); m != 0 || n != 3 {
		t.Errorf("tras subir a 3: material %d nivel %d, se esperaba 0 y 3", m, n)
	}
	if err := subir(1); err != errBuildingTop {
		t.Errorf("nivel 4: %v, se esperaba el rechazo del tope", err)
	}
	if err := subir(2); err != ErrNotEnough {
		t.Errorf("sin material: %v", err)
	}
	if err := subir(9); err != errBuildingNotOfPage {
		t.Errorf("edificio ajeno: %v", err)
	}
}
