package game

// Oracles and tests of the map's ammunition cells and boxes.

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// listLua is a normalized Lua table (map "1", "2"... or list) in order.
func listLua(v any) []any {
	switch list := v.(type) {
	case []any:
		return list
	case map[string]any:
		var out []any
		for i := 1; ; i++ {
			e, ok := list[strconv.Itoa(i)]
			if !ok {
				return out
			}
			out = append(out, e)
		}
	}
	return nil
}

// cellsOfType are the client's grids cells of that type (4th value).
func cellsOfType(row map[string]any, kind float64) map[[2]uint32]bool {
	cells := map[[2]uint32]bool{}
	for _, grid := range listLua(row["grids"]) {
		g := listLua(grid)
		if len(g) == 4 && g[3] == kind {
			cells[[2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}] = true
		}
	}
	return cells
}

// TestOracle_Map_Supply: each ammunition cell of grids (type 3,
// AttachSupply) enters the map with 3 (EN and CN wikis) in its attachment;
// in 3-4, OpSupply adds min(what is left, maximum - ammunition) like
// doSupply, with getFleetAmmo's maximum (ammo_total + the ship's
// ammunition), and sends no map_update (the client deducts on its own).
func TestOracle_Map_Supply(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	for _, id := range numericKeys(chapters) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		theRow := chapters[strconv.Itoa(id)].(map[string]any)
		want := cellsOfType(theRow, gridSupply)
		got := map[[2]uint32]bool{}
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() == attachSupply {
				if cell.GetItemId() != supplyAmmo {
					t.Errorf("%d: the ammunition at (%d,%d) starts with %d", id, cell.GetPos().GetRow(), cell.GetPos().GetColumn(), cell.GetItemId())
				}
				got[[2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}] = true
			}
		}
		if len(got) != len(want) {
			t.Errorf("%d: ammunition cells %v, grids type 3 %v", id, got, want)
		}
		for cell := range got {
			if !want[cell] {
				t.Errorf("%d: ammunition at %v, which is not type 3", id, cell)
			}
		}
	}

	const laffey = 101171
	game, cid, _ := sortieOfTest(t, 304, []uint32{laffey}, 0)
	highest := uint32(number(t, chapters["304"], "ammo_total") + number(t, tableClient(t, "ship_data_statistics")[strconv.Itoa(laffey)], "ammo"))
	ctx := context.Background()
	put := func(row, column, ammo uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		group := session.info.MainGroupList[0]
		group.Pos = cellPos(row, column)
		group.Bullet = proto.Uint32(ammo)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
	}
	state := func() (uint32, uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		return session.info.MainGroupList[0].GetBullet(), session.cell(5, 6).GetItemId()
	}
	take := func() *protobuf.SC_13104 {
		return operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opSupply), GroupId: proto.Uint32(1)})
	}
	put(5, 6, highest-2)
	if r := take(); r.GetResult() != 0 || len(r.GetMapUpdate()) != 0 {
		t.Fatalf("OpSupply: result %d, map_update %d", r.GetResult(), len(r.GetMapUpdate()))
	}
	if ammo, stays := state(); ammo != highest || stays != supplyAmmo-2 {
		t.Errorf("after the first: ammunition %d (maximum %d), %d left (expected %d)", ammo, highest, stays, supplyAmmo-2)
	}
	put(5, 6, 0)
	take()
	if ammo, stays := state(); ammo != supplyAmmo-2 || stays != 0 {
		t.Errorf("after the second: ammunition %d, %d left (expected %d and 0)", ammo, stays, supplyAmmo-2)
	}
	if r := take(); r.GetResult() == 0 {
		t.Error("OpSupply with the cell empty went through")
	}
	put(5, 5, 0)
	if r := take(); r.GetResult() == 0 {
		t.Error("OpSupply outside an ammunition cell went through")
	}
}

