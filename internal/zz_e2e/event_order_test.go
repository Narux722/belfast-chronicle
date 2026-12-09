package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEventOrderAndFleets (commander 1): the boss rush fleets of several
// series kept across a login, the order of SC_24100 and SC_40004 in an EX
// battle, the sticker missions.
func TestEventOrderAndFleets(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_order_c1.json")
	c, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Drain(500 * time.Millisecond)

	// fleets: the client sends only the series' fleets (BossRushFleetSelectMediator: seriesData:GetFleets())
	evFleets(t, c, 7001, []uint32{1, 3, 4})
	evFleets(t, c, 7002, []uint32{124, 125}, []uint32{191, 220})
	evFleets(t, c, 7005, []uint32{26, 49, 52})

	// EX battle: the order of the messages
	if r, _ := evOp(t, c, evBossRush, 1, 7005, 1, []uint32{70051}); r.GetResult() == 0 {
		reply, _, err := c.Call(&protobuf.CS_40001{System: proto.Uint32(13), ShipIdList: []uint32{26, 49, 52}, Data: proto.Uint32(2079501)}, 100*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		key := reply.(*protobuf.SC_40002).GetKey()
		if err := c.Send(&protobuf.CS_40003{System: proto.Uint32(13), Data: proto.Uint32(2079501), Key: proto.Uint32(key), Score: proto.Uint32(4), TotalTime: proto.Uint32(100)}); err != nil {
			t.Fatal(err)
		}
		msgs := c.Drain(1500 * time.Millisecond)
		names := Names(msgs)
		i24100, i40004 := -1, -1
		for i, n := range names {
			if n == "SC_24100" && i24100 < 0 {
				i24100 = i
			}
			if n == "SC_40004" && i40004 < 0 {
				i40004 = i
			}
		}
		l.check("EX: order SC_24100 / SC_40004", "CS_40003 sys13 data 2079501", "SC_24100 before SC_40004", fmt.Sprint(names), i24100 >= 0 && i40004 >= 0 && i24100 < i40004)
		evOp(t, c, evBossRush, 2, 0, 0, nil)
	}
	for _, task := range []uint32{25748, 25749} {
		evClaim(t, l, c, "c1", burst, 51409, task, false, "stickers (sub 131, without a counter)")
	}
	c.Close()

	c2, burst2, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	a := evActivity(burst2, evBossRush)
	var ids []uint32
	for _, g := range a.GetGroupList() {
		ids = append(ids, g.GetId())
	}
	l.check("boss rush fleets after logging in again", "CS_11204 for 7001, 7002 and 7005 and CS_11001", "group_list 70011, 70021, 70022, 70051", fmt.Sprint(ids), len(ids) == 4)
}

// TestEventStoreDate (commander 1): the type 113 activity 51114
// (ActivityStoreDataCommand, CS_26160) and its data back at login.
func TestEventStoreDate(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_storedate_c1.json")
	c, _, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Drain(500 * time.Millisecond)
	reply, _, err := c.Call(&protobuf.CS_26160{ActId: proto.Uint32(51114), IntValue: proto.Uint32(7), StrValue: proto.String("qa")}, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := Result(reply)
	l.check("51114 (113) save a value", "CS_26160 act 51114 int 7 str qa", "result 0", fmt.Sprintf("%s result %d", Name(reply), r), r == 0)
	c.Close()
	c2, burst, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	a := evActivity(burst, 51114)
	l.check("51114 relogin", "CS_11001", "data1 7 str_data1 qa", evJSON(a), a.GetData1() == 7 && a.GetStrData1() == "qa")
}

// TestEventEXRetry (commander 1, 7004 passed): an EX battle lost sends no
// CS_40003 (BattleGateBossRushEX): the same battle begun again must be
// accepted; a series given up halfway settles without awards.
func TestEventEXRetry(t *testing.T) {
	env := evSetup(t)
	l := &evLog{t: t}
	defer l.write(env, "rec_exretry_c1.json")
	c, _, err := LoginCommander(env.addr, env.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Drain(500 * time.Millisecond)
	ids := evFleets(t, c, 7005, []uint32{26, 49, 52})
	r, _ := evOp(t, c, evBossRush, 1, 7005, 1, ids)
	l.check("EX reintento: cmd 1", "cmd1 arg1 7005", "result 0", fmt.Sprint(r.GetResult()), r.GetResult() == 0)
	for i := 0; i < 2; i++ {
		reply, _, err := c.Call(&protobuf.CS_40001{System: proto.Uint32(13), ShipIdList: []uint32{26, 49, 52}, Data: proto.Uint32(2079501)}, 100*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		res := reply.(*protobuf.SC_40002).GetResult()
		l.check(fmt.Sprintf("EX retry: CS_40001 2079501 time %d (without CS_40003 = defeat)", i+1), "CS_40001 sys13 data 2079501", "SC_40002 0", fmt.Sprint(res), res == 0)
	}
	// a normal series given up after one battle won
	ids = evFleets(t, c, 7003, []uint32{1, 3, 4})
	if r, _ := evOp(t, c, evBossRush, 1, 7003, 1, ids); r.GetResult() == 0 {
		res, end, _ := evBattle(t, c, 12, 2079301, []uint32{1, 3, 4}, 4, nil)
		l.check("abandon: battle 1 of 7003", "CS_40001/40003 2079301", "0/0", fmt.Sprintf("%d %d", res, end.GetResult()), res == 0 && end.GetResult() == 0)
		set, pushes := evOp(t, c, evBossRush, 2, 0, 0, nil)
		sc, has := Find[*protobuf.SC_40009](pushes)
		l.check("abandon: closing after 1 of 3", "CS_11202 51402 cmd 2", "result 0, SC_40009 with 1 battle, no rewards", fmt.Sprintf("result %d award %s SC_40009 %v (%d)", set.GetResult(), evDrops(set.GetAwardList()), has, len(sc.GetRe40004())), set.GetResult() == 0 && has && len(sc.GetRe40004()) == 1 && len(set.GetAwardList()) == 0)
	}
}
