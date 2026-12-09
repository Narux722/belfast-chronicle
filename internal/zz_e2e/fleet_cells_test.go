package e2e

// The campaign map's cells and encounters: a sortie to 3-2 with its "?" and
// its ammunition, and another to 3-4 up to the boss.

import (
	"fmt"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// fleetFind is the first cell of the map with that attachment.
func (m *fleetMap) fleetFind(kind uint32) *protobuf.CHAPTERCELLINFO_P13 {
	for _, cell := range m.info.CellList {
		if cell.GetItemType() == kind && cell.GetItemFlag() != 1 {
			return cell
		}
	}
	return nil
}

// TestFleetCells: 3-2 brings its ammunition cell with 3 and its "?" on the
// box cell; the fleet opens the box (OpBox) and takes ammunition (OpSupply)
// without refusals, clears the map and retreats; 3-4, up to the boss.
func TestFleetCells(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	fleet1 := fleetGroups(burst)[1].GetShipList()

	m, reply := fleetSortie(t, c, 302, fleetMainFleet(1, fleet1), 0)
	if m == nil {
		rep.check("Sortie 3-2", "CS_13101 id 302", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	supply, box := m.fleetFind(3), m.fleetFind(2)
	rep.check("3-2's cells", "SC_13102 cell_list", "ammunition with 3 and a \"?\"", fmt.Sprintf("ammunition %v, box %v", supply, box), supply != nil && supply.GetItemId() == 3 && box != nil)
	// a cell with one of the map's things, reached and used with act; false
	// when the way is shut (the client can't walk through an enemy either)
	use := func(cell *protobuf.CHAPTERCELLINFO_P13, act uint32) (*protobuf.SC_13104, bool) {
		mv := m.moveTo(1, cell.GetPos().GetRow(), cell.GetPos().GetColumn())
		g := m.group(1)
		if mv.GetResult() != 0 || g.GetPos().GetRow() != cell.GetPos().GetRow() || g.GetPos().GetColumn() != cell.GetPos().GetColumn() {
			return mv, false
		}
		return m.op(act, 1, 0, 0), true
	}
	boxDone, ammoDone := false, false
	try := func(last bool) {
		if box != nil && !boxDone {
			if r, ok := use(box, 2); ok {
				boxDone = true
				rep.check("Opening the box", fmt.Sprintf("CS_13103 act 2 at %s", m.cellStr(box)), "result 0", fmt.Sprintf("result %d drop_list %s", r.GetResult(), fleetDrops(r.GetDropList())), r.GetResult() == 0)
			} else if last {
				rep.limit("Opening the box", "CS_13103 act 1 to the box", "reach the cell", fmt.Sprintf("result %d (path closed or an encounter)", r.GetResult()))
			}
		}
		if supply != nil && !ammoDone {
			if r, ok := use(supply, 7); ok {
				ammoDone = true
				rep.check("Taking ammunition", "CS_13103 act 7", "result 0, without map_update", fmt.Sprintf("result %d map_update %d", r.GetResult(), len(r.GetMapUpdate())), r.GetResult() == 0 && len(r.GetMapUpdate()) == 0)
			} else if last {
				rep.limit("Taking ammunition", "CS_13103 act 1 to the ammunition", "reach the cell", fmt.Sprintf("result %d (path closed or an encounter)", r.GetResult()))
			}
		}
	}
	try(false)
	m.clear(1, 12)
	rep.check("Map 3-2", "move + S battles + CS_13106", "boss defeated", fmt.Sprintf("%d battles, %d ambushes, boss %v, refusals %v", m.battles, m.ambushes, m.bossDown, m.refusals), m.bossDown)
	try(true) // with the map clear, the path usually stays open
	ret := m.op(0, 0, 0, 0)
	rep.check("Retreat 3-2", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d", ret.GetResult()), ret.GetResult() == 0)

	m, reply = fleetSortie(t, c, 304, fleetMainFleet(1, fleet1), 0)
	if m == nil {
		rep.check("Sortie 3-4", "CS_13101 id 304", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	m.clear(1, 12)
	rep.check("Map 3-4", "move + S battles + CS_13106", "boss defeated", fmt.Sprintf("%d battles, %d ambushes, boss %v, drops %s, refusals %v", m.battles, m.ambushes, m.bossDown, fleetDrops(m.drops), m.refusals), m.bossDown)
	ret = m.op(0, 0, 0, 0)
	rep.check("Retreat 3-4", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d", ret.GetResult()), ret.GetResult() == 0)
}
