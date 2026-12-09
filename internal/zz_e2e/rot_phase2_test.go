package e2e

// Rotation test, phase 2: with r04 active in a copy, random daily missions
// (50344), "defeat the boss with Guam afloat" (sub_type 16, list 50345) and
// the music minigame (hub 12, activity 5310). Variables: E2E_ADDR, E2E_DB,
// E2E_ADMIN (the test server's panel).

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

var p2Pool = []uint32{24943, 24944, 24945, 24946, 24947, 24948, 24949, 24950, 24951, 24952, 24953, 24954, 24955, 24956, 24957}

// p2Random sends 50344 cmd 1 and returns the result, the tasks added and
// the tasks taken out.
func p2Random(t *testing.T, c *Client) (uint32, []uint32, []uint32) {
	t.Helper()
	reply, pushes := evOp(t, c, 50344, 1, 0, 0, nil)
	var added, removed []uint32
	for _, msg := range pushes {
		switch m := msg.(type) {
		case *protobuf.SC_20003:
			for _, task := range m.GetInfo() {
				added = append(added, task.GetId())
			}
		case *protobuf.SC_20004:
			removed = append(removed, m.GetIdList()...)
		}
	}
	return reply.GetResult(), added, removed
}

func p2Tasks(burst []proto.Message) []uint32 {
	var ids []uint32
	if list, ok := Find[*protobuf.SC_20001](burst); ok {
		for _, task := range list.GetInfo() {
			if slices.Contains(p2Pool, task.GetId()) && task.GetSubmitTime() == 0 {
				ids = append(ids, task.GetId())
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// TestRotPhase2a: the day's first request and a second request the same day.
func TestRotPhase2a(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	act := p1Activity(burst, 50344)
	if act == nil {
		t.Fatal("50344 did not arrive in SC_11200")
	}
	t.Logf("50344 before: data1 %d; random missions in SC_20001: %v", act.GetData1(), p2Tasks(burst))
	result, added, removed := p2Random(t, c)
	t.Logf("request 1: result %d, added %v, removed %v", result, added, removed)
	if result != 0 || len(added) != 3 {
		t.Errorf("3 new missions with result 0 were expected")
	}
	for _, id := range added {
		if !slices.Contains(p2Pool, id) {
			t.Errorf("mission %d outside 50337's list", id)
		}
	}
	result, added2, removed2 := p2Random(t, c)
	t.Logf("request 2 (same day): result %d, added %v, removed %v", result, added2, removed2)
	if result != 0 || len(added2) != 0 || len(removed2) != 0 {
		t.Errorf("the day's second request changed something")
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	t.Logf("after logging in again: 50344 data1 %d, missions %v", p1Activity(burst2, 50344).GetData1(), p2Tasks(burst2))
}

// TestRotPhase2b: with data1 moved to yesterday in the copy's database, the
// request removes yesterday's and gives 3 new ones.
func TestRotPhase2b(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	before := p2Tasks(burst)
	t.Logf("50344 data1 %d; yesterday's missions %v", p1Activity(burst, 50344).GetData1(), before)
	result, added, removed := p2Random(t, c)
	slices.Sort(removed)
	t.Logf("the new day's request: result %d, added %v, removed %v", result, added, removed)
	if result != 0 || len(added) != 3 || !slices.Equal(removed, before) {
		t.Errorf("removing %v and giving 3 new ones was expected", before)
	}
}

func p2Grant(t *testing.T, drops string) {
	t.Helper()
	admin := os.Getenv("E2E_ADMIN")
	if admin == "" {
		t.Skip("E2E_ADMIN not set")
	}
	resp, err := http.Post("http://"+admin+"/api/commanders/1/grant", "application/json", strings.NewReader(`{"drops":`+drops+`}`))
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("grant %s: %d %s", drops, resp.StatusCode, strings.TrimSpace(string(body)))
	time.Sleep(300 * time.Millisecond)
}

// TestRotPhase2c: Sea of Stars' B3 (1780006, boss 1781213) with Guam afloat
// counts 24958 and not 24959 (Constellation).
func TestRotPhase2c(t *testing.T) {
	env := fleetEnvOrSkip(t)
	p2Grant(t, `[{"type":4,"id":118021,"count":1}]`)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	guam := uint32(0)
	for id, ship := range fleetShips(burst) {
		if ship.GetTemplateId() == 118021 {
			guam = max(guam, id)
		}
	}
	if guam == 0 {
		t.Fatal("Guam is not in the dock")
	}
	t.Logf("Guam: ship %d; 24958 %d, 24959 %d", guam, evTaskProgress(burst, 50345, 24958), evTaskProgress(burst, 50345, 24959))
	m, sortie := fleetSortie(t, c, 1780006, fleetMainFleet(1, []uint32{guam}), 0)
	if m == nil {
		t.Fatalf("sortie to B3 refused: %d", sortie.GetResult())
	}
	m.clear(1, 15)
	t.Logf("B3: battles %d, boss %v, refusals %v", m.battles, m.bossDown, m.refusals)
	if !m.bossDown {
		t.Fatal("the boss was not defeated")
	}
	ret := m.op(0, 0, 0, 0)
	t.Logf("retreat: %d", ret.GetResult())
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	guamTask, other := evTaskProgress(burst2, 50345, 24958), evTaskProgress(burst2, 50345, 24959)
	t.Logf("after the battle: 24958 (Guam) %d, 24959 (Constellation) %d", guamTask, other)
	if guamTask != 1 || other != 0 {
		t.Errorf("24958 at 1 and 24959 at 0 were expected")
	}
	claim, pushes := evClaimTasks(t, c2, 50345, 24958)
	t.Logf("claim 24958: result %d award %s pushes %v", claim.GetResult(), evDrops(claim.GetAwardList()), Names(pushes))
	if claim.GetResult() != 0 {
		t.Errorf("claim of 24958 refused")
	}
}

func p2Hub(t *testing.T, c *Client, cmd uint32, args ...uint32) *protobuf.SC_26104 {
	t.Helper()
	reply, _ := fleetCall[*protobuf.SC_26104](t, c, &protobuf.CS_26103{Hubid: proto.Uint32(12), Cmd: proto.Uint32(cmd), Args1: args}, 200*time.Millisecond)
	hub := reply.GetHub()
	t.Logf("CS_26103 cmd %d %v: result %d award %s hub avail %d used %d", cmd, args, reply.GetResult(), evDrops(reply.GetAwardList()), hub.GetAvailableCnt(), hub.GetUsedCnt())
	return reply
}

// TestRotPhase2d: the music minigame (activity 5310's hub 12).
func TestRotPhase2d(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	hubs, _ := fleetCall[*protobuf.SC_26102](t, c, &protobuf.CS_26101{Type: proto.Uint32(0)}, 200*time.Millisecond)
	var hub *protobuf.MINIGAMEHUB
	for _, h := range hubs.GetHubs() {
		if h.GetId() == 12 {
			hub = h
		}
	}
	if hub == nil {
		t.Fatalf("SC_26102 without hub 12 (%d hubs)", len(hubs.GetHubs()))
	}
	t.Logf("hub 12: available %d, used %d, final %d", hub.GetAvailableCnt(), hub.GetUsedCnt(), hub.GetUltimate())
	if r := p2Hub(t, c, 5, 16, 1).GetResult(); r != 0 {
		t.Errorf("CMD_PLAY refused")
	}
	if r := p2Hub(t, c, 4, 16, 12345, 0).GetResult(); r != 0 {
		t.Errorf("CMD_HIGH_SCORE refused")
	}
	// the music one has no per-stage reward (simple_config_data without a drop):
	// the page shows stages done and the final reward (reward_need 7)
	done := p2Hub(t, c, 1, 12345, 0, 16)
	if done.GetResult() != 0 || done.GetHub().GetUsedCnt() != hub.GetUsedCnt()+1 {
		t.Errorf("CMD_COMPLETE did not add the stage")
	}
	if p2Hub(t, c, 1, 12345, 0, 16).GetResult() == 0 {
		t.Errorf("a second stage the same day accepted (1 ticket per day)")
	}
}

// TestRotPhase2e: with 7 stages done (the copy's database), hub 12's final
// reward only once.
func TestRotPhase2e(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	final := p2Hub(t, c, 2)
	if final.GetResult() != 0 || len(final.GetAwardList()) == 0 {
		t.Errorf("final reward refused or empty")
	}
	if p2Hub(t, c, 2).GetResult() == 0 {
		t.Errorf("final reward claimed twice")
	}
}
