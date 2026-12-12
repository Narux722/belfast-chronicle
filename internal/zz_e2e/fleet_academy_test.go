package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetAcademyCondition: a Tech Academy project whose condition is
// "Clear Chapter 9 or onward stages for 4 times on Normal Mode" (task 52007,
// sub_type 181) after clearing 9-1 four times. Run after TestFleetResearch
// started project 517 of pool 2.
func TestFleetAcademyCondition(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	progress := func(burst []proto.Message) string {
		if tasks, ok := Find[*protobuf.SC_20001](burst); ok {
			for _, task := range tasks.GetInfo() {
				if task.GetId() == 52007 {
					return fmt.Sprintf("52007 progress %d", task.GetProgress())
				}
			}
		}
		return "52007 is not in SC_20001"
	}
	t.Logf("before: %s", progress(burst))
	// project 517 has the condition; the copy's offers decide whether it's
	// on the list
	offered := false
	if list, ok := Find[*protobuf.SC_63000](burst); ok {
		for _, refresh := range list.GetRefreshList() {
			for _, tech := range refresh.GetTechnologys() {
				if tech.GetId() == 517 {
					offered = true
				}
			}
		}
	}
	if !offered {
		rep.limit("Academy: condition 'Clear Chapter 9 or onward stages x4' (sub_type 181)", "SC_63000", "project 517 offered", "not among the copy's offers")
		return
	}
	won := 0
	for i := 0; i < 4; i++ {
		m, reply := fleetSortie(t, c, 901, fleetMainFleet(1, fleet1), 0)
		if m == nil {
			t.Fatalf("9-1 sortie: %d", reply.GetResult())
		}
		m.clear(1, 20)
		ret := m.op(0, 0, 0, 0)
		if m.bossDown && ret.GetResult() == 0 {
			won++
		}
		t.Logf("9-1 run %d: battles %d boss %v refusals %v", i+1, m.battles, m.bossDown, m.refusals)
	}
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	p := progress(burst)
	end, _ := fleetCall[*protobuf.SC_63004](t, c, &protobuf.CS_63003{TechId: proto.Uint32(517), RefreshId: proto.Uint32(2)}, 200*time.Millisecond)
	rep.check("Academy: condition 'Clear Chapter 9 or onward stages x4' (sub_type 181)", "4 wins in 9-1 + CS_63003 tech 517", "task 52007 at 4 and result 0", fmt.Sprintf("%d wins; %s; CS_63003 result %d", won, p, end.GetResult()), end.GetResult() == 0)
}
