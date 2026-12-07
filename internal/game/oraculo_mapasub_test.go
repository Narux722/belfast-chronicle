package game

// Oráculos y pruebas de las operaciones del submarino en el mapa.

import (
	"context"
	"math"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// pasosSubmarino es el costo de findPath sin sujeto en las casillas del
// cliente (grids): el camino más corto de pasos de a uno sobre casillas
// transitables (pathfinding.lua, PrioNormal 1 por paso).
func pasosSubmarino(fila map[string]any, desde, hasta [2]uint32) int {
	transitable := map[[2]uint32]bool{}
	for _, grid := range listaLua(fila["grids"]) {
		g := listaLua(grid)
		ok, _ := g[2].(bool)
		if n, esNumero := g[2].(float64); esNumero {
			ok = n != 0
		}
		transitable[[2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}] = ok
	}
	dist := map[[2]uint32]int{desde: 0}
	cola := [][2]uint32{desde}
	for len(cola) > 0 {
		c := cola[0]
		cola = cola[1:]
		if c == hasta {
			return dist[c]
		}
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := [2]uint32{uint32(int(c[0]) + d[0]), uint32(int(c[1]) + d[1])}
			if _, visto := dist[n]; visto || !transitable[n] {
				continue
			}
			dist[n] = dist[c] + 1
			cola = append(cola, n)
		}
	}
	return -1
}

// TestOraculo_Mapa_SubmarinoReubicar: el submarino entra con su
// start_pos en su casilla de salida (de ahí cuenta su radio de caza,
// getHuntingRange); OpSubTeleport cobra ceil(arg[2] de la estrategia 11 ×
// naves a flote × pasos - 1e-5) de petróleo, los pasos de findPath sin
// sujeto (los enemigos no cortan), y deja line y start_pos en el destino,
// como levelmediator2.lua; a una casilla no transitable o a la misma, rechazo.
func TestOraculo_Mapa_SubmarinoReubicar(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	fila := capitulos["304"].(map[string]any)
	arg, _ := tablaCliente(t, "strategy_data_template")["11"].(map[string]any)["arg"].(map[string]any)
	porPaso, ok := elementoLua(arg, 2)
	if !ok {
		t.Fatal("strategy_data_template[11].arg sin [2]")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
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
	salida := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: flota}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarino}}},
	}}
	if err := game.handleTracking13101(client, salida); err != nil {
		t.Fatal(err)
	}
	r := primero[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 || len(r.GetCurrentChapter().GetSubmarineGroupList()) != 1 {
		t.Fatalf("salida a 3-4 con submarino: %d", r.GetResult())
	}
	sub := r.GetCurrentChapter().GetSubmarineGroupList()[0]
	salidaSub := casillasDeTipo(fila, gridBornSub)
	inicio := [2]uint32{sub.GetStartPos().GetRow(), sub.GetStartPos().GetColumn()}
	if !salidaSub[inicio] || sub.GetPos().GetRow() != inicio[0] || sub.GetPos().GetColumn() != inicio[1] {
		t.Errorf("start_pos del submarino %v, su casilla de salida %v (pos %v)", inicio, salidaSub, sub.GetPos())
	}

	// el destino más lejano transitable, para que el camino pase entre enemigos
	var destino [2]uint32
	pasos := 0
	for _, grid := range listaLua(fila["grids"]) {
		g := listaLua(grid)
		casilla := [2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}
		if n := pasosSubmarino(fila, inicio, casilla); n > pasos {
			destino, pasos = casilla, n
		}
	}
	antes := recursos(t, game, c.ID)[ResourceOil]
	mover := func(row, column uint32) *protobuf.SC_13104 {
		return operacion(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opSubTeleport), GroupId: proto.Uint32(sub.GetId()), ActArg_1: proto.Uint32(row), ActArg_2: proto.Uint32(column)})
	}
	if r := mover(destino[0], destino[1]); r.GetResult() != 0 {
		t.Fatalf("reubicar a %v: %d", destino, r.GetResult())
	}
	if got, want := antes-recursos(t, game, c.ID)[ResourceOil], uint32(math.Ceil(porPaso*1*float64(pasos)-1e-5)); got != want {
		t.Errorf("reubicar %d pasos cobró %d de petróleo, el cliente %d", pasos, got, want)
	}
	session, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	g := session.info.GetSubmarineGroupList()[0]
	if g.GetPos().GetRow() != destino[0] || g.GetPos().GetColumn() != destino[1] || g.GetStartPos().GetRow() != destino[0] || g.GetStartPos().GetColumn() != destino[1] {
		t.Errorf("tras reubicar: pos %v, start_pos %v, destino %v", g.GetPos(), g.GetStartPos(), destino)
	}
	if r := mover(destino[0], destino[1]); r.GetResult() == 0 {
		t.Error("reubicar a la misma casilla pasó")
	}
	for _, grid := range listaLua(fila["grids"]) {
		gr := listaLua(grid)
		if transitable, _ := gr[2].(bool); !transitable {
			if r := mover(uint32(gr[0].(float64)), uint32(gr[1].(float64))); r.GetResult() == 0 {
				t.Errorf("reubicar a una casilla no transitable %v pasó", gr)
			}
			break
		}
	}
}

