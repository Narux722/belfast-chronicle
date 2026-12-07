package game

// Pruebas del turno propio del submarino en modo ataque:
// submarine_act_list en la respuesta de OpMove.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapaConSubmarino es 3-4 con una flota de superficie y una de submarinos
// (naves de mentira: el turno puro no lee la base), sin enemigos, y el id de
// expedición del primer enemigo que tenía.
func mapaConSubmarino(t *testing.T) (*chapterSession, uint32) {
	t.Helper()
	session := &chapterSession{template: chapterTemplates[304]}
	session.info = newChapter(session.template, sortieFleets{
		main:      []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		submarine: []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(11), ShipList: []uint32{2}}, shipAmmo: 2}},
	}, 0)
	expedicion := uint32(0)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			if expedicion == 0 {
				expedicion = cell.GetItemId()
			}
			setCell(cell, attachNone, 0, 0)
		}
	}
	if expedicion == 0 || session.submarineGroup() == nil {
		t.Fatalf("3-4 sin enemigos (%d) o sin submarino", expedicion)
	}
	// el jugador eligió el modo ataque (el mapa arranca en apoyo)
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	return session, expedicion
}

// revisarMovida controla un acto de movimiento: sale de desde, target_pos
// 9999 (sin blanco), a lo sumo 2 casillas, cada una vecina de la anterior y
// transitable (SubAIAction.applyToFleet rechaza las otras). Devuelve dónde
// queda.
func revisarMovida(t *testing.T, session *chapterSession, act *protobuf.AI_ACT_P13, desde [2]uint32) [2]uint32 {
	t.Helper()
	if act.GetAiPos().GetRow() != desde[0] || act.GetAiPos().GetColumn() != desde[1] {
		t.Errorf("ai_pos %v, el submarino estaba en %v", act.GetAiPos(), desde)
	}
	if act.GetTargetPos().GetRow() < subNoTarget || act.GetTargetPos().GetColumn() < subNoTarget {
		t.Errorf("movida con target_pos %v: el cliente la toma por un ataque", act.GetTargetPos())
	}
	if n := len(act.GetMovePath()); n == 0 || n > subTurnSteps {
		t.Errorf("movida de %d casillas", n)
	}
	at := desde
	for _, paso := range act.GetMovePath() {
		siguiente := [2]uint32{paso.GetRow(), paso.GetColumn()}
		if absDiff(at[0], siguiente[0])+absDiff(at[1], siguiente[1]) != 1 || !session.walkableCell(siguiente[0], siguiente[1]) {
			t.Errorf("paso de %v a %v (no vecino o no transitable)", at, siguiente)
		}
		at = siguiente
	}
	return at
}

