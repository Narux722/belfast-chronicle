package e2e

// Daily Raids counter as the client sees it.
//
// With daily_raids.json "client_limit" 0 (official client, 3 attempts in its
// table) SC_13201 reports 0 used while at least 3 of the 10 attempts remain;
// with "client_limit" 10 (a client patched to match) it reports the real count. Set E2E_CLIENT_LIMIT to what the
// test server's daily_raids.json has (default 0). Needs E2E_ADDR and E2E_DB of
// a test server with a COPY of the base.

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func dailyReported(msgs []proto.Message, dailyID uint32) (uint32, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if d, ok := msgs[i].(*protobuf.SC_13201); ok {
			for _, c := range d.GetCountList() {
				if c.GetId() == dailyID {
					return c.GetCount(), true
				}
			}
			return 0, true
		}
	}
	return 0, false
}

func TestDailyRaidsClientLimit(t *testing.T) {
	env := fleetEnvOrSkip(t)
	shown, _ := strconv.Atoi(os.Getenv("E2E_CLIENT_LIMIT"))
	const attempts = 10
	expect := func(used int) uint32 { // the server's mapping, written out
		limit := 3 // Escort Mission's limit_time in the official table
		if shown > 0 {
			limit = shown
		}
		remaining := attempts - min(used, attempts)
		return uint32(limit - min(remaining, limit))
	}
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	const daily, stage = uint32(201), uint32(2003) // Escort Mission
	first, _ := dailyReported(burst, daily)
	rep.check("Login", "SC_13201 al entrar", "0 usados", fmt.Sprintf("%d", first), first == 0)

	begin, _ := fleetCall[*protobuf.SC_40002](t, c, &protobuf.CS_40001{System: proto.Uint32(2), ShipIdList: fleet1, Data: proto.Uint32(stage)}, 0)
	rep.check("Empezar", fmt.Sprintf("CS_40001 data %d", stage), "result 0", fmt.Sprintf("result %d", begin.GetResult()), begin.GetResult() == 0)
	var stats []*protobuf.STATISTICSINFO
	for i, id := range fleet1 {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(uint32(1000 - i)), HpRest: proto.Uint32(10000)})
	}
	fin, pushes := fleetCall[*protobuf.SC_40004](t, c, &protobuf.CS_40003{System: proto.Uint32(2), Data: proto.Uint32(stage), Key: proto.Uint32(begin.GetKey()), Score: proto.Uint32(4), Statistics: stats, TotalTime: proto.Uint32(60)}, 400*time.Millisecond)
	got, ok := dailyReported(pushes, daily)
	rep.check("Intento 1 (batalla)", "CS_40003 score 4", fmt.Sprintf("result 0, SC_13201 %d", expect(1)), fmt.Sprintf("result %d, SC_13201 %d (%v)", fin.GetResult(), got, ok), fin.GetResult() == 0 && ok && got == expect(1))

	for used := 2; used <= attempts; used++ {
		quick, pushes := fleetCall[*protobuf.SC_40008](t, c, &protobuf.CS_40007{System: proto.Uint32(2), Id: proto.Uint32(stage), Cnt: proto.Uint32(1)}, 400*time.Millisecond)
		got, ok := dailyReported(pushes, daily)
		rep.check(fmt.Sprintf("Intento %d (Quick Raid)", used), "CS_40007 cnt 1", fmt.Sprintf("result 0, SC_13201 %d", expect(used)), fmt.Sprintf("result %d, SC_13201 %d (%v)", quick.GetResult(), got, ok), quick.GetResult() == 0 && ok && got == expect(used))
	}
	over, _ := fleetCall[*protobuf.SC_40008](t, c, &protobuf.CS_40007{System: proto.Uint32(2), Id: proto.Uint32(stage), Cnt: proto.Uint32(1)}, 0)
	rep.check("Intento 11", "CS_40007 cnt 1", "rechazo", fmt.Sprintf("result %d", over.GetResult()), over.GetResult() != 0)
}
