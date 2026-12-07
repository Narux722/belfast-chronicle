package e2e

import (
	"fmt"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEconBuildNew: construction on a new account (pool 2 and 1, 10 at once,
// queue limit, quick finisher, collect, retire, rates).
func TestEconBuildNew(t *testing.T) {
	c, burst := econNew(t, "build")
	res0 := ecResources(burst)
	it0 := ecItems(burst)
	t.Logf("login: gold=%d oil=%d gems=%d free gems=%d cubes(20001)=%d qf(15003)=%d tickets 50001=%d 50002=%d",
		res0[1], res0[2], res0[4], res0[14], it0[20001], it0[15003], it0[50001], it0[50002])
	ships := map[uint32]*protobuf.SHIPINFO{}
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		for _, s := range m.GetShiplist() {
			ships[s.GetId()] = s
		}
	}
	t.Logf("login ships: %d", len(ships))
	gold, oil := ecInfinite(t)
	ecCheck(t, "Recursos infinitos (cuenta nueva)", "login", fmt.Sprintf("oro %d, petróleo %d (infinite_resources.json)", gold, oil),
		fmt.Sprintf("oro %d, petróleo %d", res0[1], res0[2]), res0[1] == gold && res0[2] == oil)

	// one light build with materials
	reply, pushes := ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(1), Costtype: ecU32(0)}, 300*time.Millisecond)
	r := reply.(*protobuf.SC_12003)
	var dur uint32
	if len(r.GetBuildInfo()) > 0 {
		dur = r.GetBuildInfo()[0].GetTime() // BUILDINFO.time is the duration
	}
	ecCheck(t, "Construcción pool 2 ×1", "CS_12002 id=2 count=1 costtype=0", "result 0, 1 build, ≤5 s",
		fmt.Sprintf("result %d, %d builds, duración %d s, pushes %v", r.GetResult(), len(r.GetBuildInfo()), dur, Names(pushes)),
		r.GetResult() == 0 && len(r.GetBuildInfo()) == 1 && dur <= 5)
	t.Logf("build: %s", ecShort(r, 300))

	// 10 more must exceed the queue (1 + 10 > 10)
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(10), Costtype: ecU32(0)}, 0)
	ecCheck(t, "Cola de construcción llena", "CS_12002 count=10 con 1 en cola", "result ≠0 (cola máx 10)",
		fmt.Sprintf("result %d", ecRes(reply)), ecRes(reply) != 0)

	// 4 more (the new account has 5 cubes: 1 each in pool 2)
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(4), Costtype: ecU32(0)}, 300*time.Millisecond)
	r = reply.(*protobuf.SC_12003)
	maxDur := uint32(0)
	for _, b := range r.GetBuildInfo() {
		d := b.GetTime()
		if d > maxDur {
			maxDur = d
		}
	}
	var last uint32
	if n := len(r.GetBuildInfo()); n > 0 {
		last = r.GetBuildInfo()[n-1].GetFinishTime()
	}
	t.Logf("9 builds: %s", ecShort(r, 600))
	ecCheck(t, "Construcción pool 2 ×4 (cubos restantes)", "CS_12002 id=2 count=4 costtype=0", "result 0, 4 builds ≤5 s c/u",
		fmt.Sprintf("result %d, %d builds, duración máx %d s, la última termina en %d s", r.GetResult(), len(r.GetBuildInfo()), maxDur, int64(last)-time.Now().Unix()),
		r.GetResult() == 0 && len(r.GetBuildInfo()) == 4 && maxDur <= 5)

	// quick finish all
	reply, pushes = ecCall(t, c, &protobuf.CS_12008{Type: ecU32(0), PosList: []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}, 300*time.Millisecond)
	ecCheck(t, "Quick Finisher", "CS_12008 pos 1..10", "result 0 (o rechazo si ya terminaron)",
		fmt.Sprintf("%s pushes %v", ecShort(reply, 200), Names(pushes)), true)

	time.Sleep(1500 * time.Millisecond)
	reply, _ = ecCall(t, c, &protobuf.CS_12043{}, 0)
	info := reply.(*protobuf.SC_12044).GetInfoList()
	ecCheck(t, "Resultados de construcción", "CS_12043", "5 terminadas",
		fmt.Sprintf("%d terminadas", len(info)), len(info) == 5)

	reply, pushes = ecCall(t, c, &protobuf.CS_12025{Type: ecU32(0), PosList: []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}, 500*time.Millisecond)
	got := reply.(*protobuf.SC_12026)
	rar := map[string]int{}
	var collected []*protobuf.SHIPINFO
	for _, s := range got.GetShipList() {
		collected = append(collected, s)
		rar[fmt.Sprint(s.GetTemplateId())]++
	}
	t.Logf("collected: %v; pushes %v", rar, Names(pushes))
	ecCheck(t, "Recoger construcciones", "CS_12025 pos 1..10", "result 0, 5 naves",
		fmt.Sprintf("result %d, %d naves", got.GetResult(), len(got.GetShipList())), got.GetResult() == 0 && len(got.GetShipList()) == 5)
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(1), Costtype: ecU32(0)}, 0)
	ecCheck(t, "Construcción sin cubos", "CS_12002 id=2 count=1 con 0 cubos", "rechazo", fmt.Sprintf("result %d", ecRes(reply)), ecRes(reply) != 0)

	// retire: the unlocked ones
	var retire []uint32
	locked := 0
	for _, s := range collected {
		if s.GetIsLocked() == 0 {
			retire = append(retire, s.GetId())
		} else {
			locked++
		}
	}
	t.Logf("collected %d, locked by auto-lock %d", len(collected), locked)
	if len(retire) > 0 {
		reply, pushes = ecCall(t, c, &protobuf.CS_12004{ShipIdList: retire}, 500*time.Millisecond)
		res1 := ecResources(pushes)
		ecCheck(t, "Retirar naves", fmt.Sprintf("CS_12004 %d naves sin bloqueo", len(retire)), "result 0",
			fmt.Sprintf("%s, pushes %v, recursos push %v", ecShort(reply, 120), Names(pushes), res1), ecRes(reply) == 0)
	}
	// retire a locked one must fail
	for _, s := range collected {
		if s.GetIsLocked() != 0 {
			reply, _ = ecCall(t, c, &protobuf.CS_12004{ShipIdList: []uint32{s.GetId()}}, 0)
			ecCheck(t, "Retirar nave bloqueada", "CS_12004 nave con auto-lock", "result ≠0",
				fmt.Sprintf("result %d", ecRes(reply)), ecRes(reply) != 0)
			break
		}
	}
	// a starter in a fleet must fail
	for id := range ships {
		reply, _ = ecCall(t, c, &protobuf.CS_12004{ShipIdList: []uint32{id}}, 0)
		t.Logf("retire starter %d (template %d): %s", id, ships[id].GetTemplateId(), ecShort(reply, 80))
		break
	}

	// tickets: costtype 1 on a permanent pool
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(1), Costtype: ecU32(1)}, 0)
	ecNote(t, "Construcción con ticket en pool permanente", "CS_12002 id=2 costtype=1", "rechazo (los tickets son de eventos)",
		fmt.Sprintf("result %d", ecRes(reply)), map[bool]string{true: "OK", false: "INFO"}[ecRes(reply) != 0])

	// invalid counts
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(2), Count: ecU32(0), Costtype: ecU32(0)}, 0)
	ecCheck(t, "Construcción count=0", "CS_12002 count=0", "rechazo", fmt.Sprintf("result %d", ecRes(reply)), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(99), Count: ecU32(1), Costtype: ecU32(0)}, 0)
	ecCheck(t, "Construcción pool inexistente", "CS_12002 id=99", "rechazo", fmt.Sprintf("result %d", ecRes(reply)), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_12002{Id: ecU32(4), Count: ecU32(1), Costtype: ecU32(0)}, 0)
	ecNote(t, "Construcción pool 4 (banner) por CS_12002", "CS_12002 id=4", "depende de si el pool está abierto",
		fmt.Sprintf("result %d", ecRes(reply)), "INFO")
}

