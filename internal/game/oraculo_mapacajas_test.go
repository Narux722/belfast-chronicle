package game

// Oráculos y pruebas de las casillas de munición y las cajas del mapa.

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// listaLua es una tabla Lua normalizada (mapa "1", "2"... o lista) en orden.
func listaLua(v any) []any {
	switch lista := v.(type) {
	case []any:
		return lista
	case map[string]any:
		var out []any
		for i := 1; ; i++ {
			e, ok := lista[strconv.Itoa(i)]
			if !ok {
				return out
			}
			out = append(out, e)
		}
	}
	return nil
}

// casillasDeTipo son las casillas de grids del cliente con ese tipo (4.º valor).
func casillasDeTipo(fila map[string]any, tipo float64) map[[2]uint32]bool {
	casillas := map[[2]uint32]bool{}
	for _, grid := range listaLua(fila["grids"]) {
		g := listaLua(grid)
		if len(g) == 4 && g[3] == tipo {
			casillas[[2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}] = true
		}
	}
	return casillas
}

// TestOraculo_Mapa_Suministro: cada casilla de munición de grids (tipo
// 3, AttachSupply) entra al mapa con 3 (wiki EN y CN) en su attachment; en
// 3-4, OpSupply suma min(lo que queda, máximo - munición) como doSupply, con
// el máximo de getFleetAmmo (ammo_total + la munición de la nave), y no
// manda map_update (el cliente descuenta solo).
func TestOraculo_Mapa_Suministro(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		want := casillasDeTipo(fila, gridSupply)
		got := map[[2]uint32]bool{}
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() == attachSupply {
				if cell.GetItemId() != supplyAmmo {
					t.Errorf("%d: la munición de (%d,%d) empieza con %d", id, cell.GetPos().GetRow(), cell.GetPos().GetColumn(), cell.GetItemId())
				}
				got[[2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}] = true
			}
		}
		if len(got) != len(want) {
			t.Errorf("%d: casillas de munición %v, grids tipo 3 %v", id, got, want)
		}
		for cell := range got {
			if !want[cell] {
				t.Errorf("%d: munición en %v, que no es tipo 3", id, cell)
			}
		}
	}

	const laffey = 101171
	game, cid, _ := salidaDePrueba(t, 304, []uint32{laffey}, 0)
	maximo := uint32(numero(t, capitulos["304"], "ammo_total") + numero(t, tablaCliente(t, "ship_data_statistics")[strconv.Itoa(laffey)], "ammo"))
	ctx := context.Background()
	poner := func(row, column, municion uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		group := session.info.MainGroupList[0]
		group.Pos = cellPos(row, column)
		group.Bullet = proto.Uint32(municion)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
	}
	estado := func() (uint32, uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		return session.info.MainGroupList[0].GetBullet(), session.cell(5, 6).GetItemId()
	}
	tomar := func() *protobuf.SC_13104 {
		return operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opSupply), GroupId: proto.Uint32(1)})
	}
	poner(5, 6, maximo-2)
	if r := tomar(); r.GetResult() != 0 || len(r.GetMapUpdate()) != 0 {
		t.Fatalf("OpSupply: result %d, map_update %d", r.GetResult(), len(r.GetMapUpdate()))
	}
	if municion, queda := estado(); municion != maximo || queda != supplyAmmo-2 {
		t.Errorf("tras la primera: munición %d (máximo %d), quedan %d (esperado %d)", municion, maximo, queda, supplyAmmo-2)
	}
	poner(5, 6, 0)
	tomar()
	if municion, queda := estado(); municion != supplyAmmo-2 || queda != 0 {
		t.Errorf("tras la segunda: munición %d, quedan %d (esperado %d y 0)", municion, queda, supplyAmmo-2)
	}
	if r := tomar(); r.GetResult() == 0 {
		t.Error("OpSupply con la casilla vacía pasó")
	}
	poner(5, 5, 0)
	if r := tomar(); r.GetResult() == 0 {
		t.Error("OpSupply fuera de una casilla de munición pasó")
	}
}

