package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetExtras: morale seen by the client across logins, Clearing Mode on
// a chapter not cleared, fighting an ambush, submarine team on the map.
func TestFleetExtras(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetNewAccount(t, env, "QA-Moral")
	id := c.CommanderID
	fleet1 := fleetGroups(burst)[1].GetShipList()
	if p, ok := Find[*protobuf.SC_11003](burst); ok {
		t.Logf("new commander: ship_bag_max %d equip_bag_max %d level %d", p.GetShipBagMax(), p.GetEquipBagMax(), p.GetLevel())
	}

	// Clearing Mode asked on a chapter never cleared
	m, _ := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 1)
	rep.check("Clearing Mode en mapa no superado", "CS_13101 1-1 loop_flag 1 (sin progreso)", "loop_flag 0", fmt.Sprintf("loop_flag %d", m.info.GetLoopFlag()), m.info.GetLoopFlag() == 0)
	// fight the scripted ambush instead of evading it
	m.moveTo(1, 4, 6)
	g := m.group(1)
	here := m.cell(g.GetPos().GetRow(), g.GetPos().GetColumn())
	if here.GetItemType() == 5 && here.GetItemFlag() == 2 {
		ans := m.op(4, 1, 0, 0)
		m.merge(ans.GetMapUpdate())
		cell := m.cell(g.GetPos().GetRow(), g.GetPos().GetColumn())
		rep.check("Emboscada: pelear", "CS_13103 act 4 arg1 0", "celda enemiga activa", fmt.Sprintf("result %d celda %s", ans.GetResult(), m.cellStr(cell)), ans.GetResult() == 0 && fleetIsEnemy(cell))
		if fleetIsEnemy(cell) {
			r := m.battle(1, 4, 8000)
			rep.check("Emboscada: batalla", fmt.Sprintf("CS_40001/40003 contra %d", cell.GetItemId()), "result 0 y drops", fmt.Sprintf("result %d drops %s", fleetRes(r), fleetDrops(r.GetDropInfo())), r != nil && r.GetResult() == 0)
		}
	} else {
		rep.limit("Emboscada: pelear", "move por (4,3)", "emboscada", fmt.Sprintf("no salto: %s", m.cellStr(here)))
	}
	m.clear(1, 6)
	m.op(0, 0, 0, 0)

	// morale: two battles, then two logins
	c.Close()
	c, burst = fleetRelogin(t, env, id)
	e1 := fleetShips(burst)[fleet1[0]].GetEnergy()
	c.Close()
	c, burst = fleetRelogin(t, env, id)
	e2 := fleetShips(burst)[fleet1[0]].GetEnergy()
	rep.check("Moral vista por el cliente al entrar", "relogin x2 tras 3 batallas (SC_12001 energy)", "150 en el primer login", fmt.Sprintf("1.er login %d, 2.o login %d", e1, e2), e1 == 150)
	// within a session: battles lower it, the server's refill (60 s) isn't pushed
	m2, _ := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 0)
	m2.clear(1, 6)
	m2.op(0, 0, 0, 0)
	pushes := c.Drain(65 * time.Second)
	var ships []string
	for _, msg := range pushes {
		switch msg := msg.(type) {
		case *protobuf.SC_12010:
			for _, s := range msg.GetShipList() {
				ships = append(ships, fmt.Sprintf("%d e%d", s.GetId(), s.GetEnergy()))
			}
		}
	}
	rep.check("Moral repuesta durante la sesion", "2 batallas y 65 s conectado", "push con la moral repuesta (SC_12010) o equivalente", fmt.Sprintf("pushes %v ships %v", Names(pushes), ships), len(ships) > 0)
	c.Close()

	// a submarine team on a SelectFleet chapter: commander 1's submarine fleet
	// (11). The sub fleet enters the map on 3-4's
	// submarine cell; before, the server only used main_team (and this check
	// sent any ship as the "sub", which the client never does: it is refused now)
	c1, b1 := fleetRelogin(t, env, 1)
	defer c1.Close()
	main := fleetGroups(b1)[1].GetShipList()
	subs := fleetGroups(b1)[11].GetShipList()
	fleet := &protobuf.FLEET_INFO{Id: proto.Uint32(0), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: main}}, SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: subs}}}
	ms, reply := fleetSortie(t, c1, 304, fleet, 0)
	if ms != nil {
		sub := ms.info.GetSubmarineGroupList()
		ok := len(subs) > 0 && len(sub) == 1 && len(sub[0].GetShipList()) == len(subs)
		rep.check("Flota de submarinos en el mapa", "CS_13101 3-4 con submarine_team (flota 11)", "submarine_group_list con la flota", fmt.Sprintf("submarinos %v, submarine_group_list %d, support %d", subs, len(sub), len(ms.info.GetSupportGroupList())), ok)
		ms.op(0, 0, 0, 0)
	} else {
		rep.check("Flota de submarinos en el mapa", "CS_13101 3-4 con submarine_team (flota 11)", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
	}
}