// TestOracle_Map_BoxesByWave: on sortie, each stage places box_refresh[1]
// boxes (or the cells it has) on its grids box cells (type 2), never on
// another; the box is from the cell's list (box_list) or the stage's
// (random_box_list) and of a type the engine opens. A later wave places its
// own (6-1: box_refresh 0, 0, 1, 0, 1). Which one of the list comes out has
// no official source: the extension point says it, which the test sets here
// (the first one the engine opens).
func TestOracle_Map_BoxesByWave(t *testing.T) {
	official(t)
	withVariable(t, &mapBoxExt, func(cellList, stageList []uint32) uint32 {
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
	boxesByWave(t)
}

// boxesByWave is TestOracle_Map_BoxesByWave's body.
func boxesByWave(t *testing.T) {
	t.Helper()
	chapters := tableClient(t, "chapter_template")
	checked := 0
	for _, id := range numericKeys(chapters) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		row := chapters[strconv.Itoa(id)].(map[string]any)
		boxes := cellsOfType(row, gridBox)
		byWave := 0
		if n, ok := elementLua(row["box_refresh"], 1); ok {
			byWave = int(n)
		}
		listStage := map[uint32]bool{}
		for _, v := range listLua(row["random_box_list"]) {
			listStage[uint32(v.(float64))] = true
		}
		listCell := map[[2]uint32]map[uint32]bool{}
		for _, e := range listLua(row["box_list"]) {
			parts := listLua(e)
			theCell := [2]uint32{uint32(parts[0].(float64)), uint32(parts[1].(float64))}
			listCell[theCell] = map[uint32]bool{}
			for _, v := range listLua(parts[2]) {
				listCell[theCell][uint32(v.(float64))] = true
			}
		}
		placed := 0
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() != attachBox {
				continue
			}
			placed++
			theCell := [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			if !boxes[theCell] {
				t.Errorf("%d: box at %v, which is not type 2", id, theCell)
			}
			list := listStage
			if l, ok := listCell[theCell]; ok {
				list = l
			}
			if !list[cell.GetItemId()] {
				t.Errorf("%d: box %d at %v is not in its list", id, cell.GetItemId(), theCell)
			}
			if kind := chapterBoxes()[cell.GetItemId()].Type; kind != boxDrop && kind != boxStrategy && kind != boxSupply {
				t.Errorf("%d: box %d of type %d, which the engine does not open", id, cell.GetItemId(), kind)
			}
		}
		if want := min(byWave, len(boxes)); placed != want {
			t.Errorf("%d: %d boxes on sortie, box_refresh[1] %d with %d cells", id, placed, byWave, len(boxes))
		}
		if placed > 0 {
			checked++
		}
	}
	if checked < 30 {
		t.Errorf("only %d stages with boxes on sortie", checked)
	}
	session := &chapterSession{template: chapterTemplates[601]}
	session.info = newChapter(session.template, sortieFleets{}, 0)
	countRows := func() int {
		n := 0
		for _, cell := range session.info.GetCellList() {
			if cell.GetItemType() == attachBox {
				n++
			}
		}
		return n
	}
	if countRows() != 0 {
		t.Errorf("6-1 with boxes in the first wave (box_refresh[1] = 0)")
	}
	if got := len(session.spawnBoxes(2)); got != 1 || countRows() != 1 {
		t.Errorf("6-1, third wave: %d boxes (box_refresh[3] = 1)", got)
	}
}

// TestEngine_Map_OpenBoxes: OpBox opens the box on the fleet's cell like
// doOpenBox: the strategy one adds effect_id's effect_arg to
// box_strategy_list (and the strategy is left to use), the ammunition one
// min(effect_id, maximum - ammunition), a chest gives what the extension
// point says in drop_list and to the inventory; the cell is left empty.
// Outside a box, a refusal. What each chest gives has no official source:
// here the test sets it (300 gold for Supply Chest 3, an item for Gear
// Chest 102).
func TestEngine_Map_OpenBoxes(t *testing.T) {
	official(t)
	withVariable(t, &mapBoxDropsExt, func(box uint32) []*protobuf.DROPINFO {
		switch box {
		case 3:
			return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, 300)}
		case 102:
			return []*protobuf.DROPINFO{dropInfo(dropTypeItem, 30012, 1)}
		}
		return nil
	})
	openBoxes(t)
}

// openBoxes is TestEngine_Map_OpenBoxes's body.
func openBoxes(t *testing.T) {
	t.Helper()
	const laffey = 101171
	game, cid, fleet := sortieOfTest(t, 102, []uint32{laffey}, 0)
	ctx := context.Background()
	put := func(box uint32) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		setCell(session.cell(6, 5), attachBox, box, cellFlagActive)
		session.info.MainGroupList[0].Pos = cellPos(6, 5)
		session.info.MainGroupList[0].Bullet = proto.Uint32(0)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *protobuf.SC_13104 {
		return operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opBox), GroupId: proto.Uint32(1)})
	}
	group := func() (*protobuf.GROUPINCHAPTER_P13, *protobuf.CHAPTERCELLINFO_P13) {
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		return session.info.MainGroupList[0], session.cell(6, 5)
	}

	put(1004)
	if r := open(); r.GetResult() != 0 {
		t.Fatalf("box 1004: %d", r.GetResult())
	}
	g, cell := group()
	if strategyList(g.GetBoxStrategyList())[strategyRepair] != 1 || cell.GetItemType() != attachNone {
		t.Errorf("box 1004: box_strategy_list %v, cell %v", g.GetBoxStrategyList(), cell)
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: 5000})
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() != 0 {
		t.Errorf("the box's repair could not be used: %d", r.GetResult())
	}
	if g, _ := group(); strategyList(g.GetBoxStrategyList())[strategyRepair] != 0 || strategyList(g.GetShipStrategyList())[strategyRepair] != 0 {
		t.Errorf("after using the box's: taken %v, used %v (consumeOneStrategy removes from the taken ones)", g.GetBoxStrategyList(), g.GetShipStrategyList())
	}

	put(5001)
	open()
	if g, _ := group(); g.GetBullet() != chapterBoxes()[5001].EffectID {
		t.Errorf("ammunition box: %d", g.GetBullet())
	}

	before := resources(t, game, cid)[ResourceGold]
	put(3)
	r := open()
	if r.GetResult() != 0 || len(r.GetDropList()) != 1 || r.GetDropList()[0].GetNumber() != 300 {
		t.Errorf("Supply Chest 3: result %d, drop_list %v (300 gold)", r.GetResult(), r.GetDropList())
	}
	if got := resources(t, game, cid)[ResourceGold] - before; got != 300 {
		t.Errorf("Supply Chest 3 gave %d gold", got)
	}
	put(102)
	r = open()
	if len(r.GetDropList()) != 1 || !slices.Contains([]uint32{30012, 30022, 30032, 30042}, r.GetDropList()[0].GetId()) {
		t.Errorf("Gear Chest 102: %v", r.GetDropList())
	}

	if r := open(); r.GetResult() == 0 {
		t.Error("OpBox without a box went through")
	}
}
