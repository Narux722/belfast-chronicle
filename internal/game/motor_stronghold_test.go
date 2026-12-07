package game

// El Stronghold de Atelier Yumia (tipo 127, 50063 en r09).

import (
	"slices"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// strongholdPrueba abre 50063 (siempre) y da un comandante.
func strongholdPrueba(t *testing.T) (*Game, db.Commander, activityConfig) {
	t.Helper()
	const act = 50063
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeStronghold {
		t.Fatalf("50063: %+v, el cliente dice tipo 127", viejo)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeStronghold, ConfigData: viejo.ConfigData, Time: gamedata.Window{Always: true}}
	t.Cleanup(func() { activityConfigs[act] = viejo })
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	return game, c, activityConfigs[act]
}

// darMateriales da los materiales de los muebles (ítems del atelier y
// dormMoney), times veces.
func darMateriales(t *testing.T, game *Game, c db.Commander, ids []uint32, times uint32) {
	t.Helper()
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range ids {
			for _, cost := range strongholdFurnitures()[id].Material {
				var err error
				if cost[0] == dropTypeRyza {
					err = tx.addAtelierItem(cost[1], cost[2]*times)
				} else {
					err = tx.AddResource(cost[1], cost[2]*times)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// mueblesDelArea son los muebles de un área, por id.
func mueblesDelArea(area uint32) []uint32 {
	var ids []uint32
	for id, f := range strongholdFurnitures() {
		if f.Type == area {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// TestOraculo_Stronghold_Mueble: el mueble 1 cuesta [1001, 138, 1] y
// [1, 6, 10] (activity_ryza_furniture, igual al cliente); hecho, queda en
// data1_list y se descuentan el ítem del atelier y el dormMoney, como lo hace
// el cliente (activityoperationcommand.lua); no se hace dos veces ni sin
// material.
func TestOraculo_Stronghold_Mueble(t *testing.T) {
	uno := strongholdFurnitures()[1]
	if uno.Type != 1 || uno.ComAdd != 5 || !slices.EqualFunc(uno.Material, [][]uint32{{1001, 138, 1}, {1, 6, 10}}, slices.Equal) {
		t.Fatalf("mueble 1: %+v, el cliente dice tipo 1, comodidad 5 y [1001,138,1] [1,6,10]", uno)
	}
	game, c, config := strongholdPrueba(t)
	hacer := func(id uint32) error {
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			return tx.makeStrongholdFurniture(config, id, diaTienda)
		})
		return err
	}
	if err := hacer(1); err == nil {
		t.Fatal("sin materiales se hizo el mueble")
	}
	darMateriales(t, game, c, []uint32{1}, 1)
	dormAntes := recursos(t, game, c.ID)[6]
	if err := hacer(1); err != nil {
		t.Fatal(err)
	}
	if got := recursos(t, game, c.ID)[6]; dormAntes-got != 10 {
		t.Fatalf("dormMoney %d -> %d: se esperaba -10", dormAntes, got)
	}
	items, err := game.DB.ListAtelierItems(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.ItemID == 138 && it.Count != 0 {
			t.Fatalf("ítem 138: quedan %d, se esperaba 0", it.Count)
		}
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(state.Data1List, 1) {
		t.Fatalf("data1_list %v sin el mueble 1", state.Data1List)
	}
	darMateriales(t, game, c, []uint32{1}, 1)
	if err := hacer(1); err == nil {
		t.Fatal("el mueble 1 se hizo dos veces")
	}
	if err := hacer(99999); err == nil {
		t.Fatal("un mueble que no existe se hizo")
	}
}

// TestOraculo_Stronghold_Premios: el área 1 da sus premios de
// config_client.rewards (comodidad 10, 25, 40, 70): con 25 de comodidad se
// cobran los dos primeros de una vez (canGetIndex 2, lo que guarda el
// cliente en data1KeyValueList[1][1]); sin un tramo nuevo, se rechaza; con 40,
// solo el tercero.
func TestOraculo_Stronghold_Premios(t *testing.T) {
	game, c, config := strongholdPrueba(t)
	premios := strongholdRewards(config, 1)
	if len(premios) != 4 || premios[0].comfort != 10 || premios[1].comfort != 25 || premios[2].comfort != 40 || premios[3].comfort != 70 {
		t.Fatalf("premios del área 1: %v, el cliente dice 10, 25, 40 y 70", premios)
	}
	muebles := mueblesDelArea(1)
	darMateriales(t, game, c, muebles, 1)
	comodidad := uint32(0)
	hechos := 0
	hacerHasta := func(meta uint32) {
		for comodidad < meta {
			id := muebles[hechos]
			enTx(t, game, c.ID, func(tx *Tx) error { return tx.makeStrongholdFurniture(config, id, diaTienda) })
			comodidad += strongholdFurnitures()[id].ComAdd
			hechos++
		}
	}
	cobrar := func() (int, error) {
		var n int
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			drops, err := tx.claimStrongholdRewards(config, 1)
			if err != nil {
				return err
			}
			n = len(drops)
			return tx.grantDrops(drops)
		})
		return n, err
	}
	if _, err := cobrar(); err == nil {
		t.Fatal("sin comodidad se cobró un premio")
	}
	hacerHasta(25)
	if comodidad >= 40 {
		t.Fatalf("comodidad %d: la prueba necesita quedar entre 25 y 40", comodidad)
	}
	if n, err := cobrar(); err != nil || n != 2 {
		t.Fatalf("con %d de comodidad: %d premios, %v; se esperaban los dos primeros", comodidad, n, err)
	}
	lists, err := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	tomados := uint32(0)
	for _, kv := range lists[config.ID][strongholdRewardList] {
		if kv.GetKey() == 1 {
			tomados = kv.GetValue()
		}
	}
	if tomados != 2 {
		t.Fatalf("data1KeyValueList[1][1] = %d, el cliente pone canGetIndex 2", tomados)
	}
	// al entrar, la lista 1 tiene que ir en SC_11200 (auditoría estática, M1)
	info := activityInfo(config, db.CommanderActivity{}, 0, nil)
	if len(info.Date1KeyValueList) == 0 || info.Date1KeyValueList[0].GetKey() != strongholdRewardList {
		t.Fatalf("activityInfo no manda la lista %d del Stronghold: %v", strongholdRewardList, info.Date1KeyValueList)
	}
	if _, err := cobrar(); err == nil {
		t.Fatal("se cobró dos veces el mismo tramo")
	}
	hacerHasta(40)
	if n, err := cobrar(); err != nil || n != 1 {
		t.Fatalf("con %d de comodidad: %d premios, %v; se esperaba solo el tercero", comodidad, n, err)
	}
}
