package e2e

import (
	"fmt"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetCmdr1Survey dumps commander 1's fleet-related state on the copy.
func TestFleetCmdr1Survey(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	t.Logf("burst %v", Names(burst))
	p := fleetBurstFind[*protobuf.SC_11003](t, burst)
	ships := fleetShips(burst)
	locked, inMax := 0, 0
	levels := map[uint32]int{}
	for _, s := range ships {
		if s.GetIsLocked() == 1 {
			locked++
		}
		levels[s.GetLevel()/10*10]++
		if s.GetLevel() >= 100 {
			inMax++
		}
	}
	t.Logf("commander lv %d ship_bag_max %d equip_bag_max %d ships %d locked %d lv>=100 %d levels %v", p.GetLevel(), p.GetShipBagMax(), p.GetEquipBagMax(), len(ships), locked, inMax, levels)
	groups := fleetGroups(burst)
	var gids []int
	for gid := range groups {
		gids = append(gids, int(gid))
	}
	sort.Ints(gids)
	for _, gid := range gids {
		g := groups[uint32(gid)]
		var desc []string
		for _, sid := range g.GetShipList() {
			s := ships[sid]
			desc = append(desc, fmt.Sprintf("%d:%d lv%d", sid, s.GetTemplateId(), s.GetLevel()))
		}
		t.Logf("fleet %d %q %v", gid, g.GetName(), desc)
	}
	t.Logf("resources %v", fleetResources(burst))
	if list, ok := Find[*protobuf.SC_13001](burst); ok {
		for _, ch := range list.GetChapterList() {
			t.Logf("chapter %v", ch)
		}
		t.Logf("auto records %v tickets %v battles %v", list.GetChapterAutoRecordList(), list.GetChapterAutoTicketList(), list.GetChapterAutoBattleList())
	}
	if cur, ok := Find[*protobuf.SC_13000](burst); ok {
		t.Logf("current chapter %d", cur.GetCurrentChapter().GetId())
	}
	if items, ok := Find[*protobuf.SC_15001](burst); ok {
		var desc []string
		for _, it := range items.GetItemList() {
			desc = append(desc, fmt.Sprintf("%d:%d", it.GetId(), it.GetCount()))
		}
		t.Logf("items (%d) %v", len(desc), desc)
	}
	if eq, ok := Find[*protobuf.SC_14001](burst); ok {
		t.Logf("equipment kinds %d", len(eq.GetEquipList()))
		for i, e := range eq.GetEquipList() {
			if i < 15 {
				t.Logf("  equip %v", e)
			}
		}
	}
	if tech, ok := Find[*protobuf.SC_63000](burst); ok {
		t.Logf("tech %v", tech)
	}
	if bp, ok := Find[*protobuf.SC_63100](burst); ok {
		t.Logf("blueprints %d", len(bp.String()))
	}
	if ft, ok := Find[*protobuf.SC_64000](burst); ok {
		t.Logf("fleet tech %d bytes", len(ft.String()))
	}
	if sc, ok := Find[*protobuf.SC_22001](burst); ok {
		t.Logf("skill classes %v", sc)
	}
}
