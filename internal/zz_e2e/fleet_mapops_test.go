package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetMapOps: two fleets on 2-1, the fleet exchange strategy, a move
// after it, resync, a mid-sortie reconnect (SC_13000), one fleet's retreat.
func TestFleetMapOps(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	free := fleetFree(burst)
	var f2 []uint32
	for _, s := range free {
		if len(f2) < 2 {
			f2 = append(f2, s.GetId())
		}
	}
	upd, _ := fleetCall[*protobuf.SC_12103](t, c, &protobuf.CS_12102{Id: proto.Uint32(2), ShipList: f2}, 0)
	if upd.GetResult() != 0 {
		t.Fatalf("fleet 2: %d", upd.GetResult())
	}
	fleet := &protobuf.FLEET_INFO{Id: proto.Uint32(0), MainTeam: []*protobuf.TEAM_INFO{
		{Id: proto.Uint32(1), ShipList: fleet1}, {Id: proto.Uint32(2), ShipList: f2},
	}}
	m, reply := fleetSortie(t, c, 201, fleet, 0)
	if m == nil {
		rep.check("Sortie 2-1 with 2 fleets", "CS_13101 id 201 fleets 1 and 2", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	var pos []string
	for _, g := range m.info.MainGroupList {
		pos = append(pos, fmt.Sprintf("g%d (%d,%d)", g.GetId(), g.GetPos().GetRow(), g.GetPos().GetColumn()))
	}
	rep.check("Sortie 2-1 with 2 fleets", "CS_13101 id 201 fleets 1 and 2", "2 groups on the map", fmt.Sprintf("%v", pos), len(m.info.MainGroupList) == 2)
	if len(m.info.MainGroupList) < 2 {
		return
	}
	g1, g2 := m.info.MainGroupList[0], m.info.MainGroupList[1]
	p1, p2 := proto.CloneOf(g1.GetPos()), proto.CloneOf(g2.GetPos())
	ex := m.op(5, g1.GetId(), 9, g2.GetId())
	// the client swaps them itself (doStrategy)
	g1.Pos, g2.Pos = p2, p1
	rs := m.op(49, g1.GetId(), 0, 0)
	got := rs.GetMovePath()
	okSwap := ex.GetResult() == 0 && len(got) == 1 && got[0].GetRow() == p2.GetRow() && got[0].GetColumn() == p2.GetColumn()
	rep.check("Swap fleets (strategy 9)", fmt.Sprintf("CS_13103 act 5 group %d arg1 9 arg2 %d; OpRequest", g1.GetId(), g2.GetId()), "result 0 and group 1 on group 2's cell", fmt.Sprintf("result %d; resync g%d at %v (before %v / %v)", ex.GetResult(), g1.GetId(), got, p1, p2), okSwap)
	bad := m.op(5, g1.GetId(), 9, 77)
	rep.check("Swap with a nonexistent fleet", "CS_13103 act 5 arg2 77", "refusal", fmt.Sprintf("result %d", bad.GetResult()), bad.GetResult() != 0)

	// fight one enemy with group 1 from its new cell
	before, refusedBefore := m.battles, len(m.refusals)
	m.clear(g1.GetId(), 1)
	rep.check("Move and fight after the swap", "CS_13103 move + battle", "without refusals", fmt.Sprintf("battles %d refusals %v", m.battles-before, m.refusals[refusedBefore:]), m.battles > before && len(m.refusals) == refusedBefore)

	// reconnect mid-sortie
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	cur := fleetBurstFind[*protobuf.SC_13000](t, burst)
	rep.check("Reconnect halfway through the map", "relogin SC_13000", "current_chapter 201 with 2 groups and what was won", fmt.Sprintf("id %d groups %d kill_count %d", cur.GetCurrentChapter().GetId(), len(cur.GetCurrentChapter().GetMainGroupList()), cur.GetCurrentChapter().GetKillCount()), cur.GetCurrentChapter().GetId() == 201 && cur.GetCurrentChapter().GetKillCount() >= 1)
	m2 := &fleetMap{t: t, c: c, info: proto.CloneOf(cur.GetCurrentChapter()), expGained: map[uint32]uint32{}}
	// group 2 leaves the map
	gid2 := m2.info.MainGroupList[1].GetId()
	out := m2.op(0, gid2, 0, 0)
	m2.info.MainGroupList = m2.info.MainGroupList[:1]
	rep.check("Retreat a single fleet", fmt.Sprintf("CS_13103 act 0 group %d", gid2), "result 0", fmt.Sprintf("result %d", out.GetResult()), out.GetResult() == 0)
	m2.clear(m2.info.MainGroupList[0].GetId(), 12)
	ret := m2.op(0, 0, 0, 0)
	rep.check("Finish 2-1 after reconnecting", "battles + retreat", "boss defeated", fmt.Sprintf("battles %d boss %v retreat %d refusals %v", m2.battles, m2.bossDown, ret.GetResult(), m2.refusals), m2.bossDown && ret.GetResult() == 0)
	// ops the server doesn't model: supply (7), submarine strike, etc.
	m3, _ := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 0)
	if m3 != nil {
		for _, act := range []uint32{2, 7, 10, 16, 19, 30, 99} {
			r := m3.op(act, 1, 0, 0)
			rep.limit("Map op without a model", fmt.Sprintf("CS_13103 act %d", act), "refusal or effect", fmt.Sprintf("result %d move %d map %d ship %d (0 without effect: the client applies its part)", r.GetResult(), len(r.GetMovePath()), len(r.GetMapUpdate()), len(r.GetShipUpdate())))
		}
		// formation strategy (1-3 = line/double/ring): client-side
		form := m3.op(5, 1, 1, 0)
		rep.check("Change formation on the map", "CS_13103 act 5 arg1 1", "result 0", fmt.Sprintf("result %d", form.GetResult()), form.GetResult() == 0)
		m3.op(0, 0, 0, 0)
	}
	// submarine team on a SelectFleet chapter with submarines (3-4 has a sub cell)
	_ = time.Second
	fleetCall[*protobuf.SC_12103](t, c, &protobuf.CS_12102{Id: proto.Uint32(2), ShipList: nil}, 0)
}
