package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// evSanity checks SC_11200 of a login burst: no duplicate ids, a sane stop
// time, one activity per build pool, the boss rush's data1 0.
func evSanity(l *evLog, who string, burst []proto.Message) {
	list, ok := Find[*protobuf.SC_11200](burst)
	if !l.check(who+": SC_11200 presente", "CS_11001", "SC_11200", fmt.Sprint(ok), ok) {
		return
	}
	now := uint32(time.Now().Unix())
	seen := map[uint32]int{}
	var expired []uint32
	for _, a := range list.GetActivityList() {
		seen[a.GetId()]++
		if st := a.GetStopTime(); st != 0 && st < now {
			expired = append(expired, a.GetId())
		}
	}
	var dups []uint32
	for id, n := range seen {
		if n > 1 {
			dups = append(dups, id)
		}
	}
	l.check(who+": SC_11200 without repeated ids", "", "0 repeated", fmt.Sprintf("%d activities, repeated %v", len(list.GetActivityList()), dups), len(dups) == 0)
	// the local layer sends the reward pages claimed to the end already
	// expired, so the game takes them off its panel (finished_pages.json)
	l.note(who+": SC_11200 expired stop_time", "", "only finished reward pages", fmt.Sprintf("%d expired: %v", len(expired), expired), "INFO")
	if a := evActivity(burst, 51402); a != nil {
		l.check(who+": 51402 data1", "", "0 (no closing pending) and a data1_list of 5", fmt.Sprintf("data1 %d data1_list %v", a.GetData1(), a.GetData1List()), a.GetData1() == 0 && len(a.GetData1List()) == 5)
	}
	if a := evActivity(burst, 6); a != nil {
		y, m, _ := time.Now().In(time.FixedZone("EN", -7*3600)).Date()
		l.check(who+": 6 monthly sign-in year/month", "", fmt.Sprintf("%d/%d", y, int(m)), fmt.Sprintf("%d/%d %v", a.GetData1(), a.GetData2(), a.GetData1List()), a.GetData1() == uint32(y) && a.GetData2() == uint32(m))
	}
}