// TestOraculo_Mapa_CajasPorOleada: al salir, cada etapa pone box_refresh[1]
// cajas (o las casillas que tenga) en sus casillas de caja de grids (tipo
// 2), nunca en otra; la caja es de la lista de la casilla (box_list) o de la
// etapa (random_box_list) y de un tipo que el motor abre. Una oleada
// posterior pone las suyas (6-1: box_refresh 0, 0, 1, 0, 1). Cuál de la
// lista sale no tiene fuente oficial: lo dice el punto de extensión, que acá
// pone la prueba (la primera que el motor abre).
func TestOraculo_Mapa_CajasPorOleada(t *testing.T) {
	oficial(t)
	conVariable(t, &mapBoxExt, func(cellList, stageList []uint32) uint32 {
		list := cellList
		if len(list) == 0 {
			list = stageList
		}
		for _, id := range list {
			if box, ok := chapterBoxes()[id]; ok && slices.Contains([]uint32{boxDrop, boxStrategy, boxSupply}, box.Type) {
				return id
			}
		}
		return 0
	})
	cajasPorOleada(t)
}

// cajasPorOleada es el cuerpo de TestOraculo_Mapa_CajasPorOleada.
func cajasPorOleada(t *testing.T) {
	t.Helper()
	capitulos := tablaCliente(t, "chapter_template")
	revisadas := 0
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		cajas := casillasDeTipo(fila, gridBox)
		porOleada := 0
		if n, ok := elementoLua(fila["box_refresh"], 1); ok {
			porOleada = int(n)
		}
		listaEtapa := map[uint32]bool{}
		for _, v := range listaLua(fila["random_box_list"]) {
			listaEtapa[uint32(v.(float64))] = true
		}
		listaCasilla := map[[2]uint32]map[uint32]bool{}
		for _, e := range listaLua(fila["box_list"]) {
			partes := listaLua(e)
			casilla := [2]uint32{uint32(partes[0].(float64)), uint32(partes[1].(float64))}
			listaCasilla[casilla] = map[uint32]bool{}
			for _, v := range listaLua(partes[2]) {
				listaCasilla[casilla][uint32(v.(float64))] = true
			}
		}
		puestas := 0
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() != attachBox {
				continue
			}
			puestas++
			casilla := [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			if !cajas[casilla] {
				t.Errorf("%d: caja en %v, que no es tipo 2", id, casilla)
			}
			lista := listaEtapa
			if l, ok := listaCasilla[casilla]; ok {
				lista = l
			}
			if !lista[cell.GetItemId()] {
				t.Errorf("%d: la caja %d de %v no está en su lista", id, cell.GetItemId(), casilla)
			}
			if tipo := chapterBoxes()[cell.GetItemId()].Type; tipo != boxDrop && tipo != boxStrategy && tipo != boxSupply {
				t.Errorf("%d: caja %d de tipo %d, que el motor no abre", id, cell.GetItemId(), tipo)
			}
		}
		if want := min(porOleada, len(cajas)); puestas != want {
			t.Errorf("%d: %d cajas al salir, box_refresh[1] %d con %d casillas", id, puestas, porOleada, len(cajas))
		}
		if puestas > 0 {
			revisadas++
		}
	}
	if revisadas < 30 {
		t.Errorf("solo %d etapas con cajas al salir", revisadas)
	}
	session := &chapterSession{template: chapterTemplates[601]}
	session.info = newChapter(session.template, sortieFleets{}, 0)
	cuenta := func() int {
		n := 0
		for _, cell := range session.info.GetCellList() {
			if cell.GetItemType() == attachBox {
				n++
			}
		}
		return n
	}
	if cuenta() != 0 {
		t.Errorf("6-1 con cajas en la primera oleada (box_refresh[1] = 0)")
	}
	if got := len(session.spawnBoxes(2)); got != 1 || cuenta() != 1 {
		t.Errorf("6-1, tercera oleada: %d cajas (box_refresh[3] = 1)", got)
	}
}