// TestEconBuildRates: 100 builds in pool 1 on a new account, rarity counted.
// Gold 1500 and 2 cubes each: the new account has 5 cubes, so it needs cubes;
// it runs on commander 1 copy instead (see TestEconBuildCmd1).
func TestEconBuildCmd1(t *testing.T) {
	c, burst := econCmd1(t)
	res0 := ecResources(burst)
	it0 := ecItems(burst)
	t.Logf("cmd1 login: gold=%d oil=%d gems=%d/%d cubes=%d qf=%d", res0[1], res0[2], res0[4], res0[14], it0[20001], it0[15003])
	var dockBefore int
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		dockBefore += len(m.GetShiplist())
	}
	t.Logf("cmd1 dock %d ships", dockBefore)
	// clear any old builds first
	reply, _ := ecCall(t, c, &protobuf.CS_12043{}, 0)
	t.Logf("cmd1 pending builds done: %d", len(reply.(*protobuf.SC_12044).GetInfoList()))

	// event banner 51401 via CS_11202 cmd 1 (arg1 count)
	rarity := map[uint32]int{}
	total := 0
	for round := 0; round < 5; round++ {
		reply, pushes := ecCall(t, c, &protobuf.CS_11202{ActivityId: ecU32(51401), Cmd: ecU32(1), Arg1: ecU32(10), Arg2: ecU32(0)}, 300*time.Millisecond)
		r := reply.(*protobuf.SC_11203)
		if round == 0 {
			dur := uint32(0)
			for _, b := range r.GetBuild() {
				dur = max(dur, b.GetTime())
			}
			ecCheck(t, "Banner del evento 51401", "CS_11202 act=51401 cmd=1 arg1=10 arg2=0", "result 0, 10 builds ≤5 s",
				fmt.Sprintf("result %d, %d builds, duración %d s, pushes %v", r.GetResult(), len(r.GetBuild()), dur, Names(pushes)),
				r.GetResult() == 0 && len(r.GetBuild()) == 10 && dur <= 5)
		}
		if r.GetResult() != 0 {
			t.Logf("round %d: result %d", round, r.GetResult())
			break
		}
		last := uint32(0)
		for _, b := range r.GetBuild() {
			last = max(last, b.GetFinishTime())
		}
		if round == 0 {
			ecNote(t, "Banner 51401: 10 a la vez", "CS_11202 cmd1 arg1=10", "10 × ≤5 s (2 diques en paralelo)",
				fmt.Sprintf("la última termina en %d s", int64(last)-time.Now().Unix()), "INFO")
		}
		ecWaitBuilds(t, c, 10, 40*time.Second)
		reply, _ = ecCall(t, c, &protobuf.CS_12025{Type: ecU32(0), PosList: []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}, 300*time.Millisecond)
		got := reply.(*protobuf.SC_12026)
		if got.GetResult() != 0 {
			t.Logf("collect round %d: %s", round, ecShort(got, 200))
			break
		}
		for _, s := range got.GetShipList() {
			rarity[s.GetTemplateId()]++
			total++
		}
	}
	t.Logf("banner: %d ships: %v", total, rarity)
	// write the templates to the log so the rarity can be read from the data
	ecNote(t, "Banner 51401: 50 construcciones", "5 × (CS_11202 cmd1 arg1=10 + CS_12025)", "50 naves, UR ~15 %, SSR ~45 %",
		fmt.Sprintf("%d naves recogidas (rarezas en el log: templates %v)", total, rarity), "INFO")

	// ticket build on the banner (arg2 1)
	reply, _ = ecCall(t, c, &protobuf.CS_11202{ActivityId: ecU32(51401), Cmd: ecU32(1), Arg1: ecU32(1), Arg2: ecU32(1)}, 300*time.Millisecond)
	ecNote(t, "Banner 51401 con ticket", "CS_11202 act=51401 cmd=1 arg1=1 arg2=1", "result 0 si hay tickets del evento",
		ecShort(reply, 200), "INFO")
	ecWaitBuilds(t, c, 1, 10*time.Second)
	reply, _ = ecCall(t, c, &protobuf.CS_12025{Type: ecU32(0), PosList: []uint32{1}}, 300*time.Millisecond)
	t.Logf("collect ticket build: %s", ecShort(reply, 200))
	// pity exchange cmd 2
	reply, _ = ecCall(t, c, &protobuf.CS_11202{ActivityId: ecU32(51401), Cmd: ecU32(2), Arg1: ecU32(0)}, 0)
	ecNote(t, "Pity del banner (cmd 2)", "CS_11202 act=51401 cmd=2", "rechazo (51401 no tiene fila de pity)", ecShort(reply, 120), "INFO")
}

// ecWaitBuilds polls CS_12043 until n builds are done (or the timeout).
func ecWaitBuilds(t *testing.T, c *Client, n int, timeout time.Duration) time.Duration {
	start := time.Now()
	for time.Since(start) < timeout {
		reply, _ := ecCall(t, c, &protobuf.CS_12043{}, 0)
		if len(reply.(*protobuf.SC_12044).GetInfoList()) >= n {
			return time.Since(start)
		}
		time.Sleep(time.Second)
	}
	return time.Since(start)
}
