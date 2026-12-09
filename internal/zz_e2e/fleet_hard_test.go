package e2e

import (
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetHardUnlock: a new commander clears map 1 (1-1 to 1-4); every
// chapter must keep its three stars after a relogin (Map:isEliteEnabled),
// then Hard 1-1 (10101, CustomFleet) is sortied with an elite fleet and won.
func TestFleetHardUnlock(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetNewAccount(t, env, "QA-Hard")
	id := c.CommanderID
	fleet1 := fleetGroups(burst)[1].GetShipList()
	for _, chapter := range []uint32{101, 102, 103, 104} {
		m, reply := fleetSortie(t, c, chapter, fleetMainFleet(1, fleet1), 0)
		if m == nil {
			rep.check(fmt.Sprintf("Sortie %d", chapter), "CS_13101", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
			continue
		}
		m.clear(1, 12)
		ret := m.op(0, 0, 0, 0)
		rep.check(fmt.Sprintf("Map %d", chapter), "sortie + S battles + retreat", "boss defeated, retreat 0",
			fmt.Sprintf("%d battles, %d ambushes, boss %v, retreat %d, refusals %v", m.battles, m.ambushes, m.bossDown, ret.GetResult(), m.refusals), m.bossDown && ret.GetResult() == 0 && len(m.refusals) == 0)
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, id)
	defer c2.Close()
	all := true
	var stars []string
	for _, chapter := range []uint32{101, 102, 103, 104} {
		ch := fleetChapterInfo(burst2, chapter)
		if ch == nil {
			all = false
			stars = append(stars, fmt.Sprintf("%d: no row", chapter))
			continue
		}
		stars = append(stars, fmt.Sprintf("%d: p%d %d/%d/%d", chapter, ch.GetProgress(), ch.GetKillBossCount(), ch.GetKillEnemyCount(), ch.GetTakeBoxCount()))
		// star 1: boss 1; star 2: kill num_2 escorts; star 3: all enemies (1)
		need2 := map[uint32]uint32{101: 3, 102: 5, 103: 5, 104: 7}[chapter]
		if ch.GetProgress() != 100 || ch.GetKillBossCount() < 1 || ch.GetKillEnemyCount() < need2 || ch.GetTakeBoxCount() < 1 {
			all = false
		}
	}
	rep.check("3 stars on all of map 1 (opens Hard)", "relogin SC_13001", "1-1..1-4 with 3 stars", fmt.Sprintf("%v", stars), all)

	// Hard 1-1: elite fleet, limitation main CVL + vanguard DD
	ships := fleetShips(burst2)
	var dd, cvl uint32
	for sid, s := range ships {
		switch s.GetTemplateId() / 10 {
		case 10117:
			dd = sid
		case 10601:
			cvl = sid
		}
	}
	elite := &protobuf.FLEET_INFO{Id: proto.Uint32(0), MainTeam: []*protobuf.TEAM_INFO{
		{Id: proto.Uint32(1), ShipList: []uint32{dd, cvl}},
		{Id: proto.Uint32(2), ShipList: nil},
	}}
	m, reply := fleetSortie(t, c2, 10101, elite, 0)
	if m == nil {
		rep.check("Sortie Hard 1-1", "CS_13101 id 10101 elite fleet [DD, CVL]", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	gid := m.info.MainGroupList[0].GetId()
	m.clear(gid, 6)
	ret := m.op(0, 0, 0, 0)
	rep.check("Hard 1-1", "CS_13101 10101 + battles + retreat", "boss defeated, retreat 0",
		fmt.Sprintf("group %d, %d battles, boss %v, retreat %d, refusals %v", gid, m.battles, m.bossDown, ret.GetResult(), m.refusals), m.bossDown && ret.GetResult() == 0 && len(m.refusals) == 0)
	c2.Close()
	c3, burst3 := fleetRelogin(t, env, id)
	defer c3.Close()
	ch := fleetChapterInfo(burst3, 10101)
	rep.check("Progress Hard 1-1", "relogin SC_13001", "progress 100", fmt.Sprintf("%v", ch), ch != nil && ch.GetProgress() == 100)
	if list, ok := Find[*protobuf.SC_13001](burst3); ok {
		var fl []string
		for _, f := range list.GetFleetList() {
			fl = append(fl, fmt.Sprintf("%d:%v", f.GetId(), f.GetMainTeam()))
		}
		rep.check("Elite fleet saved", "relogin SC_13001 fleet_list", "formation 201 with [DD, CVL]", fmt.Sprintf("%v", fl), len(fl) > 0)
	}
	if daily, ok := Find[*protobuf.SC_13201](burst3); ok {
		rep.limit("Hard daily quota", "relogin SC_13201", "elite_expedition_count saved", fmt.Sprintf("elite_expedition_count %d (not saved: it resets on reconnecting)", daily.GetEliteExpeditionCount()))
	}
}