// TestMotor_Mapa_AbrirCajas: OpBox abre la caja de la casilla de la flota
// como doOpenBox: la de estrategia suma effect_arg de effect_id a
// box_strategy_list (y la estrategia queda para usar), la de munición
// min(effect_id, máximo - munición), un cofre da lo que diga el punto de
// extensión en drop_list y al inventario; la casilla queda vacía. Fuera de
// una caja, rechazo. Lo que da cada cofre no tiene fuente oficial: acá lo
// pone la prueba (300 de oro el Supply Chest 3, un ítem el Gear Chest 102).
func TestMotor_Mapa_AbrirCajas(t *testing.T) {
	oficial(t)
	conVariable(t, &mapBoxDropsExt, func(box uint32) []*protobuf.DROPINFO {
		switch box {
		case 3:
			return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, 300)}
		case 102:
			return []*protobuf.DROPINFO{dropInfo(dropTypeItem, 30012, 1)}
		}
		return nil
	})
	abrirCajas(t)
}

// abrirCajas es el cuerpo de TestMotor_Mapa_AbrirCajas.
func abrirCajas(t *testing.T) {
	t.Helper()
	const laffey = 101171
	game, cid, flota := salidaDePrueba(t, 102, []uint32{laffey}, 0)
	ctx := context.Background()
	poner := func(caja uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		setCell(session.cell(6, 5), attachBox, caja, cellFlagActive)
		session.info.MainGroupList[0].Pos = cellPos(6, 5)
		session.info.MainGroupList[0].Bullet = proto.Uint32(0)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
	}
	abrir := func() *protobuf.SC_13104 {
		return operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opBox), GroupId: proto.Uint32(1)})
	}
	grupo := func() (*protobuf.GROUPINCHAPTER_P13, *protobuf.CHAPTERCELLINFO_P13) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		return session.info.MainGroupList[0], session.cell(6, 5)
	}

	poner(1004)
	if r := abrir(); r.GetResult() != 0 {
		t.Fatalf("caja 1004: %d", r.GetResult())
	}
	g, cell := grupo()
	if strategyList(g.GetBoxStrategyList())[strategyRepair] != 1 || cell.GetItemType() != attachNone {
		t.Errorf("caja 1004: box_strategy_list %v, casilla %v", g.GetBoxStrategyList(), cell)
	}
	vidaEnElMapa(t, game, cid, map[uint32]uint32{flota[0]: 5000})
	if r := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() != 0 {
		t.Errorf("la reparación de la caja no se pudo usar: %d", r.GetResult())
	}
	if g, _ := grupo(); strategyList(g.GetBoxStrategyList())[strategyRepair] != 0 || strategyList(g.GetShipStrategyList())[strategyRepair] != 0 {
		t.Errorf("tras usar la de la caja: tomadas %v, usadas %v (consumeOneStrategy saca de las tomadas)", g.GetBoxStrategyList(), g.GetShipStrategyList())
	}

	poner(5001)
	abrir()
	if g, _ := grupo(); g.GetBullet() != chapterBoxes()[5001].EffectID {
		t.Errorf("caja de munición: %d", g.GetBullet())
	}

	antes := recursos(t, game, cid)[ResourceGold]
	poner(3)
	r := abrir()
	if r.GetResult() != 0 || len(r.GetDropList()) != 1 || r.GetDropList()[0].GetNumber() != 300 {
		t.Errorf("Supply Chest 3: result %d, drop_list %v (300 de oro)", r.GetResult(), r.GetDropList())
	}
	if got := recursos(t, game, cid)[ResourceGold] - antes; got != 300 {
		t.Errorf("Supply Chest 3 dio %d de oro", got)
	}
	poner(102)
	r = abrir()
	if len(r.GetDropList()) != 1 || !slices.Contains([]uint32{30012, 30022, 30032, 30042}, r.GetDropList()[0].GetId()) {
		t.Errorf("Gear Chest 102: %v", r.GetDropList())
	}

	if r := abrir(); r.GetResult() == 0 {
		t.Error("OpBox sin caja pasó")
	}
}
