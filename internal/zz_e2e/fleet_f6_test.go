package e2e

// Las casillas y los encuentros del mapa de campaña: una salida a
// 3-2 con su "?" y su munición, y otra a 3-4 hasta el jefe.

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

// TestFleetF6Cells: 3-2 trae su casilla de munición con 3 y su "?" en la
// casilla de caja; la flota abre la caja (OpBox) y toma munición (OpSupply)
// sin rechazos, limpia el mapa y se retira; 3-4, hasta el jefe.
func TestFleetF6Cells(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	fleet1 := fleetGroups(burst)[1].GetShipList()

	m, reply := fleetSortie(t, c, 302, fleetMainFleet(1, fleet1), 0)
	if m == nil {
		rep.check("Salida 3-2", "CS_13101 id 302", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	supply, box := m.fleetFind(3), m.fleetFind(2)
	rep.check("Casillas de 3-2", "SC_13102 cell_list", "munición con 3 y una \"?\"", fmt.Sprintf("munición %v, caja %v", supply, box), supply != nil && supply.GetItemId() == 3 && box != nil)
	// a cell with one of the map's things, reached and used with act; false
	// when the way is shut (the client can't walk through an enemy either)
	usar := func(cell *protobuf.CHAPTERCELLINFO_P13, act uint32) (*protobuf.SC_13104, bool) {
		mv := m.moveTo(1, cell.GetPos().GetRow(), cell.GetPos().GetColumn())
		g := m.group(1)
		if mv.GetResult() != 0 || g.GetPos().GetRow() != cell.GetPos().GetRow() || g.GetPos().GetColumn() != cell.GetPos().GetColumn() {
			return mv, false
		}
		return m.op(act, 1, 0, 0), true
	}
	cajaHecha, municionHecha := false, false
	probar := func(ultima bool) {
		if box != nil && !cajaHecha {
			if r, ok := usar(box, 2); ok {
				cajaHecha = true
				rep.check("Abrir la caja", fmt.Sprintf("CS_13103 act 2 en %s", m.cellStr(box)), "result 0", fmt.Sprintf("result %d drop_list %s", r.GetResult(), fleetDrops(r.GetDropList())), r.GetResult() == 0)
			} else if ultima {
				rep.limit("Abrir la caja", "CS_13103 act 1 a la caja", "llegar a la casilla", fmt.Sprintf("result %d (camino cerrado o un encuentro)", r.GetResult()))
			}
		}
		if supply != nil && !municionHecha {
			if r, ok := usar(supply, 7); ok {
				municionHecha = true
				rep.check("Tomar munición", "CS_13103 act 7", "result 0, sin map_update", fmt.Sprintf("result %d map_update %d", r.GetResult(), len(r.GetMapUpdate())), r.GetResult() == 0 && len(r.GetMapUpdate()) == 0)
			} else if ultima {
				rep.limit("Tomar munición", "CS_13103 act 1 a la munición", "llegar a la casilla", fmt.Sprintf("result %d (camino cerrado o un encuentro)", r.GetResult()))
			}
		}
	}
	probar(false)
	m.clear(1, 12)
	rep.check("Mapa 3-2", "move + batallas S + CS_13106", "jefe derrotado", fmt.Sprintf("%d batallas, %d emboscadas, jefe %v, rechazos %v", m.battles, m.ambushes, m.bossDown, m.refusals), m.bossDown)
	probar(true) // con el mapa limpio, el camino suele quedar abierto
	ret := m.op(0, 0, 0, 0)
	rep.check("Retirada 3-2", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d", ret.GetResult()), ret.GetResult() == 0)

	m, reply = fleetSortie(t, c, 304, fleetMainFleet(1, fleet1), 0)
	if m == nil {
		rep.check("Salida 3-4", "CS_13101 id 304", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	m.clear(1, 12)
	rep.check("Mapa 3-4", "move + batallas S + CS_13106", "jefe derrotado", fmt.Sprintf("%d batallas, %d emboscadas, jefe %v, drops %s, rechazos %v", m.battles, m.ambushes, m.bossDown, fleetDrops(m.drops), m.refusals), m.bossDown)
	ret = m.op(0, 0, 0, 0)
	rep.check("Retirada 3-4", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d", ret.GetResult()), ret.GetResult() == 0)
}
