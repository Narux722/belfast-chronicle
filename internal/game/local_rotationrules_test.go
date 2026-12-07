//go:build !core

package game

// Reglas que la rotación activa pone en las tablas para que sus
// eventos funcionen (capa, gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// conRotacionPropia corre el resto de la prueba en otro proceso con una
// rotación agregada al archivo y activa desde hoy; false en el que la lanzó.
func conRotacionPropia(t *testing.T, rotacion map[string]any) bool {
	t.Helper()
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	lista, _ := config["rotations"].([]any)
	config["rotations"] = append(lista, rotacion)
	config["active"] = rotacion["id"]
	config["activated_at"] = hoyDelServidor()
	nuevo, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo))})
}

// Los mapas de una corrida borrada nombran en el cliente la actividad de su
// último rerun (Aquilifer's Ballade 2022: on_activity 5597, de 2024, que la
// rotación no abre): con la rotación activa apuntan a la actividad de mapas
// abierta de su evento (la primera parte), y los de un evento que el cliente
// trae completo quedan como están. Las reglas propias de la rotación ("rules")
// se aplican con ella.
func TestLocal_Rotacion_MapasDeCorridaBorradaYReglasPropias(t *testing.T) {
	rotacion := map[string]any{
		"id":   "zz-mapas",
		"name": "prueba de mapas de una corrida borrada",
		"events": []any{
			map[string]any{"name": "Aquilifer's Ballade", "activities": []any{4471, 4472}},
			map[string]any{"name": "Dreamwaker's Butterfly", "activities": []any{4451, 4452}},
		},
		"rules": map[string]any{
			"mini_game_hub": []any{map[string]any{"ids": []any{50}, "set": map[string]any{"act_id": 4471}}},
		},
	}
	if !conRotacionPropia(t, rotacion) {
		return
	}
	mapas, err := gamedata.Table[struct {
		OnActivity uint32 `json:"on_activity"`
	}]("expedition_data_by_map")
	if err != nil {
		t.Fatal(err)
	}
	for _, mapa := range []uint32{1660001, 1660002, 1660011, 1660025, 1660026} {
		if got := mapas[mapa].OnActivity; got != 4471 {
			t.Errorf("mapa %d: on_activity %d, se esperaba 4471 (la actividad de mapas abierta de su evento)", mapa, got)
		}
	}
	// los de Dreamwaker's Butterfly ya nombran una actividad abierta: no cambian
	if got := mapas[1410002].OnActivity; got != 4451 {
		t.Errorf("mapa 1410002: on_activity %d, se esperaba 4451 (como en el cliente)", got)
	}
	if got := miniGameHub[50].ActID; got != 4471 {
		t.Errorf("regla propia de la rotación: hub 50 act_id %d, se esperaba 4471", got)
	}
	if _, abierta := openActivity(4472, time.Now()); !abierta {
		t.Error("4472 no está abierta con la rotación que la nombra")
	}
}

// Los capítulos que una actividad de mapas abierta lista y que el cliente ata
// a la actividad de otra corrida (cerrada con la rotación): quedan atados a la
// abierta; el juego rechaza la salida si la actividad atada no corre.
func TestLocal_Rotacion_CapitulosDeOtraCorrida(t *testing.T) {
	rotacion := map[string]any{
		"id":   "zz-capitulos",
		"name": "prueba de capítulos atados a otra corrida",
		"events": []any{
			map[string]any{"name": "Anthem of Remembrance", "activities": []any{4940}},
			map[string]any{"name": "Dreamwaker's Butterfly", "activities": []any{4451, 4452}},
		},
	}
	if !conRotacionPropia(t, rotacion) {
		return
	}
	capitulos, err := gamedata.Table[struct {
		ActID uint32 `json:"act_id"`
	}]("chapter_template")
	if err != nil {
		t.Fatal(err)
	}
	for _, capitulo := range []uint32{1730001, 1730002, 1730003} {
		if got := capitulos[capitulo].ActID; got != 4940 {
			t.Errorf("capítulo %d: act_id %d, se esperaba 4940 (la actividad de mapas abierta que lo lista)", capitulo, got)
		}
	}
	// los de Dreamwaker's Butterfly ya están atados a una abierta: no cambian
	if got := capitulos[1410001].ActID; got != 4451 && got != 4452 {
		t.Errorf("capítulo 1410001: act_id %d, se esperaba el del cliente (4451 o 4452)", got)
	}
}

