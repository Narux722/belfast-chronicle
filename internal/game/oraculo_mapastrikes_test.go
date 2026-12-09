package game

// Pruebas de las estrategias de ataque del mapa.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapaConApoyo deja guardada una salida a la etapa con una flota (naves 1)
// y una de apoyo (nave 2), sus estrategias dadas, y la devuelve.
func mapaConApoyo(t *testing.T, game *Game, commanderID, etapa uint32, limpieza bool) *chapterSession {
	t.Helper()
	fleets := sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}
	session := &chapterSession{template: chapterTemplateFor(etapa, limpieza)}
	session.info = newChapter(session.template, fleets, 0)
	for _, cell := range session.info.CellList { // el mapa vacío
		setCell(cell, attachNone, 0, cellFlagActive)
	}
	setLoopMode(session.info, &protobuf.CS_13101{}, limpieza)
	giveSupportStrategies(session)
	if err := session.save(context.Background(), game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
	return session
}

// enemigoEn pone un enemigo (o el jefe) en la salida guardada.
func enemigoEn(t *testing.T, game *Game, commanderID uint32, celdas map[[2]uint32]uint32) {
	t.Helper()
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, commanderID)
	for pos, kind := range celdas {
		cell := session.cell(pos[0], pos[1])
		if cell == nil {
			t.Fatalf("sin casilla %v", pos)
		}
		setCell(cell, kind, 1, cellFlagActive)
	}
	if err := session.save(ctx, game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
}

// casillasLibres son casillas transitables de la etapa: una fila con cinco
// columnas seguidas y la de arriba.
func zonaDeAtaque(t *testing.T, template *chapterTemplate) (uint32, uint32) {
	t.Helper()
	transitable := map[[2]uint32]bool{}
	for _, g := range template.grids {
		transitable[[2]uint32{g.row, g.column}] = g.walkable
	}
	for _, g := range template.grids {
		if g.row < 1 || g.column < 2 {
			continue
		}
		ok := true
		for dr := uint32(0); dr <= 1; dr++ {
			for c := g.column - 2; c <= g.column+2; c++ {
				ok = ok && transitable[[2]uint32{g.row - dr, c}]
			}
		}
		if ok {
			return g.row, g.column
		}
	}
	t.Fatal("sin una zona de 2 × 5 transitable")
	return 0, 0
}

// TestMotor_Mapa_ApoyoAereo: la flota de apoyo de 15-x trae 2 ataques
// aéreos (1 en limpieza) en box_strategy_list; cada uno, con ActType
// TargetDown, saca el 10 % de vida (item_data + 1000) a cada enemigo que no
// es jefe en las filas fila-1 y fila, columnas columna±2 (W EN, medium), los
// manda en map_update y gasta un uso; sin usos, rechazo.
func TestMotor_Mapa_ApoyoAereo(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	session := mapaConApoyo(t, game, c.ID, 1501, false)
	apoyo := session.info.GetSupportGroupList()[0]
	if strategyList(apoyo.GetBoxStrategyList())[strategyAirSupport] != airSupportUses || strategyList(apoyo.GetBoxStrategyList())[strategyExpel] != expelUses {
		t.Fatalf("estrategias de la flota de apoyo: %v", apoyo.GetBoxStrategyList())
	}
	row, column := zonaDeAtaque(t, session.template)
	dentro, arriba, fuera, jefe := [2]uint32{row, column + 2}, [2]uint32{row - 1, column - 2}, [2]uint32{row - 2, column}, [2]uint32{row, column}
	enemigoEn(t, game, c.ID, map[[2]uint32]uint32{dentro: attachEnemy, arriba: attachEnemy, jefe: attachBoss})
	if cell := session.cell(fuera[0], fuera[1]); cell != nil && session.walkableCell(fuera[0], fuera[1]) {
		enemigoEn(t, game, c.ID, map[[2]uint32]uint32{fuera: attachEnemy})
	}
	atacar := func() *protobuf.SC_13104 {
		return operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(apoyo.GetId()), ActArg_1: proto.Uint32(strategyAirSupport), ActArg_2: proto.Uint32(row), ActArg_3: proto.Uint32(column)})
	}
	r := atacar()
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeTargetDown {
		t.Fatalf("apoyo aéreo: result %d, ai_act_list %v", r.GetResult(), r.GetAiActList())
	}
	golpeadas := map[[2]uint32]uint32{}
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		golpeadas[[2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}] = cell.GetItemData()
	}
	if golpeadas[dentro] != airSupportDamage || golpeadas[arriba] != airSupportDamage || len(golpeadas) != 2 {
		t.Errorf("golpeadas %v: tenían que ser %v y %v con 1000 (ni el jefe ni la de afuera)", golpeadas, dentro, arriba)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	if saved.cell(jefe[0], jefe[1]).GetItemData() != 0 || saved.cell(dentro[0], dentro[1]).GetItemData() != airSupportDamage {
		t.Errorf("guardado: jefe %d, golpeado %d", saved.cell(jefe[0], jefe[1]).GetItemData(), saved.cell(dentro[0], dentro[1]).GetItemData())
	}
	if got := strategyList(saved.info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyAirSupport]; got != airSupportUses-1 {
		t.Errorf("quedan %d ataques aéreos", got)
	}
	atacar()
	if r := atacar(); r.GetResult() == 0 {
		t.Error("un ataque aéreo más que los de la flota de apoyo pasó")
	}

	c2 := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	if got := strategyList(mapaConApoyo(t, game, c2.ID, 1501, true).info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyAirSupport]; got != airSupportLoopUses {
		t.Errorf("en limpieza la flota de apoyo trae %d ataques aéreos", got)
	}
	c3 := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	if got := mapaConApoyo(t, game, c3.ID, 1601, false).info.GetSupportGroupList()[0].GetBoxStrategyList(); len(got) != 0 {
		t.Errorf("los submarinos de apoyo de 16-1 traen estrategias: %v", got)
	}
}

