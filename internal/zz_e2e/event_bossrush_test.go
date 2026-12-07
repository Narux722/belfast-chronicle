package e2e

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const evBossRush = 51402

// evSeries are 51402's series: expeditions in order (activity_series_enemy).
var evSeries = map[uint32][]uint32{
	7001: {2079101},
	7002: {2079201, 2079202},
	7003: {2079301, 2079302, 2079303},
	7004: {2079401, 2079402, 2079403, 2079404},
	7005: {2079501, 2079502, 2079503, 2079504, 2079505},
}

// evBattle fights one battle: CS_40001 then CS_40003 with score. It returns
// SC_40002's result, SC_40004 and the pushes of both.
func evBattle(t *testing.T, c *Client, system, expedition uint32, ships []uint32, score uint32, kills []uint32) (uint32, *protobuf.SC_40004, []proto.Message) {
	t.Helper()
	reply, pushes, err := c.Call(&protobuf.CS_40001{System: proto.Uint32(system), ShipIdList: ships, Data: proto.Uint32(expedition)}, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("CS_40001 %d %d: %v", system, expedition, err)
	}
	begin := reply.(*protobuf.SC_40002)
	if begin.GetResult() != 0 {
		return begin.GetResult(), nil, pushes
	}
	var stats []*protobuf.STATISTICSINFO
	for i, id := range ships {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCaused: proto.Uint32(uint32(1000 * (len(ships) - i))), HpRest: proto.Uint32(5000)})
	}
	req := &protobuf.CS_40003{System: proto.Uint32(system), Data: proto.Uint32(expedition), Key: proto.Uint32(begin.GetKey()), Score: proto.Uint32(score), KillIdList: kills, TotalTime: proto.Uint32(60)}
	if system != 13 {
		req.Statistics = stats
	}
	reply, more, err := c.Call(req, 300*time.Millisecond)
	if err != nil {
		t.Fatalf("CS_40003 %d %d: %v", system, expedition, err)
	}
	return 0, reply.(*protobuf.SC_40004), append(pushes, more...)
}

// evFleets sends 51402's fleets (CS_11204): series*10+n for each list.
func evFleets(t *testing.T, c *Client, series uint32, fleets ...[]uint32) []uint32 {
	t.Helper()
	var groups []*protobuf.GROUPINFO_P11
	var ids []uint32
	for i, ships := range fleets {
		id := series*10 + uint32(i+1)
		groups = append(groups, &protobuf.GROUPINFO_P11{Id: proto.Uint32(id), ShipList: ships})
		ids = append(ids, id)
	}
	reply, _, err := c.Call(&protobuf.CS_11204{ActivityId: proto.Uint32(evBossRush), GroupList: groups}, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("CS_11204: %v", err)
	}
	if r, _ := Result(reply); r != 0 {
		t.Logf("CS_11204 result %d", r)
	}
	return ids
}

