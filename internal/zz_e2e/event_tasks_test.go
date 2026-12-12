package e2e

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// evClaim claims one activity task and records it.
func evClaim(t *testing.T, l *evLog, c *Client, who string, burst []proto.Message, act, task uint32, want0 bool, note string) {
	prog := evTaskProgress(burst, act, task)
	if want0 && !evOpen(burst, act) {
		want0, note = false, note+" (its activity is closed in this calendar)"
	}
	reply, pushes := evClaimTasks(t, c, act, task)
	want, ok := "result != 0", reply.GetResult() != 0
	if want0 {
		want, ok = "result 0", reply.GetResult() == 0
	}
	l.check(fmt.Sprintf("%s: mission %d/%d %s", who, act, task, note), fmt.Sprintf("CS_20205 act %d [%d] (SC_20201 progress %d)", act, task, prog), want, fmt.Sprintf("result %d award %s pushes %s", reply.GetResult(), evDrops(reply.GetAwardList()), evPushNames(pushes)), ok)
}

// evSubmitTask claims a normal task (CS_20005) and records it.
func evSubmitTask(t *testing.T, l *evLog, c *Client, who string, id uint32, want0 bool, note string) {
	reply, pushes, err := c.Call(&protobuf.CS_20005{Id: proto.Uint32(id)}, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	r := reply.(*protobuf.SC_20006)
	want, ok := "result != 0", r.GetResult() != 0
	if want0 {
		want, ok = "result 0", r.GetResult() == 0
	}
	l.check(fmt.Sprintf("%s: task %d %s", who, id, note), fmt.Sprintf("CS_20005 %d", id), want, fmt.Sprintf("result %d award %s pushes %s", r.GetResult(), evDrops(r.GetAwardList()), evPushNames(pushes)), ok)
}

// TestEventTasksCommander1: the event missions and the supply shop item with
// commander 1.
func TestEventTasksCommander1(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_tasks_c1.json")
	c, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)

	evClaim(t, l, c, "c1", burst, 51689, 29212, true, "\"Log in to the game\" (sub 1011)")
	evClaim(t, l, c, "c1", burst, 50663, 29047, true, "\"Log in\" BF (sub 106, 1/1)")
	evClaim(t, l, c, "c1", burst, 51409, 25756, false, "Romantic Grails already claimed")
	evClaim(t, l, c, "c1", burst, 7501, 20611, false, "dorm sign-in (sub 502, without a counter)")
	evClaim(t, l, c, "c1", burst, 980001, 8001, false, "sub 1070 without a counter")
	evSubmitTask(t, l, c, "c1", 27820, false, "magazine 51412 already claimed")

	// the supply shop: 31916 (51408) and 29211
	reply, _, err := c.Call(&protobuf.CS_22101{Type: proto.Uint32(0)}, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	street := reply.(*protobuf.SC_22102).GetStreet()
	var left uint32
	found := false
	for _, g := range street.GetGoodsList() {
		if g.GetGoodsId() == 31916 {
			found, left = true, g.GetBuyCount()
		}
	}
	l.check("c1: general shop shows 31916", "CS_22101", "31916 in goods_list", fmt.Sprintf("%d items, 31916 %v buy_count %d", len(street.GetGoodsList()), found, left), found)
	bought := 0
	var lastDrops string
	for i := 0; i < 21; i++ {
		reply, _, err := c.Call(&protobuf.CS_16001{Id: proto.Uint32(31916), Number: proto.Uint32(1)}, 100*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		r := reply.(*protobuf.SC_16002)
		if r.GetResult() != 0 {
			l.check("c1: purchase 31916 no. "+strconv.Itoa(i+1), "CS_16001 31916 x1", fmt.Sprintf("refusal only after %d purchases", left), fmt.Sprintf("result %d after %d purchases", r.GetResult(), bought), uint32(bought) == left)
			break
		}
		bought++
		lastDrops = evDrops(r.GetDropList())
	}
	l.check("c1: purchases 31916", "CS_16001 31916 x1 repeated", fmt.Sprintf("%d purchases (buy_count) with the box drop", left), fmt.Sprintf("%d purchases, last drop %s", bought, lastDrops), uint32(bought) == left)
	c.Close()
	c2, burst2, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Drain(500 * time.Millisecond)
	evClaim(t, l, c2, "c1", burst2, 51405, 29211, true, "20 boxes from the Supply Shop (sub 52)")

	// the puzzle with commander 1, then a login to read it back
	evPuzzle(t, l, c2, "c1", burst2)
	c2.Close()
	c3, burst3, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c3.Close()
	evDump(t, env, "login_c1_final.json", burst3)
	a := evActivity(burst3, 51413)
	if evOpen(burst3, 51413) {
		l.check("c1: relogin 51413", "CS_11001", "data1 2, data2_list 68771-68774, data3_list [68771]", evJSON(a), a.GetData1() == 2 && len(a.GetData2List()) == 4 && len(a.GetData3List()) == 1)
	} else {
		l.note("c1: relogin 51413", "CS_11001", "", "the puzzle is closed in this calendar", "INFO")
	}
	for _, id := range []uint32{7031, 7306, 50661, 50664, 50666, 51404, 51410, 51412, 30445, 4} {
		l.note(fmt.Sprintf("c1: relogin %d", id), "CS_11001", "", evJSON(evActivity(burst3, id)), "INFO")
	}
	a = evActivity(burst3, 50661)
	if evOpen(burst3, 50661) {
		l.check("c1: relogin 50661 bought", "", "data1 1", fmt.Sprint(a.GetData1()), a.GetData1() == 1)
	} else {
		l.note("c1: relogin 50661 bought", "", "", "the skin pack is closed in this calendar", "INFO")
	}
}

// TestEventTasksNewAccount: the same with the new account (E2E_NEWID).
func TestEventTasksNewAccount(t *testing.T) {
	env := evSetup(t)
	id, _ := strconv.Atoi(os.Getenv("E2E_NEWID"))
	if id == 0 {
		t.Skip("E2E_NEWID not set")
	}
	l := &evLog{t: t}
	defer l.write(env, "rec_tasks_new.json")
	c, burst, err := LoginCommander(env.addr, env.db, uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)
	evDump(t, env, "login_new_2.json", burst)
	a := evActivity(burst, 51413)
	l.check("new: relogin 51413", "CS_11001", "data1 2, data2_list 4 pieces, data3_list [68771]", evJSON(a), a.GetData1() == 2 && len(a.GetData2List()) == 4 && len(a.GetData3List()) == 1)
	a = evActivity(burst, 51402)
	l.check("new: relogin 51402", "CS_11001", "data2_list [7001]", evJSON(a), fmt.Sprint(a.GetData2List()) == "[7001]")
	evClaim(t, l, c, "new", burst, 51689, 29212, true, "\"Log in to the game\" (sub 1011)")
	evClaim(t, l, c, "new", burst, 51690, 29213, true, "\"Log in to the game\" BF (sub 1011)")
	evClaim(t, l, c, "new", burst, 50663, 29047, true, "\"Log in\" BF (sub 106, after signing the month)")
	evClaim(t, l, c, "new", burst, 51405, 29208, false, "(Daily) Build 3 ships, 1 construction")
	evClaim(t, l, c, "new", burst, 51409, 25751, true, "Clear any stage (7001 won)")
	evClaim(t, l, c, "new", burst, 51409, 25756, false, "10,000 Romantic Grails with 40")
	evSubmitTask(t, l, c, "new", 27820, true, "magazine 51412 first")
	evSubmitTask(t, l, c, "new", 27817, true, "magazine 50662 first")
	evSubmitTask(t, l, c, "new", 27820, false, "magazine 51412 repeated")
	c.Close()
	c2, burst2, err := LoginCommander(env.addr, env.db, uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	for _, act := range []uint32{51412, 50662} {
		a := evActivity(burst2, act)
		l.check(fmt.Sprintf("new: relogin %d magazine", act), "CS_11001", "data1 1", fmt.Sprint(a.GetData1()), a.GetData1() == 1)
	}
	for _, act := range []uint32{3, 6, 8140, 4, 30445, 7031, 51404, 51407} {
		l.note(fmt.Sprintf("new: relogin %d", act), "CS_11001", "", evJSON(evActivity(burst2, act)), "INFO")
	}
}
