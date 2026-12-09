package game

// Oracles and tests of the submarine's operations on the map.

import (
	"context"
	"math"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// stepsSubmarine is the cost of findPath without a subject on the client's
// cells (grids): the shortest path of single steps over walkable cells
// (pathfinding.lua, PrioNormal 1 per step).
func stepsSubmarine(row map[string]any, from, until [2]uint32) int {
	walkable := map[[2]uint32]bool{}
	for _, grid := range listLua(row["grids"]) {
		g := listLua(grid)
		ok, _ := g[2].(bool)
		if n, isNumber := g[2].(float64); isNumber {
			ok = n != 0
		}
		walkable[[2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}] = ok
	}
	dist := map[[2]uint32]int{from: 0}
	queue := [][2]uint32{from}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == until {
			return dist[c]
		}
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := [2]uint32{uint32(int(c[0]) + d[0]), uint32(int(c[1]) + d[1])}
			if _, seen := dist[n]; seen || !walkable[n] {
				continue
			}
			dist[n] = dist[c] + 1
			queue = append(queue, n)
		}
	}
	return -1
}

// TestOracle_Map_SubmarineRelocate: the submarine enters with its start_pos
// on its sortie cell (its hunting range counts from there,
// getHuntingRange); OpSubTeleport charges ceil(strategy 11's arg[2] × ships
// afloat × steps - 1e-5) oil, findPath's steps without a subject (enemies
// do not cut), and leaves line and start_pos at the destination, like
// levelmediator2.lua; to a non-walkable cell or the same one, a refusal.
func TestOracle_Map_SubmarineRelocate(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	theRow := chapters["304"].(map[string]any)
	arg, _ := tableClient(t, "strategy_data_template")["11"].(map[string]any)["arg"].(map[string]any)
	byStep, ok := elementLua(arg, 2)
	if !ok {
		t.Fatal("strategy_data_template[11].arg without [2]")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var fleet []uint32
	var submarine uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		fleet = append(fleet, ship.GetId())
		if ship, err = tx.AddShip(submarineOfTest(t)); err != nil {
			return err
		}
		submarine = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	sortie := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarine}}},
	}}
	if err := game.handleTracking13101(client, sortie); err != nil {
		t.Fatal(err)
	}
	r := firstOne[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 || len(r.GetCurrentChapter().GetSubmarineGroupList()) != 1 {
		t.Fatalf("sortie to 3-4 with a submarine: %d", r.GetResult())
	}
	sub := r.GetCurrentChapter().GetSubmarineGroupList()[0]
	sortieSub := cellsOfType(theRow, gridBornSub)
	start := [2]uint32{sub.GetStartPos().GetRow(), sub.GetStartPos().GetColumn()}
	if !sortieSub[start] || sub.GetPos().GetRow() != start[0] || sub.GetPos().GetColumn() != start[1] {
		t.Errorf("the submarine's start_pos %v, its sortie cell %v (pos %v)", start, sortieSub, sub.GetPos())
	}

	// the farthest walkable destination, so the path passes between enemies
	var destination [2]uint32
	steps := 0
	for _, grid := range listLua(theRow["grids"]) {
		g := listLua(grid)
		cell := [2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}
		if n := stepsSubmarine(theRow, start, cell); n > steps {
			destination, steps = cell, n
		}
	}
	before := resources(t, game, c.ID)[ResourceOil]
	move := func(row, column uint32) *protobuf.SC_13104 {
		return operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opSubTeleport), GroupId: proto.Uint32(sub.GetId()), ActArg_1: proto.Uint32(row), ActArg_2: proto.Uint32(column)})
	}
	if r := move(destination[0], destination[1]); r.GetResult() != 0 {
		t.Fatalf("relocating to %v: %d", destination, r.GetResult())
	}
	if got, want := before-resources(t, game, c.ID)[ResourceOil], uint32(math.Ceil(byStep*1*float64(steps)-1e-5)); got != want {
		t.Errorf("relocating %d steps charged %d oil, the client %d", steps, got, want)
	}
	session, _ := loadChapter(context.Background(), game.DB.Queries, c.ID)
	g := session.info.GetSubmarineGroupList()[0]
	if g.GetPos().GetRow() != destination[0] || g.GetPos().GetColumn() != destination[1] || g.GetStartPos().GetRow() != destination[0] || g.GetStartPos().GetColumn() != destination[1] {
		t.Errorf("after relocating: pos %v, start_pos %v, destination %v", g.GetPos(), g.GetStartPos(), destination)
	}
	if r := move(destination[0], destination[1]); r.GetResult() == 0 {
		t.Error("relocating to the same cell went through")
	}
	for _, grid := range listLua(theRow["grids"]) {
		gr := listLua(grid)
		if walkable, _ := gr[2].(bool); !walkable {
			if r := move(uint32(gr[0].(float64)), uint32(gr[1].(float64))); r.GetResult() == 0 {
				t.Errorf("relocating to a non-walkable cell %v went through", gr)
			}
			break
		}
	}
}

// TestOracle_Map_SupportOfOpening: OPSubStrike with the grade (D 0 … S 4)
// adds to buff_list the misc_arg submarine_support_buff of that grade (S:
// 9729, aimBiasDecaySpeed ∓0.2, like the EN wiki), without repeating; with
// the battle fought (there is a support fleet), writeBack takes one
// ammunition from the active fleet; without a support fleet the client
// sends C and nothing else changes.
func TestOracle_Map_SupportOfOpening(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	var table []any
	for _, arg := range listLua(chapters["1601"].(map[string]any)["misc_arg"]) {
		pair := listLua(arg)
		if len(pair) == 2 && pair[0] == "submarine_support_buff" {
			table = listLua(pair[1])
		}
	}
	buffs := map[uint32]uint32{}
	for _, e := range table {
		pair := listLua(e)
		buffs[uint32(pair[0].(float64))] = uint32(pair[1].(float64))
	}
	if len(buffs) != 4 {
		t.Fatalf("1601 submarine_support_buff: %v", table)
	}
	withSupport := sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}
	session := &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, withSupport, 0)
	ammo := session.info.MainGroupList[0].GetBullet()
	r := session.subStrike(4)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4]}) || buffs[4] != 9729 {
		t.Errorf("S: buff_list %v, submarine_support_buff[4] %d", r.GetBuffList(), buffs[4])
	}
	if got := session.info.MainGroupList[0].GetBullet(); got != ammo-1 {
		t.Errorf("after the opening battle the fleet has %d ammunition (before %d; writeBack takes 1)", got, ammo)
	}
	r = session.subStrike(4)
	if len(r.GetBuffList()) != 1 {
		t.Errorf("the same buff twice: %v", r.GetBuffList())
	}
	r = session.subStrike(1)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4], buffs[1]}) {
		t.Errorf("C after S: %v", r.GetBuffList())
	}
	for note, buff := range buffs {
		if note < 1 || note > 4 {
			t.Errorf("submarine_support_buff with grade %d (buff %d)", note, buff)
		}
	}

	withoutSupport := sortieFleets{main: withSupport.main}
	session = &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, withoutSupport, 0)
	ammo = session.info.MainGroupList[0].GetBullet()
	if r := session.subStrike(1); !slices.Equal(r.GetBuffList(), []uint32{buffs[1]}) || session.info.MainGroupList[0].GetBullet() != ammo {
		t.Errorf("without a support fleet (C): buff_list %v, ammunition %d (before %d)", r.GetBuffList(), session.info.MainGroupList[0].GetBullet(), ammo)
	}
}