// TestOraculo_Mapa_Aislamiento: Tactical Isolation lleva el enemigo de
// (act_arg_2, act_arg_3) a la casilla vacía de al lado (act_arg_4,
// act_arg_5) con su vida, responde ActType_Expel con el enemigo en su casilla
// nueva (ChapterExpelAIAction limpia la vieja) y gasta un uso; al jefe, lejos
// o a una casilla ocupada, rechazo.
func TestOraculo_Mapa_Aislamiento(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	session := mapaConApoyo(t, game, c.ID, 1501, false)
	apoyo := session.info.GetSupportGroupList()[0]
	row, column := zonaDeAtaque(t, session.template)
	origen, destino, lejos := [2]uint32{row, column}, [2]uint32{row, column + 1}, [2]uint32{row, column + 2}
	enemigoEn(t, game, c.ID, map[[2]uint32]uint32{origen: attachEnemy})
	{
		s, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
		s.cell(origen[0], origen[1]).ItemData = proto.Uint32(1234)
		s.save(context.Background(), game.DB.Queries, c.ID)
	}
	mover := func(de, a [2]uint32) *protobuf.SC_13104 {
		return operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(apoyo.GetId()), ActArg_1: proto.Uint32(strategyExpel), ActArg_2: proto.Uint32(de[0]), ActArg_3: proto.Uint32(de[1]), ActArg_4: proto.Uint32(a[0]), ActArg_5: proto.Uint32(a[1])})
	}
	if r := mover(origen, lejos); r.GetResult() == 0 {
		t.Error("aislamiento a dos casillas pasó")
	}
	r := mover(origen, destino)
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeExpel {
		t.Fatalf("aislamiento: result %d, %v", r.GetResult(), r.GetAiActList())
	}
	act := r.GetAiActList()[0]
	if act.GetAiPos().GetRow() != origen[0] || act.GetAiPos().GetColumn() != origen[1] || len(act.GetMapUpdate()) != 1 {
		t.Fatalf("ai_act %v", act)
	}
	if nueva := act.GetMapUpdate()[0]; nueva.GetPos().GetColumn() != destino[1] || nueva.GetItemType() != attachEnemy || nueva.GetItemData() != 1234 {
		t.Errorf("el enemigo movido: %v", nueva)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	if saved.cell(origen[0], origen[1]).GetItemType() != attachNone || saved.cell(destino[0], destino[1]).GetItemType() != attachEnemy {
		t.Errorf("guardado: origen %v, destino %v", saved.cell(origen[0], origen[1]), saved.cell(destino[0], destino[1]))
	}
	if got := strategyList(saved.info.GetSupportGroupList()[0].GetBoxStrategyList())[strategyExpel]; got != expelUses-1 {
		t.Errorf("quedan %d aislamientos", got)
	}
	enemigoEn(t, game, c.ID, map[[2]uint32]uint32{origen: attachBoss})
	if r := mover(origen, [2]uint32{row - 1, column}); r.GetResult() == 0 {
		t.Error("aislar al jefe pasó")
	}
	enemigoEn(t, game, c.ID, map[[2]uint32]uint32{origen: attachEnemy})
	if r := mover(destino, origen); r.GetResult() == 0 {
		t.Error("aislar a una casilla ocupada pasó")
	}
}

