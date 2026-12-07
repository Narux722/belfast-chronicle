package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetHandover: commander 1 clears 1-1 in Clearing Mode, retreats on
// Auto-Repeat (the record), then runs an Operational Handover of 2 permit
// sorties and claims it.
func TestFleetHandover(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	list := fleetBurstFind[*protobuf.SC_13001](t, burst)
	t.Logf("handover before: records %v tickets %v oil %d time_acc %d extra %d", list.GetChapterAutoRecordList(), list.GetChapterAutoTicketList(), list.GetOil(), list.GetTimeAcc(), list.GetExtraTimeMax())

	m, reply := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 1)
	if m == nil {
		rep.check("Clearing Mode 1-1 (cmdr 1)", "CS_13101 loop 1", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	m.clear(1, 6)
	ret := m.op(0, 0, 1, 0)
	rep.check("Record de Handover", "1-1 loop + retirada act 0 arg1 1", "auto_battle_time_update > 0", fmt.Sprintf("loop %d batallas %d jefe %v auto_time %d", m.info.GetLoopFlag(), m.battles, m.bossDown, ret.GetAutoBattleTimeUpdate()), ret.GetAutoBattleTimeUpdate() > 0)

	start, _ := fleetCall[*protobuf.SC_13013](t, c, &protobuf.CS_13012{Type: proto.Uint32(1), Id: proto.Uint32(101), Num: proto.Uint32(2), TicketNum: proto.Uint32(2)}, 0)
	rep.check("Iniciar Handover", "CS_13012 type 1 id 101 num 2 ticket 2", "result 0 y 2 salidas", fmt.Sprintf("result %d battles %v", start.GetResult(), start.GetChapterAutoBattleList()), start.GetResult() == 0 && len(start.GetChapterAutoBattleList()) == 2)
	if start.GetResult() != 0 {
		return
	}
	busy, _ := fleetCall[*protobuf.SC_13102](t, c, &protobuf.CS_13101{Id: proto.Uint32(101), Fleet: fleetMainFleet(1, fleet1)}, 0)
	rep.check("Salida durante Handover", "CS_13101 con Handover corriendo", "rechazo", fmt.Sprintf("result %d", busy.GetResult()), busy.GetResult() != 0)
	last := start.GetChapterAutoBattleList()[1].GetTime()
	wait := time.Until(time.Unix(int64(last), 0)) + time.Second
	t.Logf("waiting %v for the handover", wait)
	if wait > 0 && wait < 20*time.Second {
		time.Sleep(wait)
	}
	end, _ := fleetCall[*protobuf.SC_13015](t, c, &protobuf.CS_13014{Num: proto.Uint32(2)}, 0)
	items := 0
	for _, d := range end.GetDropList() {
		if d.GetType() == 2 {
			items += int(d.GetNumber())
		}
	}
	rep.check("Cobrar Handover (drops aumentados)", "CS_13014 num 2", "result 0, drops de 2 salidas con objetos x5, class_exp", fmt.Sprintf("result %d drops %s class_exp %d seconds %d", end.GetResult(), fleetDrops(end.GetDropList()), end.GetClassExp(), end.GetSeconds()), end.GetResult() == 0 && items > 10)
	again, _ := fleetCall[*protobuf.SC_13015](t, c, &protobuf.CS_13014{Num: proto.Uint32(0)}, 0)
	rep.check("Cobrar Handover dos veces", "CS_13014 sin Handover", "rechazo", fmt.Sprintf("result %d", again.GetResult()), again.GetResult() != 0)
	add, _ := fleetCall[*protobuf.SC_13017](t, c, &protobuf.CS_13016{TicketNum_1: proto.Uint32(1), TicketNum_3: proto.Uint32(0)}, 0)
	rep.check("Sumar tiempo de Handover", "CS_13016 ticket_num_1 1", "result 0", fmt.Sprintf("result %d", add.GetResult()), add.GetResult() == 0)
}

// TestFleetDaily: daily challenge (Escort 2003) win S, quick battle, the
// attempt limit.
func TestFleetDaily(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	if d, ok := Find[*protobuf.SC_13201](burst); ok {
		t.Logf("daily before: %v", d)
	}
	// Sunday: every challenge is open; pick by weekday
	stage := uint32(2003) // Escort Mission, lv 25, 3 a day (Mon/Thu/Sun)
	for _, candidate := range []uint32{2003, 3003, 4003} {
		begin, _ := fleetCall[*protobuf.SC_40002](t, c, &protobuf.CS_40001{System: proto.Uint32(2), ShipIdList: fleet1, Data: proto.Uint32(candidate)}, 0)
		if begin.GetResult() == 0 {
			stage = candidate
			break
		}
		t.Logf("daily %d begin -> %d", candidate, begin.GetResult())
	}
	stats := func() []*protobuf.STATISTICSINFO {
		var out []*protobuf.STATISTICSINFO
		for i, id := range fleet1 {
			out = append(out, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(uint32(1000 - i)), HpRest: proto.Uint32(10000)})
		}
		return out
	}
	begin, _ := fleetCall[*protobuf.SC_40002](t, c, &protobuf.CS_40001{System: proto.Uint32(2), ShipIdList: fleet1, Data: proto.Uint32(stage)}, 0)
	rep.check("Diaria: empezar", fmt.Sprintf("CS_40001 system 2 data %d", stage), "result 0", fmt.Sprintf("result %d", begin.GetResult()), begin.GetResult() == 0)
	fin, pushes := fleetCall[*protobuf.SC_40004](t, c, &protobuf.CS_40003{System: proto.Uint32(2), Data: proto.Uint32(stage), Key: proto.Uint32(begin.GetKey()), Score: proto.Uint32(4), Statistics: stats(), TotalTime: proto.Uint32(60)}, 300*time.Millisecond)
	rep.check("Diaria: ganar S", fmt.Sprintf("CS_40003 system 2 data %d score 4", stage), "result 0, drops y exp", fmt.Sprintf("result %d drops %s exp %d pushes %v", fin.GetResult(), fleetDrops(fin.GetDropInfo()), len(fin.GetShipExpList()), Names(pushes)), fin.GetResult() == 0 && len(fin.GetDropInfo()) > 0 && len(fin.GetShipExpList()) > 0)
	quick, _ := fleetCall[*protobuf.SC_40008](t, c, &protobuf.CS_40007{System: proto.Uint32(2), Id: proto.Uint32(stage), Cnt: proto.Uint32(2)}, 0)
	rep.check("Diaria: batalla rapida", fmt.Sprintf("CS_40007 id %d cnt 2", stage), "result 0 y 2 premios", fmt.Sprintf("result %d rewards %d", quick.GetResult(), len(quick.GetRewardList())), quick.GetResult() == 0 && len(quick.GetRewardList()) == 2)
	over, _ := fleetCall[*protobuf.SC_40008](t, c, &protobuf.CS_40007{System: proto.Uint32(2), Id: proto.Uint32(stage), Cnt: proto.Uint32(1)}, 0)
	rep.check("Diaria: pasar el limite", fmt.Sprintf("CS_40007 id %d 4.o intento", stage), "rechazo (3 por dia)", fmt.Sprintf("result %d", over.GetResult()), over.GetResult() != 0)
	beginOver, _ := fleetCall[*protobuf.SC_40002](t, c, &protobuf.CS_40001{System: proto.Uint32(2), ShipIdList: fleet1, Data: proto.Uint32(stage)}, 0)
	rep.check("Diaria: empezar sin intentos", fmt.Sprintf("CS_40001 data %d", stage), "rechazo", fmt.Sprintf("result %d", beginOver.GetResult()), beginOver.GetResult() != 0)
}