// Dos construcciones limitadas del mismo pool en una rotación: la de id mayor
// queda en el pool y la otra abre en un pool propio (copia de la fila del
// suyo), con su config_id y los tickets de su evento apuntando a él; ninguna
// queda cerrada.
func TestLocal_Rotacion_PoolPropioPorBanner(t *testing.T) {
	rotacion := map[string]any{
		"id":   "zz-pools",
		"name": "prueba de dos banners del mismo pool",
		"events": []any{
			map[string]any{"name": "Parallel Superimposition", "activities": []any{5758, 5747}},
			map[string]any{"name": "Revelations of Dust", "activities": []any{5853, 5858}},
		},
	}
	if !conRotacionPropia(t, rotacion) {
		return
	}
	ahora := time.Now()
	for _, id := range []uint32{5758, 5853} {
		if _, abierta := openActivity(id, ahora); !abierta {
			t.Errorf("la construcción %d quedó cerrada", id)
		}
	}
	if got := activityConfigs[5853].ConfigID; got != 10 {
		t.Errorf("5853 (la de id mayor): pool %d, se esperaba 10", got)
	}
	if got := activityConfigs[5758].ConfigID; got != 1001 {
		t.Errorf("5758: pool %d, se esperaba el propio 1001", got)
	}
	pools, err := gamedata.Table[struct {
		Type uint32 `json:"type"`
		Icon string `json:"icon"`
	}]("ship_data_create_material")
	if err != nil {
		t.Fatal(err)
	}
	if pools[1001] != pools[10] || pools[1001].Type == 0 {
		t.Errorf("el pool 1001 no es copia del 10: %+v y %+v", pools[1001], pools[10])
	}
	var pagados []uint32
	if err := json.Unmarshal(activityConfigs[5747].ConfigData, &pagados); err != nil || len(pagados) != 1 || pagados[0] != 1001 {
		t.Errorf("los tickets 5747 pagan %v, se esperaba [1001]", pagados)
	}
	if err := json.Unmarshal(activityConfigs[5858].ConfigData, &pagados); err != nil || len(pagados) != 1 || pagados[0] != 10 {
		t.Errorf("los tickets 5858 (del banner que queda en el pool) pagan %v, se esperaba [10]", pagados)
	}
}

// Méritos de comisiones (actividad tipo 11, motor): con una abierta, una
// comisión de una hora da 12 de la moneda de su tienda (uno cada 5 minutos,
// gametip commission_event_tip); sin ninguna abierta, nada.
func TestMotor_MeritosDeComisiones(t *testing.T) {
	rotacion := map[string]any{
		"id":     "zz-meritos",
		"name":   "prueba de méritos de comisiones",
		"events": []any{map[string]any{"name": "Black Friday 2023", "activities": []any{5078, 5079}}},
	}
	if !conRotacionPropia(t, rotacion) {
		return
	}
	moneda, ok := commissionMeritShops()[5078]
	if !ok || moneda[1] == 0 {
		t.Fatalf("la actividad 5078 no tiene moneda de tienda: %v", commissionMeritShops())
	}
	drops := commissionMerits(3600, time.Now())
	if len(drops) != 1 || drops[0].GetType() != moneda[0] || drops[0].GetId() != moneda[1] || drops[0].GetNumber() != 12 {
		t.Errorf("una comisión de una hora dio %v; se esperaban 12 de %v", drops, moneda)
	}
	if drops := commissionMerits(299, time.Now()); len(drops) != 0 {
		t.Errorf("una comisión de menos de 5 minutos dio %v", drops)
	}
	if drops := commissionMerits(3600, time.Now().AddDate(3, 0, 0)); len(drops) != 0 {
		t.Errorf("con la actividad terminada dio %v", drops)
	}
}