// salidaConMisil sale a 1-2 con una nave que trae el misil (strategy_list) y
// pone un enemigo y el jefe en el mapa; da el juego, el comandante y las dos
// casillas.
func salidaConMisil(t *testing.T) (*Game, uint32, [2]uint32, [2]uint32) {
	t.Helper()
	nave, _ := naveConEstrategia(t, strategyMissile)
	game, cid, _ := salidaDePrueba(t, 102, []uint32{nave}, 0)
	session, _ := loadChapter(context.Background(), game.DB.Queries, cid)
	var libres [][2]uint32
	for _, cell := range session.info.CellList {
		if cell.GetItemType() == attachNone && session.walkableCell(cell.GetPos().GetRow(), cell.GetPos().GetColumn()) && !session.occupied(cell.GetPos().GetRow(), cell.GetPos().GetColumn()) {
			libres = append(libres, [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
		}
	}
	enemigoEn(t, game, cid, map[[2]uint32]uint32{libres[0]: attachEnemy, libres[1]: attachBoss})
	return game, cid, libres[0], libres[1]
}

func misil(t *testing.T, game *Game, cid uint32, a [2]uint32) *protobuf.SC_13104 {
	return operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyMissile), ActArg_2: proto.Uint32(a[0]), ActArg_3: proto.Uint32(a[1])})
}

// TestMotor_Mapa_Misil: el misil de la nave (strategy_list) explota en la
// casilla elegida: al enemigo le saca lo que diga el punto de extensión (acá
// la prueba pone un 10 %), al jefe nada; responde TargetDown y gasta el uso de
// la nave (ship_strategy_list); sin usos, rechazo.
func TestMotor_Mapa_Misil(t *testing.T) {
	oficial(t)
	conVariable(t, &missileDamageExt, func() uint32 { return fullHP / 10 })
	misilDeLaNave(t)
}

// misilDeLaNave es el cuerpo de TestMotor_Mapa_Misil: espera un 10 % de daño
// al enemigo.
func misilDeLaNave(t *testing.T) {
	t.Helper()
	game, cid, enemigo, jefe := salidaConMisil(t)
	r := misil(t, game, cid, enemigo)
	if r.GetResult() != 0 || len(r.GetAiActList()) != 1 || r.GetAiActList()[0].GetActType() != actTypeTargetDown {
		t.Fatalf("misil: result %d, %v", r.GetResult(), r.GetAiActList())
	}
	// el blanco pierde el 10 % (las otras flotas del 3×3, si las hay,
	// también: TestMotor_Mapa_MisilEnArea)
	golpeado := false
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		if cell.GetPos().GetRow() == enemigo[0] && cell.GetPos().GetColumn() == enemigo[1] {
			golpeado = cell.GetItemData() == fullHP/10
		}
	}
	if !golpeado {
		t.Errorf("el misil al enemigo: %v (1000 en %v)", r.GetAiActList()[0].GetMapUpdate(), enemigo)
	}
	saved, _ := loadChapter(context.Background(), game.DB.Queries, cid)
	if got := strategyList(saved.info.MainGroupList[0].GetShipStrategyList())[strategyMissile]; got != 1 {
		t.Errorf("ship_strategy_list[18] = %d", got)
	}
	if r := misil(t, game, cid, jefe); r.GetResult() == 0 {
		t.Error("un segundo misil (la nave trae uno) pasó")
	}
	// el misil sobre el jefe no le hace daño (el 3×3 sí alcanza a otra
	// flota al lado, TestMotor_Mapa_MisilEnArea)
	game, cid, _, jefe = salidaConMisil(t)
	r = misil(t, game, cid, jefe)
	if r.GetResult() != 0 {
		t.Fatalf("el misil al jefe: result %d", r.GetResult())
	}
	for _, cell := range r.GetAiActList()[0].GetMapUpdate() {
		if cell.GetItemType() == attachBoss {
			t.Errorf("el misil dañó al jefe: %v", cell)
		}
	}
}
