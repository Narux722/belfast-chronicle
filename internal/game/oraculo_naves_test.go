package game

// Oráculos de naves.

import (
	"context"
	"sort"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOraculo_Naves_PremioDeRetiro: lo que da retirar naves, que el cliente
// suma él mismo al recibir el 0 (controller/command/ship/destroyshipscommand.lua
// → view/helper/shipcalchelper.lua CalcDestoryRes):
//   - por nave (model/vo/ship.lua calReturnRes), el oro de su tipo
//     (ship_data_by_type.distory_resource_gold_ratio) y los ítems de su rareza
//     (ship_data_by_star[rarity].destory_item), sin el +1 de las reformas
//     (calReturnRes usa getConfig("rarity"), no getRarity);
//   - los ítems juntos; los del tipo virtual 20 (Specialized Core) recortados
//     a gameset.urpt_chapter_max menos lo ya juntado (aquí, nada).
func TestOraculo_Naves_PremioDeRetiro(t *testing.T) {
	estadisticas := tablaCliente(t, "ship_data_statistics")
	porTipo := tablaCliente(t, "ship_data_by_type")
	porEstrella := tablaCliente(t, "ship_data_by_star")
	virtuales := tablaCliente(t, "item_virtual_data_statistics")
	gameset := tablaCliente(t, "gameset")
	tope := numero(t, gameset["urpt_chapter_max"].(map[string]any)["description"], "2")

	// una nave retirable de cada rareza, la de menor id
	porRareza := map[int]uint32{}
	for id, template := range ownableShips {
		if template.unretirable {
			continue
		}
		fila, ok := estadisticas[strconv.Itoa(int(id))]
		if !ok {
			continue
		}
		r := int(numero(t, fila, "rarity"))
		if _, ok := porEstrella[strconv.Itoa(r)]; !ok {
			continue // naves de enemigos con rareza 18 (900485…): no se retiran
		}
		if actual, ok := porRareza[r]; !ok || id < actual {
			porRareza[r] = id
		}
	}
	var plantillas []uint32
	for _, id := range porRareza {
		plantillas = append(plantillas, id)
	}
	sort.Slice(plantillas, func(i, j int) bool { return plantillas[i] < plantillas[j] })
	if len(plantillas) < 4 {
		t.Fatalf("pocas rarezas: %v", porRareza)
	}

	// cliente
	oro := 0.0
	items := map[float64]float64{} // id del ítem que queda en la bolsa -> cantidad
	for _, id := range plantillas {
		fila := estadisticas[strconv.Itoa(int(id))]
		oro += numero(t, porTipo[strconv.Itoa(int(numero(t, fila, "type")))], "distory_resource_gold_ratio")
		rareza := strconv.Itoa(int(numero(t, fila, "rarity")))
		estrella, ok := porEstrella[rareza].(map[string]any)
		if !ok {
			t.Fatalf("ship_data_by_star sin la rareza %s", rareza)
		}
		lista, _ := estrella["destory_item"].(map[string]any)
		for _, e := range lista {
			drop := e.(map[string]any)
			tipo, item, n := drop["1"].(float64), drop["2"].(float64), drop["3"].(float64)
			if tipo == dropTypeVItem {
				v := virtuales[strconv.Itoa(int(item))].(map[string]any)
				if v["virtual_type"].(float64) == 20 {
					item = v["link_id"].(float64)
				}
			}
			items[item] += n
		}
	}
	if n, ok := items[float64(itemSpecializedCore)]; ok {
		items[float64(itemSpecializedCore)] = min(n, tope)
	}

	// motor
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, id := range plantillas {
			ship, err := tx.AddShip(id)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return nil
	})
	ctx := context.Background()
	for _, id := range ids { // AddShip las traba (auto_lock de la capa): para retirarlas
		if err := game.DB.SetShipLocked(ctx, db.SetShipLockedParams{IsLocked: false, ID: id, CommanderID: c.ID}); err != nil {
			t.Fatal(err)
		}
	}
	bolsa := func() map[float64]float64 {
		rows, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[float64]float64{}
		for _, r := range rows {
			m[float64(r.ItemID)] = float64(r.Count)
		}
		return m
	}
	antesOro, antesBolsa := recursos(t, game, c.ID)[ResourceGold], bolsa()
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.retireShips(ids) })
	if got := float64(recursos(t, game, c.ID)[ResourceGold] - antesOro); got != oro {
		t.Errorf("oro %v, el cliente %v (naves %v)", got, oro, plantillas)
	}
	despues := bolsa()
	for item, n := range items {
		if got := despues[item] - antesBolsa[item]; got != n {
			t.Errorf("ítem %v: %v, el cliente %v", item, got, n)
		}
	}
}
