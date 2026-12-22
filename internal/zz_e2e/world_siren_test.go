package e2e

// Operation Siren QA scenarios (2026-11-29). Gated by E2E_WORLD_ADDR (the
// test server), E2E_WORLD_DB (its DB copy) and E2E_WORLD_OUT (a folder for
// the run logs). The scenarios run in order on the same copy (each logs in
// again as commander 1): go test ./internal/zz_e2e/ -run 'TestWorldSiren' -v
// Scratch QA code: delete with the rest of zz_e2e.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func wsEnv(t *testing.T) (addr, dbPath string, out *os.File) {
	addr = os.Getenv("E2E_WORLD_ADDR")
	dbPath = os.Getenv("E2E_WORLD_DB")
	if addr == "" || dbPath == "" {
		t.Skip("E2E_WORLD_ADDR / E2E_WORLD_DB not set")
	}
	if dir := os.Getenv("E2E_WORLD_OUT"); dir != "" {
		f, err := os.OpenFile(filepath.Join(dir, t.Name()+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err == nil {
			out = f
			t.Cleanup(func() { f.Close() })
		}
	}
	return addr, dbPath, out
}

// wsCheck records a check of the QA table.
func wsCheck(b *wsBot, name, sent, want, got string, ok bool) {
	status := "OK"
	if !ok {
		status = "FAIL"
	}
	b.logf("CHECK [%s] %s | sent: %s | want: %s | got: %s", status, name, sent, want, got)
	if !ok {
		b.Problems = append(b.Problems, name+": "+got)
		b.t.Errorf("%s: %s, want %s", name, got, want)
	}
}

func wsResult(msg proto.Message) string {
	r, _ := Result(msg)
	return fmt.Sprintf("%s result=%d", Name(msg), r)
}

// TestWorldSiren0NewAccount: a fresh level 1 account and the world.
func TestWorldSiren0NewAccount(t *testing.T) {
	addr, _, out := wsEnv(t)
	uid := fmt.Sprintf("qa-siren-%d", time.Now().Unix())
	c, burst, err := NewAccount(addr, uid, "QA-Siren", 101171)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := newWSBot(t, c, out)
	b.logf("new commander %d, burst %v", c.CommanderID, Names(burst))
	base, ok := Find[*protobuf.SC_33114](burst)
	wsCheck(b, "SC_33114 on login", "CS_11001", "SC_33114 is_world_open=1 progress=0", fmt.Sprintf("found=%v open=%d progress=%d ships=%v", ok, base.GetIsWorldOpen(), base.GetProgress(), base.GetShipIdList()), ok && base.GetIsWorldOpen() == 1)
	var level uint32
	if p, ok := Find[*protobuf.SC_11003](burst); ok {
		level = p.GetLevel()
	}
	reply, _, err := c.Call(&protobuf.CS_34501{Type: proto.Uint32(0)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	boss := reply.(*protobuf.SC_34502)
	b.logf("SC_34502 level-1: self_boss=%v summon_pt=%d default_boss=%d lv=%d", boss.GetSelfBoss() != nil, boss.GetSummonPt(), boss.GetDefaultBossId(), boss.GetSelfBossLv())

	reply, _, err = c.Call(&protobuf.CS_33000{Type: proto.Uint32(0)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	full := reply.(*protobuf.SC_33001)
	wsCheck(b, "CS_33000 new account", "type 0", "SC_33001 map_id 0 (not activated)", fmt.Sprintf("open=%d map=%d AP=%d camp=%d", full.GetIsWorldOpen(), full.GetWorld().GetMapId(), full.GetWorld().GetActionPower(), full.GetCamp()), full.GetWorld().GetMapId() == 0)

	var fleet []uint32
	if fleets, ok := Find[*protobuf.SC_12101](burst); ok && len(fleets.GetGroupList()) > 0 {
		fleet = fleets.GetGroupList()[0].GetShipList()
	}
	reply, _, err = c.Call(&protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1),
		EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: fleet}}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	act := reply.(*protobuf.SC_33102)
	b.logf("CHECK [INFO] Activation at level %d (the client requires 60, open_systems_limited 19) | sent: CS_33101 id 200 entrance 1 fleet %v | got: %s map=%d", level, fleet, wsResult(act), act.GetWorld().GetMapId())
	if act.GetResult() == 0 {
		b.setWorld(act.GetWorld())
		if err := b.loadMap(); err != nil {
			t.Fatal(err)
		}
		b.logf("new account map: %s", b.describeMap())
	}
}

// TestWorldSiren1Activate: commander 1's world before and at its activation.
func TestWorldSiren1Activate(t *testing.T) {
	addr, dbPath, out := wsEnv(t)
	c, burst, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := newWSBot(t, c, out)
	base, ok := Find[*protobuf.SC_33114](burst)
	wsCheck(b, "SC_33114 on login (cmdt 1)", "CS_11001", "is_world_open=1", fmt.Sprintf("found=%v open=%d progress=%d ships=%d cmds=%d", ok, base.GetIsWorldOpen(), base.GetProgress(), len(base.GetShipIdList()), len(base.GetCmdIdList())), ok && base.GetIsWorldOpen() == 1)

	reply, _, err := c.Call(&protobuf.CS_34501{Type: proto.Uint32(0)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	boss := reply.(*protobuf.SC_34502)
	b.logf("SC_34502: self_boss=%v (id %d) summon_pt=%d free=%d default=%d lv=%d fight_count=%d", boss.GetSelfBoss() != nil, boss.GetSelfBoss().GetId(), boss.GetSummonPt(), boss.GetSummonFree(), boss.GetDefaultBossId(), boss.GetSelfBossLv(), boss.GetFightCount())

	reply, _, err = c.Call(&protobuf.CS_33000{Type: proto.Uint32(0)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	full := reply.(*protobuf.SC_33001)
	w := full.GetWorld()
	if w.GetMapId() != 0 {
		wsAlreadyActive(t, b, c, burst, w)
		return
	}
	wsCheck(b, "CS_33000 before activating", "type 0", "map_id 0, AP 0/200 or 200", fmt.Sprintf("open=%d map=%d AP=%d+%d last=%d fleets(default)=%d count=%+v", full.GetIsWorldOpen(), w.GetMapId(), w.GetActionPower(), w.GetActionPowerExtra(), w.GetLastRecoverTimestamp(), len(full.GetFleetList()), full.GetCountInfo()), w.GetMapId() == 0)

	// what the client never sends before an activation must be refused
	for _, req := range []proto.Message{
		&protobuf.CS_33112{Type: proto.Uint32(1)},
		&protobuf.CS_33108{Type: proto.Uint32(1)},
		&protobuf.CS_33106{Id: proto.Uint32(200)},
		&protobuf.CS_33103{Act: proto.Uint32(wsOpMove), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(1), ActArg_2: proto.Uint32(1)},
		&protobuf.CS_33401{MapId: proto.Uint32(1)},
	} {
		reply, _, err := c.Call(req, 0)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := Result(reply)
		if p, ok := reply.(*protobuf.SC_33402); ok {
			r = 0
			if p.GetPort().GetPortId() == 0 {
				r = 1
			}
		}
		wsCheck(b, "Refusal without activating "+Name(req), fmt.Sprintf("%v", req), "result != 0", wsResult(reply), r != 0)
	}

	fleets, _ := Find[*protobuf.SC_12101](burst)
	var f1 []uint32
	for _, g := range fleets.GetGroupList() {
		switch g.GetId() {
		case 1:
			f1 = g.GetShipList()
		}
	}
	f2, f3, subs := wsDockFleets(t, f1)
	b.logf("fleets: 1=%v 2=%v 3=%v subs=%v", f1, f2, f3, subs)
	bad := []struct {
		name string
		req  *protobuf.CS_33101
	}{
		{"a map that is not the tutorial (id 1)", &protobuf.CS_33101{Id: proto.Uint32(99999), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}}}},
		{"nonexistent ship", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: []uint32{4000000000}}}}},
		{"a submarine mixed in a normal fleet", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: append(slices.Clone(f1[:5]), subs[0])}}}},
		{"a submarine fleet with progress 0", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}, {ShipIdList: f2}, {ShipIdList: subs}}}},
		{"another's cat", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1, Commanders: []*protobuf.COMMANDERSINFO{{Pos: proto.Uint32(1), Id: proto.Uint32(4000000000)}}}}}},
		{"repeated ship", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}, {ShipIdList: f1[:1]}}}},
		{"3 fleets with progress 0", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1), EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}, {ShipIdList: f2}, {ShipIdList: f3}}}},
		{"without fleets", &protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1)}},
	}
	for _, tc := range bad {
		reply, _, err := c.Call(tc.req, 0)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := Result(reply)
		wsCheck(b, "CS_33101 invalid: "+tc.name, "", "result != 0", wsResult(reply), r != 0)
	}

	reply, pushes, err := c.Call(&protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1),
		EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}, {ShipIdList: f2}}}, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	act := reply.(*protobuf.SC_33102)
	w = act.GetWorld()
	wsCheck(b, "CS_33101 activation (tutorial 200, entrance 1, fleets 1 and 2)", "id 200 enter 1 camp 1", "result 0, map 200, 2 fleets, AP 200",
		fmt.Sprintf("%s map=%d enter=%d groups=%d AP=%d+%d chapters=%v expire=%s awards=%d pushes=%v", wsResult(act), w.GetMapId(), w.GetEnterMapId(), len(w.GetGroupList()), w.GetActionPower(), w.GetActionPowerExtra(), w.GetChapterList(), time.Unix(int64(w.GetLastChangeGroupTimestamp()), 0).Format(time.DateTime), len(act.GetChapterAward()), Names(pushes)),
		act.GetResult() == 0 && w.GetMapId() == 200 && len(w.GetGroupList()) == 2)
	if act.GetResult() != 0 {
		t.Fatal("activation refused")
	}
	b.setWorld(w)
	for _, g := range w.GetGroupList() {
		b.logf("group %d at (%d,%d) ships %d hp %v", g.GetId(), g.GetPos().GetRow(), g.GetPos().GetColumn(), len(g.GetShipList()), g.GetShipList())
	}
	reply, _, err = c.Call(&protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1),
		EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := Result(reply)
	wsCheck(b, "CS_33101 a second time (already activated)", "", "result != 0", wsResult(reply), r != 0)

	if err := b.loadMap(); err != nil {
		t.Fatal(err)
	}
	b.logf("map 200: %s", b.describeMap())

	// SC_33001 now
	again, err := b.fullState()
	if err != nil {
		t.Fatal(err)
	}
	wsCheck(b, "CS_33000 type 1 after activating", "type 1", "map 200, fleet_list = fleets", fmt.Sprintf("map=%d fleet_list=%d progress=%d", again.GetWorld().GetMapId(), len(again.GetFleetList()), again.GetCountInfo().GetTaskProgress()), again.GetWorld().GetMapId() == 200)
	reply, _, err = c.Call(&protobuf.CS_33112{Type: proto.Uint32(1)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	kill := reply.(*protobuf.SC_33113)
	wsCheck(b, "CS_33112 type 1 (reset not expired)", "type 1", "result 0, time = expiry", fmt.Sprintf("%s time=%s", wsResult(kill), time.Unix(int64(kill.GetTime()), 0).Format(time.DateTime)), kill.GetResult() == 0 && kill.GetTime() > uint32(time.Now().Unix()))
	reply, _, err = c.Call(&protobuf.CS_33112{Type: proto.Uint32(2)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	kill = reply.(*protobuf.SC_33113)
	b.logf("CS_33112 type 2: %s sairen=%v", wsResult(kill), kill.GetSairenChapter())
}

// wsAlreadyActive covers a copy whose commander 1 already has Operation
// Siren running (the real base after its activation): the refusals before
// an activation and the activation itself can't be tried on it, so it checks
// what applies then: a second activation is refused and the reset timer is
// still ahead.
func wsAlreadyActive(t *testing.T, b *wsBot, c *Client, burst []proto.Message, w *protobuf.WORLDINFO) {
	t.Helper()
	b.logf("CHECK [INFO] Siren already active in the copy (map %d, AP %d): without the previous refusals or the activation", w.GetMapId(), w.GetActionPower())
	fleets, _ := Find[*protobuf.SC_12101](burst)
	var f1 []uint32
	for _, g := range fleets.GetGroupList() {
		if g.GetId() == 1 {
			f1 = g.GetShipList()
		}
	}
	reply, _, err := c.Call(&protobuf.CS_33101{Id: proto.Uint32(200), EnterMapId: proto.Uint32(1), Camp: proto.Uint32(1),
		EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := Result(reply)
	wsCheck(b, "CS_33101 with Siren active", "id 200 enter 1 camp 1", "result != 0", wsResult(reply), r != 0)
	reply, _, err = c.Call(&protobuf.CS_33112{Type: proto.Uint32(1)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	kill := reply.(*protobuf.SC_33113)
	wsCheck(b, "CS_33112 type 1 (reset not expired)", "type 1", "result 0, time = expiry", fmt.Sprintf("%s time=%s", wsResult(kill), time.Unix(int64(kill.GetTime()), 0).Format(time.DateTime)), kill.GetResult() == 0 && kill.GetTime() > uint32(time.Now().Unix()))
	if len(b.Problems) > 0 {
		t.Errorf("checks failed: %v", b.Problems)
	}
}

// TestWorldSiren2Play: the bot plays commander 1's world from where it is.
func TestWorldSiren2Play(t *testing.T) {
	addr, dbPath, out := wsEnv(t)
	c, _, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := newWSBot(t, c, out)
	full, err := b.fullState()
	if err != nil {
		t.Fatal(err)
	}
	if full.GetWorld().GetMapId() == 0 {
		t.Skip("world not activated")
	}
	b.setWorld(full.GetWorld())
	progress := full.GetCountInfo().GetTaskProgress()
	b.logf("start: map %d template %d entrance %d progress %d AP %d", b.mapID, b.templateID, b.entrance, progress, b.power)
	if err := b.loadMap(); err != nil {
		t.Fatal(err)
	}
	b.logf("map: %s", b.describeMap())
	steps := 300
	if s := os.Getenv("E2E_WORLD_STEPS"); s != "" {
		fmt.Sscan(s, &steps)
	}
	lastMap := b.mapID
	tried := map[uint32]int{}
	for i := 0; i < steps; i++ {
		more, err := b.step()
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if b.mapID != lastMap || i%40 == 39 || !more {
			lastMap = b.mapID
			b.checkConsistency(fmt.Sprintf("step %d map %d", i, b.mapID))
			st, err := b.fullState()
			if err != nil {
				t.Fatal(err)
			}
			if p := st.GetCountInfo().GetTaskProgress(); p != progress {
				b.logf("PROGRESS %d -> %d (step %d, map %d)", progress, p, i, b.mapID)
				progress = p
			}
			if st.GetWorld().GetMapId() != b.mapID {
				b.problem("server active map %d, bot thinks %d", st.GetWorld().GetMapId(), b.mapID)
				b.setWorld(st.GetWorld())
				_ = b.loadMap()
			}
		}
		if !more {
			n, err := b.submitTasks()
			if err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				continue
			}
			if len(b.unreachable) > 0 {
				if ok, err := b.switchFleet(); err != nil {
					t.Fatal(err)
				} else if ok {
					continue
				}
			}
			dest, entrance, task := b.storyMap()
			if dest == 0 || dest == b.mapID || tried[dest] > 1 {
				b.logf("nothing left to do at step %d (story map %d entrance %d task %d)", i, dest, entrance, task)
				break
			}
			tried[dest]++
			var cells []wsCell
			if pos, ok := wsTransportPos(wsFirstTemplate(dest), b.entrance, entrance); ok {
				cells = append(cells, pos)
			}
			b.logf("transport cell (CalcTransportPos) %v", cells)
			r, err := b.op(wsOpTransport, b.active, dest, entrance, cells...)
			if err != nil {
				t.Fatal(err)
			}
			b.logf("transport to story map %d through entrance %d (task %d) -> result %d", dest, entrance, task, r.GetResult())
			if r.GetResult() != 0 {
				b.problem("transport to %d entrance %d (task %d) refused %d", dest, entrance, task, r.GetResult())
				break
			}
		}
	}
	st, err := b.fullState()
	if err != nil {
		t.Fatal(err)
	}
	w := st.GetWorld()
	b.logf("END: map %d entrance %d progress %d AP %d+%d steps %d items %v tasks %v", w.GetMapId(), w.GetEnterMapId(), st.GetCountInfo().GetTaskProgress(), w.GetActionPower(), w.GetActionPowerExtra(), st.GetCountInfo().GetStepCount(), w.GetItemList(), w.GetTaskList())
	b.logf("ops %v refused %v battles %d (refused %d) maps %v", b.Ops, b.Refused, b.Battles, b.BattleRefuse, b.Maps)
	b.logf("map: %s", b.describeMap())
	for _, p := range b.Problems {
		t.Log("PROBLEM:", p)
	}
}

// wsDockFleets picks from the test server's back-office (E2E_WORLD_ADMIN) two
// more fleets of 3 vanguards and 3 mains and a submarine fleet of 3, the best
// levels first, none in used nor of the same name twice.
func wsDockFleets(t *testing.T, used []uint32) (f2, f3, subs []uint32) {
	admin := os.Getenv("E2E_WORLD_ADMIN")
	if admin == "" {
		t.Skip("E2E_WORLD_ADMIN not set")
	}
	resp, err := http.Get("http://" + admin + "/api/commanders/1/dock")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var dock struct {
		Ships []struct {
			ID    uint32 `json:"id"`
			Name  string `json:"name"`
			Level uint32 `json:"level"`
			Team  string `json:"team"`
		} `json:"ships"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dock); err != nil {
		t.Fatal(err)
	}
	slices.SortStableFunc(dock.Ships, func(a, b struct {
		ID    uint32 `json:"id"`
		Name  string `json:"name"`
		Level uint32 `json:"level"`
		Team  string `json:"team"`
	}) int {
		return int(b.Level) - int(a.Level)
	})
	names := map[string]bool{}
	taken := map[uint32]bool{}
	for _, id := range used {
		taken[id] = true
	}
	for _, s := range dock.Ships {
		if taken[s.ID] {
			names[s.Name] = true
		}
	}
	pick := func(team string, n int) []uint32 {
		var ids []uint32
		for _, s := range dock.Ships {
			if len(ids) == n {
				break
			}
			if s.Team != team || taken[s.ID] || names[s.Name] {
				continue
			}
			taken[s.ID], names[s.Name] = true, true
			ids = append(ids, s.ID)
		}
		return ids
	}
	f2 = append(pick("vanguard", 3), pick("main", 3)...)
	f3 = append(pick("vanguard", 3), pick("main", 3)...)
	subs = pick("submarine", 3)
	return f2, f3, subs
}

// wsFirstTemplate is world_chapter_random.template_id[1][1] (the template
// CalcTransportPos lays out).
func wsFirstTemplate(randomID uint32) uint32 {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "ShareCfg", "world_chapter_random.json"))
	if err != nil {
		return 0
	}
	var rows map[string]struct {
		TemplateID [][]uint32 `json:"template_id"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return 0
	}
	if r := rows[fmt.Sprint(randomID)]; len(r.TemplateID) > 0 && len(r.TemplateID[0]) > 0 {
		return r.TemplateID[0][0]
	}
	return 0
}