// evRunSeries plays a whole series: cmd 1, every battle won (or the first lost
// when lose), cmd 2. It records checks in l.
func evRunSeries(t *testing.T, l *evLog, c *Client, series, mode uint32, fleets [][]uint32, lose bool, label string) (*protobuf.SC_11203, []proto.Message) {
	t.Helper()
	ids := evFleets(t, c, series, fleets...)
	start, pushes := evOp(t, c, evBossRush, 1, series, mode, ids)
	l.check(label+": cmd 1 empezar serie", fmt.Sprintf("CS_11202 51402 cmd1 arg1=%d arg2=%d arg_list=%v", series, mode, ids), "result 0", fmt.Sprintf("result %d", start.GetResult()), start.GetResult() == 0)
	if start.GetResult() != 0 {
		return start, pushes
	}
	system := uint32(12)
	if series == 7005 {
		system = 13
	}
	var all []proto.Message
	for i, exp := range evSeries[series] {
		ships := fleets[0]
		if mode == 2 {
			ships = fleets[i%len(fleets)]
		}
		score := uint32(4)
		if lose && i == 0 {
			score = 1
		}
		kills := []uint32{16910001, 16910002, 16910003, 16910004, 16910005, 16910006}
		r, finish, more := evBattle(t, c, system, exp, ships, score, kills)
		all = append(all, more...)
		got := fmt.Sprintf("SC_40002 %d", r)
		if finish != nil {
			got += fmt.Sprintf(", SC_40004 result %d mvp %d drops %s exp %d pushes %s", finish.GetResult(), finish.GetMvp(), evDrops(finish.GetDropInfo()), len(finish.GetShipExpList()), evPushNames(more))
		}
		ok := r == 0 && finish != nil && finish.GetResult() == 0
		if system == 13 && ok {
			sc, has := Find[*protobuf.SC_24100](more)
			got += fmt.Sprintf(", SC_24100 %v score %d act %d", has, sc.GetScore(), sc.GetActId())
			ok = has && sc.GetActId() == evBossRush && sc.GetScore() > 0
		}
		l.check(fmt.Sprintf("%s: batalla %d/%d sys %d", label, i+1, len(evSeries[series]), system), fmt.Sprintf("CS_40001/40003 data=%d score=%d", exp, score), "0 / 0", got, ok)
		if lose {
			// the next battle must be refused after a loss
			if i+1 < len(evSeries[series]) {
				r2, _, _ := evBattle(t, c, system, evSeries[series][i+1], ships, 4, nil)
				l.check(label+": batalla siguiente tras derrota", fmt.Sprintf("CS_40001 data=%d", evSeries[series][i+1]), "SC_40002 result != 0", fmt.Sprintf("SC_40002 %d", r2), r2 != 0)
			}
			break
		}
	}
	settle, pushes := evOp(t, c, evBossRush, 2, 0, 0, nil)
	sc40009, has := Find[*protobuf.SC_40009](pushes)
	got := fmt.Sprintf("result %d award_list %s number %v; SC_40009 %v (system %d arg1 %d re40004 %d) pushes %s", settle.GetResult(), evDrops(settle.GetAwardList()), settle.GetNumber(), has, sc40009.GetSystem(), sc40009.GetArg1(), len(sc40009.GetRe40004()), evPushNames(pushes))
	if has {
		for _, b := range sc40009.GetRe40004() {
			got += fmt.Sprintf(" [drops %s exp %d pexp %d]", evDrops(b.GetDropInfo()), len(b.GetShipExpList()), b.GetPlayerExp())
		}
	}
	want := len(evSeries[series])
	if lose {
		want = 1
	}
	l.check(label+": cmd 2 cierre", "CS_11202 51402 cmd2", fmt.Sprintf("SC_40009 antes del SC_11203 con %d batallas; result 0", want), got, settle.GetResult() == 0 && has && len(sc40009.GetRe40004()) == want && sc40009.GetArg1() == series)
	return settle, append(all, pushes...)
}

// evActTasks lists act's tasks in the SC_20202 pushes of msgs that carry
// the 107 coalition tasks (29201-29205), "[id:progress ...]".
func evActTasks(msgs []proto.Message, act uint32) string {
	var parts []string
	for _, m := range msgs {
		p, ok := m.(*protobuf.SC_20202)
		if !ok {
			continue
		}
		for _, a := range p.GetInfo() {
			if a.GetActId() != act {
				continue
			}
			for _, tk := range a.GetTasks() {
				if tk.GetId() >= 29201 && tk.GetId() <= 29205 {
					parts = append(parts, fmt.Sprintf("%d:%d", tk.GetId(), tk.GetProgress()))
				}
			}
		}
	}
	sort.Strings(parts)
	return "[" + strings.Join(parts, " ") + "]"
}