// TestFleetExercise: exercise against a bot rival, full battle.
func TestFleetExercise(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	fleet1 := fleetGroups(burst)[1].GetShipList()
	season, _ := fleetCall[*protobuf.SC_18002](t, c, &protobuf.CS_18001{Type: proto.Uint32(0)}, 0)
	var rivals []string
	for _, r := range season.GetTargetList() {
		rivals = append(rivals, fmt.Sprintf("%d %q lv%d score %d v%d m%d", r.GetId(), r.GetName(), r.GetLevel(), r.GetScore(), len(r.GetVanguardShipList()), len(r.GetMainShipList())))
	}
	rep.check("Ejercicios: temporada", "CS_18001", "rivales con flota", fmt.Sprintf("score %d rank %d intentos %d rivales %v vanguard %v main %v", season.GetScore(), season.GetRank(), season.GetFightCount(), rivals, season.GetVanguardShipIdList(), season.GetMainShipIdList()), len(season.GetTargetList()) > 0)
	if len(season.GetTargetList()) == 0 {
		return
	}
	// defense fleet
	van, main := fleet1[:min(3, len(fleet1))], fleet1[min(3, len(fleet1)):]
	ef, _ := fleetCall[*protobuf.SC_18009](t, c, &protobuf.CS_18008{VanguardShipIdList: van, MainShipIdList: main}, 0)
	rep.check("Ejercicios: flota de defensa", fmt.Sprintf("CS_18008 %v / %v", van, main), "result 0", fmt.Sprintf("result %d", ef.GetResult()), ef.GetResult() == 0)
	rival := season.GetTargetList()[0]
	info, _ := fleetCall[*protobuf.SC_18105](t, c, &protobuf.CS_18104{Id: proto.Uint32(rival.GetId())}, 0)
	rep.check("Ejercicios: info del rival bot", fmt.Sprintf("CS_18104 %d", rival.GetId()), "naves del rival", fmt.Sprintf("id %d v%d m%d", info.GetInfo().GetId(), len(info.GetInfo().GetVanguardShipList()), len(info.GetInfo().GetMainShipList())), len(info.GetInfo().GetVanguardShipList())+len(info.GetInfo().GetMainShipList()) > 0)
	begin, _ := fleetCall[*protobuf.SC_40002](t, c, &protobuf.CS_40001{System: proto.Uint32(3), ShipIdList: fleet1, Data: proto.Uint32(rival.GetId())}, 0)
	rep.check("Ejercicios: empezar contra bot", fmt.Sprintf("CS_40001 system 3 data %d", rival.GetId()), "result 0", fmt.Sprintf("result %d", begin.GetResult()), begin.GetResult() == 0)
	var stats []*protobuf.STATISTICSINFO
	for i, id := range fleet1 {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(uint32(1000 - i)), HpRest: proto.Uint32(10000)})
	}
	fin, pushes := fleetCall[*protobuf.SC_40004](t, c, &protobuf.CS_40003{System: proto.Uint32(3), Data: proto.Uint32(rival.GetId()), Key: proto.Uint32(begin.GetKey()), Score: proto.Uint32(4), Statistics: stats, TotalTime: proto.Uint32(60)}, 400*time.Millisecond)
	upd, ok := Find[*protobuf.SC_18005](pushes)
	rep.check("Ejercicios: ganar contra bot", "CS_40003 system 3 score 4", "result 0, merito, exp, SC_18005 con score nuevo", fmt.Sprintf("result %d drops %s exp %d SC_18005 %v score %d", fin.GetResult(), fleetDrops(fin.GetDropInfo()), len(fin.GetShipExpList()), ok, upd.GetScore()), fin.GetResult() == 0 && ok && upd.GetScore() > season.GetScore())
	rr, _ := fleetCall[*protobuf.SC_18004](t, c, &protobuf.CS_18003{Type: proto.Uint32(0)}, 0)
	rep.check("Ejercicios: cambiar rivales", "CS_18003", "result 0 y rivales", fmt.Sprintf("result %d rivales %d", rr.GetResult(), len(rr.GetTargetList())), rr.GetResult() == 0)
	rank, _ := fleetCall[*protobuf.SC_18007](t, c, &protobuf.CS_18006{Type: proto.Uint32(0)}, 0)
	rep.check("Ejercicios: ranking", "CS_18006", "lista", fmt.Sprintf("%d filas", len(rank.GetArenaRankLsit())), true)
}
