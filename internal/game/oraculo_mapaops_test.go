package game

// Oráculos y pruebas de las operaciones del mapa (tanda 2): lo que
// espera ChapterOpRoutine de cada CS_13103, con las constantes y tablas del
// cliente.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// luaCliente lee un script del Lua del cliente (fuenteLuaCliente; la ruta,
// sin ".lua.lua"); sin él, la prueba se saltea.
func luaCliente(t *testing.T, ruta string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fuenteLuaCliente(), filepath.FromSlash(ruta)+".lua.lua"))
	if err != nil {
		t.Skipf("sin el Lua del cliente (%s): %v", ruta, err)
	}
	return string(raw)
}

// constantesLua son los números que devuelve una función del cliente sin
// argumentos ("return 1, 3, 100").
func constantesLua(t *testing.T, fuente, funcion string) []uint32 {
	t.Helper()
	m := regexp.MustCompile(`function var_0_0\.` + funcion + `\(\)\s*return ([0-9, ]+)`).FindStringSubmatch(fuente)
	if m == nil {
		t.Fatalf("%s no está en el cliente", funcion)
	}
	var valores []uint32
	for _, parte := range regexp.MustCompile(`[0-9]+`).FindAllString(m[1], -1) {
		n, _ := strconv.Atoi(parte)
		valores = append(valores, uint32(n))
	}
	return valores
}

// vidaEnElMapa pone la vida de naves de la salida activa (id -> hp_rant).
func vidaEnElMapa(t *testing.T, game *Game, commanderID uint32, vidas map[uint32]uint32) {
	t.Helper()
	ctx := context.Background()
	session, err := loadChapter(ctx, game.DB.Queries, commanderID)
	if err != nil || session == nil {
		t.Fatalf("sin salida activa: %v", err)
	}
	for _, group := range session.info.MainGroupList {
		for _, ship := range group.ShipList {
			if hp, ok := vidas[ship.GetId()]; ok {
				ship.HpRant = proto.Uint32(hp)
			}
		}
	}
	if err := session.save(ctx, game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
}

func gemasDe(t *testing.T, game *Game, commanderID uint32) uint32 {
	t.Helper()
	r := recursos(t, game, commanderID)
	return r[ResourceGem] + r[ResourceFreeGem]
}

// TestOraculo_Mapa_ReparacionDelPuerto: OpRepair repara la nave de
// act_arg_1, hundida o no, a 10000; ChapterConst.GetRepairParams da las
// gratis por día, las pagas y su precio en gemas (el cliente las cobra en
// doRepair y el servidor también); SC_13000.daily_repair_count lleva las del
// día y vuelve a 0 al cambiar el día.
func TestOraculo_Mapa_ReparacionDelPuerto(t *testing.T) {
	params := constantesLua(t, luaCliente(t, "model/const/chapterconst"), "GetRepairParams")
	if len(params) != 3 {
		t.Fatalf("GetRepairParams: %v", params)
	}
	gratis, pagas, precio := params[0], params[1], params[2]
	const laffey = 101171
	game, cid, flota := salidaDePrueba(t, 102, []uint32{laffey, laffey}, 1000)
	ctx := context.Background()
	for i := uint32(1); i <= gratis+pagas; i++ {
		vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: 0, flota[1]: 3000})
		antes := gemasDe(t, game, cid)
		r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(flota[0])})
		if r.GetResult() != 0 {
			t.Fatalf("reparación %d rechazada: %d", i, r.GetResult())
		}
		if len(r.GetShipUpdate()) != 1 || r.GetShipUpdate()[0].GetId() != flota[0] || r.GetShipUpdate()[0].GetHpRant() != fullHP {
			t.Errorf("reparación %d: ship_update %v, el cliente espera solo la nave %d a 10000", i, r.GetShipUpdate(), flota[0])
		}
		cobro := uint32(0)
		if i > gratis {
			cobro = precio
		}
		if got := antes - gemasDe(t, game, cid); got != cobro {
			t.Errorf("reparación %d cobró %d gemas, doRepair %d", i, got, cobro)
		}
		msg, err := currentChapter(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		if msg.GetDailyRepairCount() != i {
			t.Errorf("daily_repair_count %d tras %d reparaciones", msg.GetDailyRepairCount(), i)
		}
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		for _, ship := range session.info.MainGroupList[0].ShipList {
			if ship.GetId() == flota[1] && ship.GetHpRant() != 3000 {
				t.Errorf("la otra nave quedó con %d, no se reparaba", ship.GetHpRant())
			}
		}
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: 0})
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(flota[0])}); r.GetResult() == 0 {
		t.Error("una reparación más que las del día pasó")
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: fullHP})
	// el día siguiente
	ayer := startOfDay(time.Now()).Add(-24 * time.Hour).Unix()
	if err := game.DB.SetChapterRepairs(ctx, cid, ayer, gratis+pagas); err != nil {
		t.Fatal(err)
	}
	msg, err := currentChapter(ctx, game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	if msg.GetDailyRepairCount() != 0 {
		t.Errorf("daily_repair_count %d con las reparaciones de ayer", msg.GetDailyRepairCount())
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[1]: 1})
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(flota[0])}); r.GetResult() == 0 {
		t.Error("reparar una nave con la vida llena pasó")
	}
	antes := gemasDe(t, game, cid)
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(flota[1])}); r.GetResult() != 0 || gemasDe(t, game, cid) != antes {
		t.Errorf("la primera reparación del día siguiente: result %d, gemas %d -> %d (gratis)", r.GetResult(), antes, gemasDe(t, game, cid))
	}
}