// evPanelLevel sets a commander's level through the test server's panel
// (disconnects the commander).
func evPanelLevel(t *testing.T, admin string, id, level uint32) {
	t.Helper()
	body := fmt.Sprintf(`{"level":%d}`, level)
	resp, err := http.Post(fmt.Sprintf("http://%s/api/commanders/%d/level", admin, id), "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	t.Logf("panel level %d -> %s", level, resp.Status)
}

// evSweepOps sends, for the activities of the event pages, what each page
// sends (per the Lua), and records the result. want0 lists the ids expected
// to answer 0 for this commander when the activity is open in the calendar;
// either, those whose answer depends on the copy's state (the day's
// sign-in, a shop's currency), which only get recorded.
func evSweepOps(t *testing.T, l *evLog, c *Client, who string, burst []proto.Message, want0, either map[string]bool) {
	type op struct {
		label      string
		act, cmd   uint32
		arg1, arg2 uint32
		args       []uint32
	}
	ops := []op{
		{"7 days (Day7LoginPage, auto on opening)", 3, 1, 0, 0, nil},
		{"new server login 8140 (auto)", 8140, 1, 0, 0, nil},
		{"monthly sign-in (auto)", 6, 1, 0, 0, nil},
		{"monthly sign-in repeated", 6, 1, 0, 0, nil},
		{"level reward 5 (LevelAwardPage)", 4, 1, 5, 0, nil},
		{"top-up reward 9 (ChargeAwardPage take)", 9, 1, 0, 0, nil},
		{"UR tasks 30726 (UrExchangeTaskPage on opening)", 30726, 1, 0, 0, nil},
		{"BF tasks 50665 (type 18)", 50665, 1, 0, 0, nil},
		{"story reward 30209 (StoryAwardPage)", 30209, 1, 101, 0, nil},
		{"guide 30105 (type 44)", 30105, 1, 0, 0, nil},
		{"cruise pass 7031 claim all (cmd 4)", 7031, 4, 0, 0, nil},
		{"cruise pass 7031 base level 100 (cmd 2)", 7031, 2, 100, 0, nil},
		{"BF pass 7306 claim all (cmd 1)", 7306, 1, 0, 0, nil},
		{"paquete de skins 50661 (cmd 1)", 50661, 1, 0, 0, nil},
		{"skin pack 50661 repeated", 50661, 1, 0, 0, nil},
		{"contador de cupones 50664 (cmd 1)", 50664, 1, 0, 0, nil},
		{"coupon 50666 shop 71005 (cmd 1)", 50666, 1, 71005, 0, nil},
		{"META shop 7104 12012 x1", 7104, 1, 12012, 1, nil},
		{"PT 51404 ask for number (cmd 2, on opening)", 51404, 2, 0, 0, nil},
		{"PT 51404 claim up to 100000 (cmd 4)", 51404, 4, 100000, 0, nil},
		{"construction 51401 x1 (cmd 1)", 51401, 1, 1, 0, nil},
		{"catch-up 30445 serie 1 (cmd 1)", 30445, 1, 1, 0, nil},
		{"catch-up 30445 final (cmd 2)", 30445, 2, 0, 0, nil},
		{"catch-up 51688 Bayard (type 69, no op)", 51688, 1, 0, 0, nil},
		{"puzzle 51413 complete without pieces (cmd 1)", 51413, 1, 0, 0, nil},
		{"collection 51410 (passive)", 51410, 1, 0, 0, nil},
		{"ranking 51403 (passive)", 51403, 1, 0, 0, nil},
		{"general shop 51408 (type 27, goes through CS_16001)", 51408, 1, 0, 0, nil},
		{"closed activity 7032 (since 12-01)", 7032, 4, 0, 0, nil},
	}
	for _, o := range ops {
		reply, pushes := evOp(t, c, o.act, o.cmd, o.arg1, o.arg2, o.args)
		key := fmt.Sprintf("%d/%d", o.act, o.cmd)
		want := "result != 0"
		ok := reply.GetResult() != 0
		repeated := strings.Contains(o.label, "repetid") || strings.Contains(o.label, "repeated")
		if want0[key] && !repeated {
			if evOpen(burst, o.act) {
				want, ok = "result 0", reply.GetResult() == 0
			} else {
				want = "result != 0 (the activity is closed in this calendar)"
			}
		}
		got := fmt.Sprintf("result %d award %s number %v build %d pushes %s", reply.GetResult(), evDrops(reply.GetAwardList()), reply.GetNumber(), len(reply.GetBuild()), evPushNames(pushes))
		sent := fmt.Sprintf("CS_11202 act %d cmd %d arg1 %d arg2 %d", o.act, o.cmd, o.arg1, o.arg2)
		if either[key] && !repeated {
			l.note(who+": "+o.label, sent, "depends on the copy's state", got, "INFO")
			continue
		}
		l.check(who+": "+o.label, sent, want, got, ok)
	}
}

// TestEventSweepCommander1 runs the sweep with commander 1.
func TestEventSweepCommander1(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_sweep_c1.json")
	c, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)
	evSanity(l, "c1", burst)
	// commander 1: level awards claimed, 50661 not bought yet; whether the
	// day's sign-in is done and whether it can pay the META shop depend on
	// the copy
	evSweepOps(t, l, c, "c1", burst, map[string]bool{
		"30726/1": true, "50665/1": true, "7031/4": true, "7306/1": true, "50661/1": true, "51404/2": true, "51401/1": true,
	}, map[string]bool{"6/1": true, "7104/1": true})
}