// TestOraculo_Mapa_ApoyoDeApertura: OPSubStrike con la nota (D 0 … S 4)
// agrega a buff_list el buff de misc_arg submarine_support_buff de esa nota
// (S: 9729, aimBiasDecaySpeed ∓0,2, como la wiki EN), sin repetir; con la
// batalla peleada (hay flota de apoyo), writeBack le saca una munición a la
// flota activa; sin flota de apoyo el cliente manda C y nada más cambia.
func TestOraculo_Mapa_ApoyoDeApertura(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	var tabla []any
	for _, arg := range listaLua(capitulos["1601"].(map[string]any)["misc_arg"]) {
		par := listaLua(arg)
		if len(par) == 2 && par[0] == "submarine_support_buff" {
			tabla = listaLua(par[1])
		}
	}
	buffs := map[uint32]uint32{}
	for _, e := range tabla {
		par := listaLua(e)
		buffs[uint32(par[0].(float64))] = uint32(par[1].(float64))
	}
	if len(buffs) != 4 {
		t.Fatalf("1601 submarine_support_buff: %v", tabla)
	}
	conApoyo := sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}
	session := &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, conApoyo, 0)
	municion := session.info.MainGroupList[0].GetBullet()
	r := session.subStrike(4)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4]}) || buffs[4] != 9729 {
		t.Errorf("S: buff_list %v, submarine_support_buff[4] %d", r.GetBuffList(), buffs[4])
	}
	if got := session.info.MainGroupList[0].GetBullet(); got != municion-1 {
		t.Errorf("tras la batalla de apertura la flota tiene %d de munición (antes %d; writeBack saca 1)", got, municion)
	}
	r = session.subStrike(4)
	if len(r.GetBuffList()) != 1 {
		t.Errorf("el mismo buff dos veces: %v", r.GetBuffList())
	}
	r = session.subStrike(1)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4], buffs[1]}) {
		t.Errorf("C después de S: %v", r.GetBuffList())
	}
	for nota, buff := range buffs {
		if nota < 1 || nota > 4 {
			t.Errorf("submarine_support_buff con la nota %d (buff %d)", nota, buff)
		}
	}

	sinApoyo := sortieFleets{main: conApoyo.main}
	session = &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, sinApoyo, 0)
	municion = session.info.MainGroupList[0].GetBullet()
	if r := session.subStrike(1); !slices.Equal(r.GetBuffList(), []uint32{buffs[1]}) || session.info.MainGroupList[0].GetBullet() != municion {
		t.Errorf("sin flota de apoyo (C): buff_list %v, munición %d (antes %d)", r.GetBuffList(), session.info.MainGroupList[0].GetBullet(), municion)
	}
}