// TestEventBossRush plays 51402 end to end with commander 1 on the copy.
func TestEventBossRush(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_bossrush.json")
	c, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)
	br := evActivity(burst, evBossRush)
	l.note("login: 51402 en SC_11200", "CS_11001", "data1 0, data1_list 5 ceros", evJSON(br), "INFO")

	// refusals before anything
	r, _ := evOp(t, c, evBossRush, 2, 0, 0, nil)
	l.check("rechazo: cierre sin serie", "CS_11202 51402 cmd2", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r1, _, _ := evBattle(t, c, 12, 2079101, []uint32{1, 3, 4}, 4, nil)
	l.check("rechazo: batalla sin serie", "CS_40001 sys12 data 2079101", "SC_40002 != 0", fmt.Sprintf("%d", r1), r1 != 0)
	r, _ = evOp(t, c, evBossRush, 1, 7002, 1, []uint32{70021})
	l.check("rechazo: 7002 bloqueada (7001 sin pasar)", "cmd1 arg1 7002", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, evBossRush, 1, 9999, 1, []uint32{99991})
	l.check("rechazo: serie inexistente", "cmd1 arg1 9999", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, evBossRush, 1, 7001, 3, []uint32{70011})
	l.check("rechazo: modo 3", "cmd1 arg1 7001 arg2 3", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, evBossRush, 1, 7001, 1, nil)
	l.check("rechazo: sin flotas", "cmd1 arg1 7001 arg_list []", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	r, _ = evOp(t, c, evBossRush, 9, 0, 0, nil)
	l.check("rechazo: cmd desconocido", "cmd 9", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)

	dd := []uint32{1, 3, 4, 124, 125, 191}        // DD + CL
	heavy := []uint32{26, 49, 52, 57, 79, 82, 19} // CA + BB + CV
	heavy2 := []uint32{61, 85, 23, 24}            // CA + BB + CV
	heavy3 := []uint32{97 /*BC*/, 2, 8}           // BC + CVL
	set, _ := evRunSeries(t, l, c, 7001, 1, [][]uint32{dd[:3]}, false, "7001 Easy modo 1")
	l.check("7001: premio", "", "award_list [8,66133,40]", evDrops(set.GetAwardList()), evDrops(set.GetAwardList()) == "[[8,66133,40]]")

	// a loss in 7002 (mode 1), then a pass in mode 2
	set, _ = evRunSeries(t, l, c, 7002, 1, [][]uint32{dd[:3]}, true, "7002 derrota")
	l.check("7002 derrota: sin premios", "", "award_list vacío", evDrops(set.GetAwardList()), len(set.GetAwardList()) == 0)
	set, _ = evRunSeries(t, l, c, 7002, 2, [][]uint32{dd[:3], dd[3:]}, false, "7002 Normal modo 2")
	l.check("7002 modo 2: premio + extra", "", "award_list [8,66133,165]", evDrops(set.GetAwardList()), evDrops(set.GetAwardList()) == "[[8,66133,165]]")

	// 7003 coalition: without CA/CB, CV/CVL, BB/BC/BM -> 29203-29205
	set, pushes := evRunSeries(t, l, c, 7003, 2, [][]uint32{dd[:2], dd[2:4], dd[4:]}, false, "7003 Hard coalición DD+CL")
	got107 := evActTasks(pushes, 51405)
	l.check("7003 coalición DD+CL: misiones 107", "", "SC_20202 de 51405 con 29203, 29204, 29205", got107, got107 == "[29203:1 29204:1 29205:1]")
	l.check("7003 modo 2: premio", "", "award_list [8,66133,420]", evDrops(set.GetAwardList()), evDrops(set.GetAwardList()) == "[[8,66133,420]]")
	set, pushes = evRunSeries(t, l, c, 7003, 2, [][]uint32{heavy[:3], heavy[3:6], heavy2}, false, "7003 Hard coalición CA+BB+CV")
	got107 = evActTasks(pushes, 51405)
	l.check("7003 coalición CA+BB+CV: misiones 107", "", "SC_20202 de 51405 con 29201, 29202", got107, got107 == "[29201:1 29202:1]")
	_ = heavy3

	// 7004 S.P.: once a day
	set, _ = evRunSeries(t, l, c, 7004, 1, [][]uint32{heavy[:6]}, false, "7004 S.P.")
	l.check("7004: premio", "", "award_list [8,66133,800]", evDrops(set.GetAwardList()), evDrops(set.GetAwardList()) == "[[8,66133,800]]")
	r, _ = evOp(t, c, evBossRush, 1, 7004, 1, []uint32{70041})
	l.check("rechazo: 7004 segunda salida del día", "cmd1 arg1 7004", "result != 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)

	// 7005 EX: system 12 refused, then a full run
	ids := evFleets(t, c, 7005, heavy[:6])
	r, _ = evOp(t, c, evBossRush, 1, 7005, 1, ids)
	if r.GetResult() == 0 {
		r1, _, _ = evBattle(t, c, 12, 2079501, heavy[:6], 4, nil)
		l.check("rechazo: EX con system 12", "CS_40001 sys12 data 2079501", "SC_40002 != 0", fmt.Sprintf("%d", r1), r1 != 0)
	}
	set, _ = evRunSeries(t, l, c, 7005, 1, [][]uint32{heavy[:6]}, false, "7005 EX")
	l.check("7005 EX: sin premios de serie", "", "award_list vacío", evDrops(set.GetAwardList()), len(set.GetAwardList()) == 0)

	// rankings
	for _, rk := range []struct{ kind, act uint32 }{{3, 51407}, {10, 51403}, {10, 0}, {3, 0}} {
		reply, _, err := c.Call(&protobuf.CS_18201{Page: proto.Uint32(1), Type: proto.Uint32(rk.kind), ActId: proto.Uint32(rk.act)}, 100*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		list := reply.(*protobuf.SC_18202)
		reply2, _, err := c.Call(&protobuf.CS_18203{Type: proto.Uint32(rk.kind), ActId: proto.Uint32(rk.act)}, 100*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		mine := reply2.(*protobuf.SC_18204)
		got := fmt.Sprintf("list %d", len(list.GetList()))
		if len(list.GetList()) > 0 {
			got += fmt.Sprintf(" first (%d, %d, %q, lv %d)", list.GetList()[0].GetUserId(), list.GetList()[0].GetPoint(), list.GetList()[0].GetName(), list.GetList()[0].GetLv())
		}
		got += fmt.Sprintf("; mine point %d rank %d", mine.GetPoint(), mine.GetRank())
		l.check(fmt.Sprintf("ranking tipo %d act %d", rk.kind, rk.act), fmt.Sprintf("CS_18201/18203 type %d act %d", rk.kind, rk.act), "1 fila con el comandante, rank 1, puntos > 0", got, len(list.GetList()) == 1 && mine.GetRank() == 1 && mine.GetPoint() > 0)
	}

	// story mode: read the stories, then a story battle (system 7)
	for id := uint32(8181); id <= 8200; id++ {
		reply, _, err := c.Call(&protobuf.CS_11017{StoryId: proto.Uint32(id)}, 50*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if r, _ := Result(reply); r != 0 {
			l.check("historia: leer", fmt.Sprintf("CS_11017 %d", id), "0", fmt.Sprintf("%d", r), false)
		}
	}
	l.note("historia: CS_11017 8181-8200", "20 pedidos", "0", "ver arriba (solo se listan fallas)", "INFO")
	for _, exp := range []uint32{2079601, 2079602} {
		r1, fin, _ := evBattle(t, c, 7, exp, heavy[:6], 4, nil)
		got := fmt.Sprintf("SC_40002 %d", r1)
		if fin != nil {
			got += fmt.Sprintf(" SC_40004 %d", fin.GetResult())
		}
		l.check("historia: batalla PERFORM", fmt.Sprintf("CS_40001/40003 sys7 data %d", exp), "0/0", got, r1 == 0 && fin != nil && fin.GetResult() == 0)
	}
	c.Close()

	// login again: SC_11200 and SC_20201
	c2, burst2, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Drain(500 * time.Millisecond)
	evDump(t, env, "login_c1_after_br.json", burst2)
	for _, id := range []uint32{51402, 51403, 51407, 51404} {
		l.note(fmt.Sprintf("relogin: %d en SC_11200", id), "CS_11001", "", evJSON(evActivity(burst2, id)), "INFO")
	}
	a := evActivity(burst2, 51402)
	l.check("relogin: 51402 series pasadas", "", "data2_list [7001 7004 7005] data3_list [7002 7003] data1_list [1 2 2 1 1]", fmt.Sprintf("data2 %v data3 %v data1 %v", a.GetData2List(), a.GetData3List(), a.GetData1List()), fmt.Sprint(a.GetData2List()) == "[7001 7004 7005]" && fmt.Sprint(a.GetData3List()) == "[7002 7003]")
	a = evActivity(burst2, 51403)
	l.check("relogin: 51403 mejor EX", "", "data1 > 0", fmt.Sprintf("data1 %d", a.GetData1()), a.GetData1() > 0)

	// the event missions after the boss rush
	type tk struct{ act, id uint32 }
	for _, k := range []tk{{51405, 29201}, {51405, 29202}, {51405, 29203}, {51405, 29204}, {51405, 29205}, {51405, 29206}, {51405, 29207}, {51405, 29209}, {51409, 25750}, {51409, 25751}, {51409, 25752}, {51409, 25753}, {51409, 25754}, {51409, 25755}} {
		prog := evTaskProgress(burst2, k.act, k.id)
		reply, pushes := evClaimTasks(t, c2, k.act, k.id)
		want, ok := "result 0", reply.GetResult() == 0
		if k.id == 25753 {
			// 40 clears: about 20 here
			want, ok = "result != 0 (progreso < 40)", reply.GetResult() != 0
		}
		l.check(fmt.Sprintf("misión %d/%d tras boss rush", k.act, k.id), fmt.Sprintf("CS_20205 act %d task %d (progreso en SC_20201: %d)", k.act, k.id, prog), want, fmt.Sprintf("result %d award %s pushes %s", reply.GetResult(), evDrops(reply.GetAwardList()), evPushNames(pushes)), ok)
	}
}