// TestEventSweepNewAccount runs the sweep with a new account.
func TestEventSweepNewAccount(t *testing.T) {
	env := evSetup(t)
	admin := os.Getenv("E2E_ADMIN")
	l := &evLog{t: t}
	defer l.write(env, "rec_sweep_new.json")
	uid := fmt.Sprintf("qa-events-%d", time.Now().Unix())
	c, burst, err := NewAccount(env.addr, uid, "QA-Events", 101171)
	if err != nil {
		t.Fatal(err)
	}
	c.Drain(500 * time.Millisecond)
	l.note("new account", "CS_10020/10022/10024/11001 uid "+uid, "commander created", fmt.Sprintf("commander %d, burst %d messages", c.CommanderID, len(burst)), "INFO")
	evDump(t, env, "login_new.json", burst)
	for _, m := range burst {
		if r, ok := Result(m); ok && r != 0 {
			l.check("new: login burst", "", "result 0 in all", fmt.Sprintf("%s result %d", Name(m), r), false)
		}
	}
	evSanity(l, "new", burst)
	evSweepOps(t, l, c, "new", burst, map[string]bool{
		"3/1": true, "8140/1": true, "6/1": true, "30726/1": true, "50665/1": true, "7031/4": true, "7306/1": true, "51404/2": true, "51401/1": true, "30445/1": true,
	}, nil)
	id := c.CommanderID

	// the boss rush with a new account: 7001 with its starter ship, 7002 locked
	ships := []uint32{}
	if list, ok := Find[*protobuf.SC_12001](burst); ok {
		for _, s := range list.GetShiplist() {
			ships = append(ships, s.GetId())
		}
	}
	l.note("new: ships", "SC_12001", "", fmt.Sprint(ships), "INFO")
	if len(ships) > 0 {
		r, _ := evOp(t, c, evBossRush, 1, 7002, 1, []uint32{70021})
		l.check("new: 7002 locked", "cmd1 arg1 7002", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
		set, _ := evRunSeries(t, l, c, 7001, 1, [][]uint32{ships[:1]}, false, "new: 7001")
		l.check("new: 7001 reward", "", "[8,66133,40]", evDrops(set.GetAwardList()), evDrops(set.GetAwardList()) == "[[8,66133,40]]")
	}
	// puzzle with a new account
	evPuzzle(t, l, c, "new", burst)
	c.Close()

	if admin == "" {
		l.note("new: level rewards", "", "", "E2E_ADMIN undefined: not tested", "LIMIT")
		return
	}
	evPanelLevel(t, admin, id, 55)
	time.Sleep(500 * time.Millisecond)
	c2, burst2, err := LoginCommander(env.addr, env.db, id)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Drain(500 * time.Millisecond)
	if p, ok := Find[*protobuf.SC_11003](burst2); ok {
		l.note("new: level after the panel", "POST /api/commanders/id/level 55", "55", fmt.Sprint(p.GetLevel()), "INFO")
	}
	for i, lv := range []uint32{5, 10, 20, 30, 40, 50, 5, 60} {
		reply, _ := evOp(t, c2, 4, 1, lv, 0, nil)
		want, ok := "result 0", reply.GetResult() == 0
		if i >= 6 {
			// 5 again, 60 not in the table
			want, ok = "result != 0", reply.GetResult() != 0
		}
		l.check(fmt.Sprintf("new (level 55): level reward %d", lv), fmt.Sprintf("CS_11202 act 4 cmd 1 arg1 %d", lv), want, fmt.Sprintf("result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList())), ok)
	}
}

// evPuzzle plays 51413: place the 4 pieces, a hint, complete, extra.
func evPuzzle(t *testing.T, l *evLog, c *Client, who string, burst []proto.Message) {
	if !evOpen(burst, 51413) {
		l.note(who+": puzzle 51413", "", "", "the puzzle is closed in this calendar", "INFO")
		return
	}
	steps := []struct {
		label     string
		cmd, arg1 uint32
		want0     bool
	}{
		{"piece 68771", 2, 68771, true},
		{"piece 68771 repeated", 2, 68771, false},
		{"foreign piece 99999", 2, 99999, false},
		{"complete with pieces missing", 1, 0, false},
		{"piece 68772", 2, 68772, true},
		{"piece 68773", 2, 68773, true},
		{"piece 68774", 2, 68774, true},
		{"clue 68771", 3, 68771, true},
		{"clue 68771 repeated", 3, 68771, false},
		{"complete", 1, 0, true},
		{"complete repeated", 1, 0, false},
		{"extra", 4, 0, true},
		{"extra repeated", 4, 0, false},
	}
	for _, s := range steps {
		reply, _ := evOp(t, c, 51413, s.cmd, s.arg1, 0, nil)
		want, ok := "result != 0", reply.GetResult() != 0
		if s.want0 {
			want, ok = "result 0", reply.GetResult() == 0
		}
		l.check(who+": puzzle 51413 "+s.label, fmt.Sprintf("CS_11202 51413 cmd %d arg1 %d", s.cmd, s.arg1), want, fmt.Sprintf("result %d award %s", reply.GetResult(), evDrops(reply.GetAwardList())), ok)
	}
}