// TestMotor_Mapa_SubmarinoAtaca: en modo ataque el submarino va hacia el
// primer enemigo de su radio (orden de getHuntingRange) que no es jefe ni
// fue atacado, 2 casillas por turno; al quedar sobre él lo ataca (target_pos
// y map_update con item_data entre 300 y 2000) y gasta una munición. Sin
// otro blanco, parado sobre el enemigo atacado, se corre una casilla a una
// libre. En modo apoyo, sin munición o con solo el jefe, no caza.
func TestMotor_Mapa_SubmarinoAtaca(t *testing.T) {
	session, expedicion := mapaConSubmarino(t)
	sub := session.submarineGroup()
	inicio := [2]uint32{sub.GetStartPos().GetRow(), sub.GetStartPos().GetColumn()}
	tipo := submarinoDePrueba(t)
	hunter := subHunter{cells: huntingRangeCells(db.Ship{TemplateID: tipo}, len(shipStatistics[tipo].HuntingRange), sub.GetStartPos()), power: 2500, level: 100}

	// el blanco: la casilla del radio más lejos a pie (al menos 3 pasos si hay)
	var blanco [2]uint32
	lejos := 0
	for _, c := range hunter.cells {
		casilla := [2]uint32{uint32(c[0]), uint32(c[1])}
		if c[0] < 0 || c[1] < 0 || session.cell(casilla[0], casilla[1]) == nil || session.occupied(casilla[0], casilla[1]) {
			continue
		}
		if n := len(session.submarinePath(inicio, casilla)); n > lejos && n <= 4 {
			blanco, lejos = casilla, n
		}
	}
	if lejos < 2 {
		t.Fatalf("radio de %d casillas sin una a 2 pasos o más", len(hunter.cells))
	}
	setCell(session.cell(blanco[0], blanco[1]), attachEnemy, expedicion, cellFlagActive)
	municion := sub.GetBullet()

	at := inicio
	atacado := false
	for turno := 1; turno <= (lejos+1)/2 && !atacado; turno++ {
		acts := session.subTurn(hunter, func(int) int { return 0 })
		if len(acts) == 0 {
			t.Fatalf("turno %d: el submarino no hizo nada (blanco %v a %d pasos)", turno, blanco, lejos)
		}
		for _, act := range acts {
			if len(act.GetMovePath()) > 0 {
				at = revisarMovida(t, session, act, at)
				continue
			}
			atacado = true
			if act.GetTargetPos().GetRow() != blanco[0] || act.GetTargetPos().GetColumn() != blanco[1] || at != blanco {
				t.Errorf("ataque a %v desde %v, el blanco %v", act.GetTargetPos(), at, blanco)
			}
			if len(act.GetMapUpdate()) != 1 {
				t.Fatalf("ataque con %d casillas en map_update", len(act.GetMapUpdate()))
			}
			dato := act.GetMapUpdate()[0].GetItemData()
			if dato < subStrikeMinRate || dato > subStrikeMaxRate || dato != session.cell(blanco[0], blanco[1]).GetItemData() {
				t.Errorf("item_data %d (la casilla guarda %d), entre %d y %d", dato, session.cell(blanco[0], blanco[1]).GetItemData(), subStrikeMinRate, subStrikeMaxRate)
			}
		}
	}
	if !atacado {
		t.Fatalf("en %d turnos no atacó el blanco a %d pasos", (lejos+1)/2, lejos)
	}
	if sub.GetBullet() != municion-1 || sub.GetPos().GetRow() != blanco[0] || sub.GetPos().GetColumn() != blanco[1] {
		t.Errorf("tras el ataque: munición %d (antes %d), pos %v", sub.GetBullet(), municion, sub.GetPos())
	}

	// sobre el enemigo atacado y sin otro blanco: una casilla a una libre
	acts := session.subTurn(hunter, func(int) int { return 0 })
	if len(acts) != 1 || len(acts[0].GetMovePath()) != 1 {
		t.Fatalf("sobre el enemigo atacado: %v", acts)
	}
	at = revisarMovida(t, session, acts[0], at)
	if session.subOverlaps(at) {
		t.Errorf("se corrió a %v, que también se superpone", at)
	}
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("sin blanco ni superposición se movió: %v", acts)
	}

	// otro blanco: el jefe no se caza; en modo apoyo o sin munición, nada
	otro := inicio
	if otro == at {
		otro = blanco
	}
	celda := session.cell(otro[0], otro[1])
	setCell(celda, attachBoss, expedicion, cellFlagActive)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("cazó al jefe: %v", acts)
	}
	setCell(celda, attachEnemy, expedicion, cellFlagActive)
	session.info.IsSubmarineAutoAttack = proto.Uint32(0)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("en modo apoyo se movió: %v", acts)
	}
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	sub.Bullet = proto.Uint32(0)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("sin munición cazó: %v", acts)
	}
	sub.Bullet = proto.Uint32(1)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) == 0 {
		t.Errorf("con munición no fue al nuevo blanco %v", otro)
	}
}