// naveConEstrategia es la plantilla más baja que trae la estrategia id en su
// strategy_list, con cuántas.
func naveConEstrategia(t *testing.T, id uint32) (uint32, uint32) {
	t.Helper()
	var plantillas []uint32
	for plantilla := range ownableShips {
		for _, entry := range shipStatistics[plantilla].StrategyList {
			if entry[0] == id {
				plantillas = append(plantillas, plantilla)
			}
		}
	}
	if len(plantillas) == 0 {
		t.Fatalf("ninguna nave trae la estrategia %d", id)
	}
	plantilla := slices.Min(plantillas)
	for _, entry := range shipStatistics[plantilla].StrategyList {
		if entry[0] == id {
			return plantilla, entry[1]
		}
	}
	return plantilla, 0
}

// TestOraculo_Mapa_ReparacionDeEmergencia: la estrategia 4 ("Restore
// 10% HP to all ships in your current fleet", arg [2] del cliente) suma a
// las naves a flote, no a las hundidas; la flota la tiene por sus naves
// (ship_data_statistics strategy_list, getOwnStrategies) y cada uso suma uno
// en ship_strategy_list (consumeOneStrategy); sin usos, o con todas llenas o
// hundidas (canUseStrategy), se rechaza.
func TestOraculo_Mapa_ReparacionDeEmergencia(t *testing.T) {
	fila := tablaCliente(t, "strategy_data_template")["4"]
	arg, _ := fila.(map[string]any)["arg"].(map[string]any)
	pct, ok := elementoLua(arg, 2)
	if !ok {
		t.Fatalf("strategy_data_template[4].arg sin [2]: %v", fila)
	}
	cura := uint32(pct * fullHP / 100)
	reparadora, usos := naveConEstrategia(t, strategyRepair)
	const laffey = 101171
	game, cid, flota := salidaDePrueba(t, 102, []uint32{reparadora, laffey}, 0)
	usar := func() *protobuf.SC_13104 {
		return operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)})
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: fullHP, flota[1]: fullHP})
	if r := usar(); r.GetResult() == 0 {
		t.Error("la reparación de emergencia con todas llenas pasó (canUseStrategy)")
	}
	for i := uint32(1); i <= usos; i++ {
		vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: 0, flota[1]: 5000})
		r := usar()
		if r.GetResult() != 0 {
			t.Fatalf("uso %d de %d rechazado: %d", i, usos, r.GetResult())
		}
		if len(r.GetShipUpdate()) != 1 || r.GetShipUpdate()[0].GetId() != flota[1] || r.GetShipUpdate()[0].GetHpRant() != 5000+cura {
			t.Errorf("uso %d: ship_update %v, el cliente espera la nave a flote a %d y la hundida igual", i, r.GetShipUpdate(), 5000+cura)
		}
		session, _ := loadChapter(context.Background(), game.DB.Queries, cid)
		if got := strategyList(session.info.MainGroupList[0].GetShipStrategyList())[strategyRepair]; got != i {
			t.Errorf("ship_strategy_list[4] = %d tras %d usos", got, i)
		}
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[1]: 5000})
	if r := usar(); r.GetResult() == 0 {
		t.Error("un uso más que los de la flota pasó")
	}
	// vida cerca del tope: no pasa de 10000
	game, cid, flota = salidaDePrueba(t, 102, []uint32{reparadora}, 0)
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: fullHP - 1})
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() != 0 || r.GetShipUpdate()[0].GetHpRant() != fullHP {
		t.Errorf("con 9999: result %d, ship_update %v (tope 10000)", r.GetResult(), r.GetShipUpdate())
	}
	// una flota sin la estrategia
	game, cid, flota = salidaDePrueba(t, 102, []uint32{laffey}, 0)
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: 5000})
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() == 0 {
		t.Error("una flota sin la estrategia 4 la usó")
	}
}

