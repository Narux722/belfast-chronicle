package e2e

// Rotation test, phase 1: with r04 active in a copy, event PT in a
// Snowrealm chapter, PT in page 50463's data1, PT claim, a purchase in shop
// 50464 (and one more than the limit) and frame 50470. Variables: E2E_ADDR,
// E2E_DB.

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func p1Activity(msgs []proto.Message, id uint32) *protobuf.ACTIVITYINFO {
	var found *protobuf.ACTIVITYINFO
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *protobuf.SC_11200:
			for _, a := range m.GetActivityList() {
				if a.GetId() == id {
					found = a
				}
			}
		case *protobuf.SC_11201:
			if m.GetActivityInfo().GetId() == id {
				found = m.GetActivityInfo()
			}
		}
	}
	return found
}

func TestRotPhase1(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	for _, msg := range burst {
		if r, ok := Result(msg); ok && r != 0 {
			t.Logf("login: %s result %d", Name(msg), r)
		}
	}
	var open []uint32
	if list, ok := Find[*protobuf.SC_11200](burst); ok {
		for _, a := range list.GetActivityList() {
			open = append(open, a.GetId())
		}
	}
	t.Logf("SC_11200: %d activities: %v", len(open), open)
	for _, id := range []uint32{50461, 50463, 50464, 50470} {
		if p1Activity(burst, id) == nil {
			t.Errorf("activity %d did not arrive in SC_11200", id)
		}
	}
	page := p1Activity(burst, 50463)
	before := page.GetData1()
	t.Logf("50463 before: data1 %d data1_list %v", before, page.GetData1List())
	frame := p1Activity(burst, 50470)
	t.Logf("50470 (frame): data1 %d data2 %d", frame.GetData1(), frame.GetData2())
	res := fleetResources(burst)
	t.Logf("resource 638 before: %d", res[638])

	if cur, ok := Find[*protobuf.SC_13000](burst); ok && cur.GetCurrentChapter().GetId() != 0 {
		t.Logf("there was a chapter in progress (%d): retreat", cur.GetCurrentChapter().GetId())
		reply, _ := fleetCall[*protobuf.SC_13104](t, c, &protobuf.CS_13103{Act: proto.Uint32(0), GroupId: proto.Uint32(0), ActArg_1: proto.Uint32(0), ActArg_2: proto.Uint32(0)}, 200*time.Millisecond)
		t.Logf("previous retreat: %d", reply.GetResult())
	}

	// the commander's fleet 1
	groups := fleetGroups(burst)
	ships := groups[1].GetShipList()
	if len(ships) == 0 {
		t.Fatal("fleet 1 empty")
	}
	m, sortie := fleetSortie(t, c, 1790001, fleetMainFleet(1, ships), 0)
	if m == nil {
		t.Fatalf("sortie to A1 (1790001) refused: %d", sortie.GetResult())
	}
	m.clear(1, 12)
	t.Logf("battles %d, boss %v, refusals %v", m.battles, m.bossDown, m.refusals)
	pt := uint32(0)
	for _, d := range m.drops {
		if d.GetType() == 1 && d.GetId() == 638 {
			pt += d.GetNumber()
		}
	}
	t.Logf("PT 638 in the battles: %d (drops %s)", pt, fleetDrops(m.drops))
	if pt == 0 {
		t.Errorf("A1's battles gave no PT 638")
	}
	ret := m.op(0, 0, 0, 0)
	t.Logf("retreat: %d", ret.GetResult())

	// the page's data1 after logging in again (and the push each battle sent)
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	page2 := p1Activity(burst2, 50463)
	t.Logf("50463 after: data1 %d (before %d, +%d)", page2.GetData1(), before, page2.GetData1()-before)
	if page2.GetData1()-before != pt {
		t.Errorf("data1 rose %d, the PT earned was %d", page2.GetData1()-before, pt)
	}
	res2 := fleetResources(burst2)
	t.Logf("resource 638 after: %d", res2[638])

	// PT claim: the first unclaimed and reached target
	targets := []uint32{100, 300, 500, 700, 1000, 1500}
	claimed := map[uint32]bool{}
	for _, v := range page2.GetData1List() {
		claimed[v] = true
	}
	for _, target := range targets {
		if claimed[target] || target > page2.GetData1() {
			continue
		}
		reply, pushes := evOp(t, c2, 50463, 1, target, 0, nil)
		t.Logf("PT claim %d: result %d award %s pushes %v", target, reply.GetResult(), evDrops(reply.GetAwardList()), Names(pushes))
		if reply.GetResult() != 0 {
			t.Errorf("PT claim %d refused", target)
		}
		again, _ := evOp(t, c2, 50463, 1, target, 0, nil)
		t.Logf("PT claim %d again: result %d (a refusal is expected)", target, again.GetResult())
		if again.GetResult() == 0 {
			t.Errorf("repeated PT claim %d accepted", target)
		}
		break
	}

	// PT given outside a battle (the copy's panel: mail, missions...)
	c2.Close()
	grant := `{"drops":[{"type":1,"id":638,"count":3000}]}`
	resp, err := http.Post("http://"+p1Admin()+"/api/commanders/1/grant", "application/json", strings.NewReader(grant))
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("grant 3000 PT 638: %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	time.Sleep(300 * time.Millisecond)
	c2, burst2 = fleetRelogin(t, env, 1)
	defer c2.Close()
	page3 := p1Activity(burst2, 50463)
	t.Logf("50463 after the grant: data1 %d (+%d)", page3.GetData1(), page3.GetData1()-page2.GetData1())
	if page3.GetData1()-page2.GetData1() != 3000 {
		t.Errorf("the grant did not add 3000 to data1")
	}

	// shop 50464: item 3833 (300 PT, limit 4): 4 purchases ok, the 5th not
	for i := 1; i <= 5; i++ {
		reply, _ := evOp(t, c2, 50464, 1, 3833, 1, nil)
		t.Logf("purchase %d of 3833: result %d award %s", i, reply.GetResult(), evDrops(reply.GetAwardList()))
		if i <= 4 && reply.GetResult() != 0 {
			t.Errorf("purchase %d refused", i)
		}
		if i == 5 && reply.GetResult() == 0 {
			t.Errorf("purchase beyond the limit accepted")
		}
	}

	// frame 50470
	reply, _ := evOp(t, c2, 50470, 1, 0, 0, nil)
	t.Logf("frame: result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList()))
	if reply.GetResult() != 0 {
		t.Errorf("frame claim refused")
	}
	again, _ := evOp(t, c2, 50470, 1, 0, 0, nil)
	t.Logf("frame again: result %d (a refusal is expected)", again.GetResult())
	if again.GetResult() == 0 {
		t.Errorf("frame claimed twice")
	}

	// Heart-Linking: SP1 (1800001) gives page 5308's PT 407 (linkActID 5301) and
	// mission 19984 "Clear SP1" pays it with placeholder 59571
	hlBefore := p1Activity(burst2, 5308).GetData1()
	t.Logf("5308 before: data1 %d", hlBefore)
	m2, sortie2 := fleetSortie(t, c2, 1800001, fleetMainFleet(1, ships), 0)
	if m2 == nil {
		t.Fatalf("sortie to SP1 refused: %d", sortie2.GetResult())
	}
	m2.clear(1, 12)
	pt407 := uint32(0)
	for _, d := range m2.drops {
		if d.GetType() == 1 && d.GetId() == 407 {
			pt407 += d.GetNumber()
		}
	}
	t.Logf("SP1: battles %d, boss %v, PT 407 %d, refusals %v", m2.battles, m2.bossDown, pt407, m2.refusals)
	if pt407 == 0 {
		t.Errorf("SP1 did not give PT 407")
	}
	ret2 := m2.op(0, 0, 0, 0)
	t.Logf("retreat: %d", ret2.GetResult())
	// "Clear SP1" (19984) asks to clear SP1, which has progress_boss 50: two
	// bosses. It is claimed in TestRotPhase1b, after the second run.

	// final state after logging in again
	c2.Close()
	c3, burst3 := fleetRelogin(t, env, 1)
	defer c3.Close()
	shop := p1Activity(burst3, 50464)
	t.Logf("50464 final: data1_list %v data2_list %v", shop.GetData1List(), shop.GetData2List())
	f := p1Activity(burst3, 50470)
	t.Logf("50470 final: data1 %d data2 %d", f.GetData1(), f.GetData2())
	t.Logf("resource 638 final: %d", fleetResources(burst3)[638])
	hl := p1Activity(burst3, 5308)
	t.Logf("5308 final: data1 %d (+%d; battles %d), resource 407 %d", hl.GetData1(), hl.GetData1()-hlBefore, pt407, fleetResources(burst3)[407])
	if hl.GetData1()-hlBefore != pt407 {
		t.Errorf("5308 data1 rose %d, expected %d", hl.GetData1()-hlBefore, pt407)
	}
}

// TestRotPhase1b: SP1's second run (progress_boss 50: two bosses to clear
// it) and mission 19984, which pays with placeholder 59571 (resource 407).
func TestRotPhase1b(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	before := p1Activity(burst, 5308).GetData1()
	res407 := fleetResources(burst)[407]
	t.Logf("5308 before: data1 %d, resource 407 %d", before, res407)
	ships := fleetGroups(burst)[1].GetShipList()
	m, sortie := fleetSortie(t, c, 1800001, fleetMainFleet(1, ships), 0)
	if m == nil {
		t.Fatalf("sortie to SP1 refused: %d", sortie.GetResult())
	}
	m.clear(1, 12)
	pt := uint32(0)
	for _, d := range m.drops {
		if d.GetType() == 1 && d.GetId() == 407 {
			pt += d.GetNumber()
		}
	}
	t.Logf("SP1: battles %d, boss %v, PT 407 %d", m.battles, m.bossDown, pt)
	ret := m.op(0, 0, 0, 0)
	t.Logf("retreat: %d", ret.GetResult())
	claim, pushes := evClaimTasks(t, c, 5312, 19984)
	t.Logf("mission 19984: result %d award %s pushes %v", claim.GetResult(), evDrops(claim.GetAwardList()), Names(pushes))
	got := false
	for _, d := range claim.GetAwardList() {
		if d.GetType() == 1 && d.GetId() == 407 && d.GetNumber() == 200 {
			got = true
		}
		if d.GetType() == 2 && d.GetId() == 59571 {
			t.Errorf("the mission still gives placeholder item 59571")
		}
	}
	if !got {
		t.Errorf("the mission did not give resource 407 x200")
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	after := p1Activity(burst2, 5308).GetData1()
	t.Logf("5308 after: data1 %d (+%d; battles %d + mission 200), resource 407 %d", after, after-before, pt, fleetResources(burst2)[407])
	if after-before != pt+200 {
		t.Errorf("5308 data1 rose %d, expected %d", after-before, pt+200)
	}
	if items, ok := Find[*protobuf.SC_15001](burst2); ok {
		for _, it := range items.GetItemList() {
			if it.GetId() == 59571 {
				t.Errorf("placeholder item 59571 was left in the bag (%d)", it.GetCount())
			}
		}
	}
}

// p1Admin is the test server's panel (E2E_ADMIN, 127.0.0.1:18081 by default).
func p1Admin() string {
	if admin := os.Getenv("E2E_ADMIN"); admin != "" {
		return admin
	}
	return "127.0.0.1:18081"
}