// TestMotor_Mapa_SubmarinoDanio: el daño del ataque en el mapa es
// 0,15·√poder + 0,25·(nivel promedio − nivel del enemigo) %, entre 3 y 20
// (wiki EN, Combat § Attack Mode), en diezmilésimos de item_data.
func TestMotor_Mapa_SubmarinoDanio(t *testing.T) {
	casos := []struct {
		hunter subHunter
		nivel  uint32
		want   uint32
	}{
		{subHunter{power: 10000, level: 100}, 100, 1500},
		{subHunter{power: 10000, level: 100}, 80, 2000},
		{subHunter{power: 1, level: 1}, 120, 300},
		{subHunter{power: 2500, level: 90}, 70, 1250},
	}
	for _, c := range casos {
		if got := subStrikeRate(c.hunter, c.nivel); got != c.want {
			t.Errorf("poder %.0f, nivel %.0f contra %d: %d, la wiki %d", c.hunter.power, c.hunter.level, c.nivel, got, c.want)
		}
	}
}

// TestMotor_Mapa_SubmarinoEnOpMove: una salida real a 3-4 con submarino; con
// un enemigo en su radio, OpMove de la flota de superficie trae
// submarine_act_list desde la casilla del submarino, y el estado guardado
// lo refleja; readSubHunter lee el radio de su primera nave.
func TestMotor_Mapa_SubmarinoEnOpMove(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 4, 12, 0))
	var flota []uint32
	var submarino uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		flota = append(flota, ship.GetId())
		if ship, err = tx.AddShip(submarinoDePrueba(t)); err != nil {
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
	if r := primero[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 || r.GetCurrentChapter().GetIsSubmarineAutoAttack() != 0 {
		t.Fatalf("salida: %d, modo %d", r.GetResult(), r.GetCurrentChapter().GetIsSubmarineAutoAttack())
	}
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	// arranca en apoyo (el modo por defecto del juego); el jugador elige ataque
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	sub := session.submarineGroup()
	hunter, err := readSubHunter(ctx, game.DB.Queries, c.ID, sub)
	if err != nil {
		t.Fatal(err)
	}
	ships, _ := shipsByID(ctx, game.DB.Queries, c.ID, []uint32{submarino})
	nave := ships[submarino]
	if want := huntingRangeCells(nave, shipHuntingLv(nave, nil, make([]uint32, shipEquipSlots), 1), sub.GetStartPos()); len(hunter.cells) != len(want) || hunter.level != float64(nave.Level) || hunter.power <= 0 {
		t.Errorf("readSubHunter: %d casillas (el cliente %d), nivel %.0f, poder %.0f", len(hunter.cells), len(want), hunter.level, hunter.power)
	}
	// un solo enemigo, en el radio y fuera de la casilla del submarino
	inicio := [2]uint32{sub.GetPos().GetRow(), sub.GetPos().GetColumn()}
	expedicion := uint32(0)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			expedicion = cell.GetItemId()
			setCell(cell, attachNone, 0, 0)
		}
	}
	puesto := false
	for _, cc := range hunter.cells {
		casilla := [2]uint32{uint32(cc[0]), uint32(cc[1])}
		if cc[0] < 0 || cc[1] < 0 || casilla == inicio || session.occupied(casilla[0], casilla[1]) || session.cell(casilla[0], casilla[1]) == nil || session.submarinePath(inicio, casilla) == nil {
			continue
		}
		setCell(session.cell(casilla[0], casilla[1]), attachEnemy, expedicion, cellFlagActive)
		puesto = true
		break
	}
	// la flota de superficie va a una casilla vecina libre
	main := session.info.GetMainGroupList()[0]
	var destino [2]uint32
	for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		casilla := [2]uint32{uint32(int(main.GetPos().GetRow()) + d[0]), uint32(int(main.GetPos().GetColumn()) + d[1])}
		if cell := session.cell(casilla[0], casilla[1]); cell != nil && session.walkableCell(casilla[0], casilla[1]) && cell.GetItemType() == attachNone && casilla != inicio {
			destino = casilla
			break
		}
	}
	if !puesto || destino == ([2]uint32{}) {
		t.Fatalf("no se pudo armar el mapa: enemigo %v, destino %v", puesto, destino)
	}
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	r := operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(main.GetId()), ActArg_1: proto.Uint32(destino[0]), ActArg_2: proto.Uint32(destino[1])})
	if r.GetResult() != 0 {
		t.Fatalf("OpMove: %d", r.GetResult())
	}
	acts := r.GetSubmarineActList()
	if len(acts) == 0 || acts[0].GetAiPos().GetRow() != inicio[0] || acts[0].GetAiPos().GetColumn() != inicio[1] {
		t.Fatalf("submarine_act_list %v, el submarino en %v", acts, inicio)
	}
	guardado, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	if g := guardado.submarineGroup(); g.GetPos().GetRow() == inicio[0] && g.GetPos().GetColumn() == inicio[1] && len(acts[0].GetMovePath()) > 0 {
		t.Errorf("el submarino se movió en la respuesta pero quedó guardado en %v", g.GetPos())
	}

	// en modo apoyo (OpSubState 0) no hay turno
	if r := operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opSubState), ActArg_1: proto.Uint32(0)}); r.GetResult() != 0 {
		t.Fatalf("OpSubState: %d", r.GetResult())
	}
	r = operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(main.GetId()), ActArg_1: proto.Uint32(main.GetPos().GetRow()), ActArg_2: proto.Uint32(main.GetPos().GetColumn())})
	if r.GetResult() == 0 && len(r.GetSubmarineActList()) != 0 {
		t.Errorf("en modo apoyo: submarine_act_list %v", r.GetSubmarineActList())
	}
}

