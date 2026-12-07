package game

// Oráculos de mapas y batalla:
// cada cálculo que el cliente hace sobre algo que el servidor decide, con la
// fórmula del cliente portada y citada, contra el motor.

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// numero es un campo numérico de una fila del cliente (normalizada: float64).
func numero(t *testing.T, fila any, campo string) float64 {
	t.Helper()
	m, ok := fila.(map[string]any)
	if !ok {
		t.Fatalf("fila sin campos: %#v", fila)
	}
	v, ok := m[campo].(float64)
	if !ok {
		t.Fatalf("campo %s no numérico: %#v", campo, m[campo])
	}
	return v
}

// clavesNumericas son las claves de una tabla del cliente, ordenadas.
func clavesNumericas(tabla map[string]any) []int {
	var ids []int
	for k := range tabla {
		if id, err := strconv.Atoi(k); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// TestOraculo_Mapas_PetroleoPorNave: el petróleo que cuesta una nave en una
// batalla, como lo calcula el cliente (model/vo/ship.lua
// getStartBattleExpend y getEndBattleExpend):
//   - al empezar, oil_at_start, salvo los submarinos (ShipType.SubShipType:
//     QianTing 8, QianMu 17, FengFanS 22, de model/const/shiptype.lua), que no pagan;
//   - al ganar, floor(oil_at_end × fight_oil_ratio / 10000), con la fila de
//     ship_level del nivel o la última si el nivel la pasa
//     (framework/levelexp.lua getConfigFromLevel1).
//
// El motor lo usa en las Daily Raids (battleStartOil, battleEndOil).
func TestOraculo_Mapas_PetroleoPorNave(t *testing.T) {
	plantillas := tablaCliente(t, "ship_data_template")
	estadisticas := tablaCliente(t, "ship_data_statistics")
	niveles := tablaCliente(t, "ship_level")
	ultimoNivel := slices.Max(clavesNumericas(niveles))
	submarinos := []float64{8, 17, 22}
	ratio := func(nivel int) float64 {
		fila, ok := niveles[strconv.Itoa(nivel)]
		if !ok {
			fila = niveles[strconv.Itoa(ultimoNivel)]
		}
		return numero(t, fila, "fight_oil_ratio")
	}
	revisadas := 0
	for id := range ownableShips {
		plantilla, ok := plantillas[strconv.Itoa(int(id))]
		if !ok {
			continue // nave que el cliente no tiene (no debería haber)
		}
		tipo := numero(t, estadisticas[strconv.Itoa(int(id))], "type")
		for _, nivel := range []int{1, 2, 50, 70, 99, 100, 120, ultimoNivel, ultimoNivel + 5} {
			inicio := numero(t, plantilla, "oil_at_start")
			if slices.Contains(submarinos, tipo) {
				inicio = 0
			}
			fin := math.Floor(numero(t, plantilla, "oil_at_end") * ratio(nivel) / 10000)
			naves := map[uint32]db.Ship{1: {TemplateID: id, Level: uint32(nivel)}}
			if got := battleStartOil(naves); float64(got) != inicio {
				t.Errorf("nave %d nivel %d: inicio %d, el cliente %v", id, nivel, got, inicio)
			}
			if got := battleEndOil(naves); float64(got) != fin {
				t.Errorf("nave %d nivel %d: fin %d, el cliente %v", id, nivel, got, fin)
			}
			revisadas++
		}
	}
	if revisadas == 0 {
		t.Fatal("ninguna nave revisada")
	}
}

// TestOraculo_Mapas_PetroleoBatallaCampana: una batalla de campaña cuesta
// petróleo dos veces, y el cliente lo descuenta él mismo, así que el
// servidor tiene que cobrar lo mismo para que los dos no se separen:
//   - al empezar (CS_40001), la suma de getStartBattleExpend de la flota
//     (mod/battle/command/gate/battlegatescenario.lua Entrance: consume
//     oil = getFleetCost(...).oil, porque battle_cost_template[1].oil_cost > 0);
//   - al ganar (CS_40003, rango mayor que C), la suma de getEndBattleExpend
//     (battlegatescenario.lua Exit → GeneralPlayerCosume), recortada por
//     use_oil_limit solo en modo limpieza (chapter.lua GetLimitOilCost).
//
// Antes el motor no cobraba ninguno de los dos en la campaña.
func TestOraculo_Mapas_PetroleoBatallaCampana(t *testing.T) {

	plantillas := tablaCliente(t, "ship_data_template")
	niveles := tablaCliente(t, "ship_level")
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
	const laffey = 101171 // destructor: paga al empezar y al terminar
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 1000)
	})
	// cliente: nivel 1 de las dos naves
	inicio := 2 * numero(t, plantillas[strconv.Itoa(laffey)], "oil_at_start")
	fin := 2 * math.Floor(numero(t, plantillas[strconv.Itoa(laffey)], "oil_at_end")*numero(t, niveles["1"], "fight_oil_ratio")/10000)

	client := clienteFalso(c.ID)
	salida := &protobuf.CS_13101{Id: proto.Uint32(101), Fleet: &protobuf.FLEET_INFO{
		Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
	}}
	if err := game.handleTracking13101(client, salida); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("salida a 1-1 rechazada: %d", r.GetResult())
	}
	// la flota, sobre un enemigo
	session, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("sin capítulo activo: %v", err)
	}
	var enemigo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			enemigo = cell
			break
		}
	}
	if enemigo == nil {
		t.Fatal("1-1 sin enemigos al entrar")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemigo.GetPos().GetRow(), enemigo.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}

	antes := recursos(t, game, c.ID)[ResourceOil]
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, ShipIdList: ids}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 rechazado: %d", r.GetResult())
	}
	despuesInicio := recursos(t, game, c.ID)[ResourceOil]
	if got := float64(antes - despuesInicio); got != inicio {
		t.Errorf("al empezar se cobró %v de petróleo, el cliente descuenta %v", got, inicio)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range ids {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
	}
	fin40003 := &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}
	if err := game.handleFinishStage(client, fin40003); err != nil {
		t.Fatal(err)
	}
	if got := float64(despuesInicio - recursos(t, game, c.ID)[ResourceOil]); got != fin {
		t.Errorf("al ganar se cobró %v de petróleo, el cliente descuenta %v", got, fin)
	}
}