// TestMotor_Mapa_SubmarinoNoSaleDeSuZona (2026-12-06:
// "el submarino se sale de su zona de control"): parado sobre un enemigo que
// ya atacó, sin otro blanco, el submarino se corre una casilla, pero solo a
// una de su radio (el que el juego dibuja alrededor de start_pos); antes iba
// a cualquier vecina libre y, turno a turno, se alejaba. Y el mapa arranca en
// modo apoyo, el del juego por defecto.
func TestMotor_Mapa_SubmarinoNoSaleDeSuZona(t *testing.T) {
	if newChapter(chapterTemplates[304], sortieFleets{}, 0).GetIsSubmarineAutoAttack() != 0 {
		t.Error("el mapa arranca en modo ataque")
	}
	session, expedicion := mapaConSubmarino(t)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			setCell(cell, attachNone, 0, 0)
		}
	}
	sub := session.submarineGroup()
	tipo := submarinoDePrueba(t)
	hunter := subHunter{cells: huntingRangeCells(db.Ship{TemplateID: tipo}, 1, sub.GetStartPos()), power: 2500, level: 100}
	radio := map[[2]uint32]bool{}
	for _, c := range hunter.cells {
		if c[0] >= 0 && c[1] >= 0 {
			radio[[2]uint32{uint32(c[0]), uint32(c[1])}] = true
		}
	}
	probados := 0
	for casilla := range radio {
		cell := session.cell(casilla[0], casilla[1])
		if cell == nil || !session.walkableCell(casilla[0], casilla[1]) || session.occupied(casilla[0], casilla[1]) {
			continue
		}
		afuera := false
		for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			v := [2]uint32{uint32(int(casilla[0]) + d[0]), uint32(int(casilla[1]) + d[1])}
			if session.walkableCell(v[0], v[1]) && !radio[v] && !session.occupied(v[0], v[1]) {
				afuera = true
			}
		}
		if !afuera {
			continue
		}
		setCell(cell, attachEnemy, expedicion, cellFlagActive)
		cell.ItemData = proto.Uint32(500)
		for pick := 0; pick < 4; pick++ {
			sub.Pos = cellPos(casilla[0], casilla[1])
			session.subTurn(hunter, func(n int) int { return pick % n })
			if at := [2]uint32{sub.GetPos().GetRow(), sub.GetPos().GetColumn()}; !radio[at] && at != casilla {
				t.Errorf("desde %v se corrió a %v, fuera de su radio", casilla, at)
			}
		}
		setCell(cell, attachNone, 0, 0)
		probados++
	}
	if probados == 0 {
		t.Skip("ninguna casilla del borde del radio con una vecina libre afuera")
	}
}