// TestOraculo_Mapas_TiempoDelTraspaso: lo que dura cada salida de un
// Operational Handover de campaña, a partir del mejor tiempo registrado
// (model/proxy/chapterautoproxy.lua GetFixTime, TYPE.SLG):
// floor(récord × time_rate) + time_correction de chapter_auto_statistics; sin
// fila, el récord. El motor lo usa para el tiempo del día y para el fin de
// cada salida (chapterAutoFixTime).
func TestOraculo_Mapas_TiempoDelTraspaso(t *testing.T) {
	filas := tablaCliente(t, "chapter_auto_statistics")
	if len(filas) == 0 {
		t.Fatal("chapter_auto_statistics vacía")
	}
	for _, id := range clavesNumericas(filas) {
		fila := filas[strconv.Itoa(id)]
		for _, record := range []uint32{1, 30, 61, 95, 300, 1000, 3600} {
			want := math.Floor(float64(record)*numero(t, fila, "time_rate")) + numero(t, fila, "time_correction")
			if got := chapterAutoFixTime(uint32(id), record); float64(got) != want {
				t.Errorf("etapa %d récord %d: %d s, el cliente %v", id, record, got, want)
			}
		}
	}
	// una etapa sin fila: el récord tal cual
	sinFila := uint32(1)
	for ; ; sinFila++ {
		if _, ok := filas[fmt.Sprint(sinFila)]; !ok {
			break
		}
	}
	if got := chapterAutoFixTime(sinFila, 123); got != 123 {
		t.Errorf("etapa %d sin fila: %d s, el cliente 123", sinFila, got)
	}
}
