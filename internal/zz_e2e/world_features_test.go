package e2e

// Operation Siren QA (2026-11-29): the world's systems one by one, on
// commander 1's world as TestWorldSiren2Play leaves it. Scratch QA code:
// delete with the rest of zz_e2e.

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// wsShipHP lists the deployed ships' hp_rant and buffs from a WORLDINFO.
func wsShipHP(w *protobuf.WORLDINFO) map[uint32]string {
	out := map[uint32]string{}
	for _, g := range w.GetGroupList() {
		for _, s := range g.GetShipList() {
			var buffs []string
			for _, b := range s.GetBuffList() {
				buffs = append(buffs, fmt.Sprintf("%d x%d", b.GetId(), b.GetStack()))
			}
			out[s.GetId()] = fmt.Sprintf("%d%v", s.GetHpRant(), buffs)
		}
	}
	return out
}

func wsItem(w *protobuf.WORLDINFO, id uint32) uint32 {
	for _, it := range w.GetItemList() {
		if it.GetId() == id {
			return it.GetCount()
		}
	}
	return 0
}

func wsGroups(w *protobuf.WORLDINFO) string {
	s := ""
	for _, g := range w.GetGroupList() {
		s += fmt.Sprintf("[g%d @%d,%d dmg%d kills%d bullet%d ships%d] ", g.GetId(), g.GetPos().GetRow(), g.GetPos().GetColumn(), g.GetDamageLevel(), g.GetKillCount(), g.GetBullet(), len(g.GetShipList()))
	}
	return s
}

func TestWorldSiren3Features(t *testing.T) {
	addr, dbPath, out := wsEnv(t)
	c, burst, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	vouchers := uint32(0)
	if p, ok := Find[*protobuf.SC_11003](burst); ok {
		for _, r := range p.GetResourceList() {
			if r.GetType() == 3002 {
				vouchers = r.GetNum()
			}
		}
	}
	b := newWSBot(t, c, out)
	call := func(req proto.Message) (proto.Message, []proto.Message) {
		reply, pushes, err := c.Call(req, 200*time.Millisecond)
		if err != nil {
			t.Fatalf("%s: %v", Name(req), err)
		}
		b.applyPushes(pushes)
		return reply, pushes
	}
	state := func() *protobuf.SC_33001 {
		st, err := b.fullState()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := state()
	w := st.GetWorld()
	if w.GetMapId() == 0 {
		t.Skip("not activated")
	}
	b.setWorld(w)
	if err := b.loadMap(); err != nil {
		t.Fatal(err)
	}
	b.logf("start: map %d progress %d AP %d+%d items %v groups %s", w.GetMapId(), st.GetCountInfo().GetTaskProgress(), w.GetActionPower(), w.GetActionPowerExtra(), w.GetItemList(), wsGroups(w))
	hp := wsShipHP(w)
	b.logf("ship hp: %v", hp)
	fought := 0
	for _, id := range b.fleetShips[1] {
		if hp[id] != "10000[]" {
			fought++
		}
	}
	wsCheck(b, "Ship HP persists after battles (hp_rest 8000 sent)", "CS_40003 hp_rest 8000", "ships of the fleet that fought at 8000", fmt.Sprintf("%d of %d ships of fleet 1 with hp != 10000: %v", fought, len(b.fleetShips[1]), hp), fought > 0)

	// -- stamina: the oil exchanges of the week
	ap0 := w.GetActionPower() + w.GetActionPowerExtra()
	okN := 0
	for i := 0; i < 6; i++ {
		reply, _ := call(&protobuf.CS_33108{Type: proto.Uint32(1)})
		r, _ := Result(reply)
		if r == 0 {
			okN++
		}
		b.logf("CS_33108 exchange %d -> %s", i+1, wsResult(reply))
	}
	st = state()
	w = st.GetWorld()
	ap1 := w.GetActionPower() + w.GetActionPowerExtra()
	wsCheck(b, "Oil exchange for action points (CS_33108)", "type 1 x6", "5 accepted (+100+100+200+200+400 = +1000 AP), the 6th refused", fmt.Sprintf("%d accepted, AP %d -> %d (power %d extra %d), fetch_count %d", okN, ap0, ap1, w.GetActionPower(), w.GetActionPowerExtra(), w.GetActionPowerFetchCount()), okN == 5 && ap1 >= ap0+1000-5)

	// -- the voucher shop outside the ports (shop_template genre world)
	// 100000 costs oil; 100001 and 100003 Supply Shop Vouchers (resource 3002)
	for _, goods := range []struct{ id, vouchers uint32 }{{100000, 0}, {100001, 100}, {100003, 80}} {
		reply, _ := call(&protobuf.CS_16001{Id: proto.Uint32(goods.id), Number: proto.Uint32(1)})
		r, _ := Result(reply)
		want, ok := "result 0", r == 0
		if vouchers < goods.vouchers {
			want, ok = fmt.Sprintf("refusal (%d vouchers, it costs %d)", vouchers, goods.vouchers), r != 0
		}
		wsCheck(b, fmt.Sprintf("Siren shop (shop_template %d, genre world)", goods.id), "CS_16001 number 1", want, wsResult(reply), ok)
	}

	// -- the orders: vision, submarine (no submarine fleet), maintenance later
	// (a map's instruction_available locks some: NY City has no detection)
	visionOpen := wsOrderAvailable(b.templateID, 1)
	// its cost goes down with the time since the last one, to nothing after 30
	// minutes (World.CalcCDTimeCost, world_instruction_detect)
	last := uint32(0)
	for _, cd := range st.GetWorld().GetCdList() {
		if cd.GetId() == wsOpVision {
			last = cd.GetTime()
		}
	}
	visionCost := uint32(10 * max(1800-max(time.Now().Unix()-int64(last), 0), 0) / 1800)
	reply, _ := call(&protobuf.CS_33103{Act: proto.Uint32(wsOpVision), GroupId: proto.Uint32(b.active)})
	r, _ := Result(reply)
	st = state()
	ap2 := st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	if visionOpen {
		wsCheck(b, "Detection order (OpReqVision 21)", "act 21", fmt.Sprintf("result 0, -%d AP, cd", visionCost), fmt.Sprintf("%s AP %d -> %d cd %v", wsResult(reply), ap1, ap2, st.GetWorld().GetCdList()), r == 0 && ap2 == ap1-visionCost)
	} else {
		wsCheck(b, fmt.Sprintf("Detection order where the map locks it (template %d)", b.templateID), "act 21", "refusal, no AP", fmt.Sprintf("%s AP %d -> %d", wsResult(reply), ap1, ap2), r != 0 && ap2 == ap1)
	}
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpSub), GroupId: proto.Uint32(b.active)})
	r, _ = Result(reply)
	wsCheck(b, "Submarine support without a submarine fleet (OpReqSub 9)", "act 9", "result != 0", wsResult(reply), r != 0)
	for _, tc := range []struct {
		name string
		act  uint32
		arg  uint32
	}{{"Skip battle (GM, 99)", wsOpSkipBattle, 0}, {"Leave map no reset (26)", wsOpJumpOut, 0}, {"Retreat without an enemy (14)", wsOpRetreat, 0}, {"Cat rescue without a search (28)", wsOpCatSalvage, 0}, {"Unknown op (77)", 77, 0}} {
		reply, _ := call(&protobuf.CS_33103{Act: proto.Uint32(tc.act), GroupId: proto.Uint32(b.active), ActArg_1: proto.Uint32(tc.arg)})
		r, _ := Result(reply)
		wsCheck(b, tc.name, fmt.Sprintf("act %d", tc.act), "result != 0", wsResult(reply), r != 0)
	}
	// entering a port: only on a map that has one (CS_33401 answers its port);
	// a temporary one is the travelling merchant's shop, with no cell to enter
	portReply, _ := call(&protobuf.CS_33401{MapId: proto.Uint32(b.mapID)})
	var ports map[string]struct {
		Camp uint32 `json:"port_camp"`
	}
	if err := ReadData("ShareCfg/world_port_data.json", &ports); err != nil {
		t.Fatal(err)
	}
	hasPort := ports[fmt.Sprint(portReply.(*protobuf.SC_33402).GetPort().GetPortId())].Camp != 0
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpEnterPort), GroupId: proto.Uint32(b.active)})
	r, _ = Result(reply)
	if hasPort {
		wsCheck(b, fmt.Sprintf("Enter the port of map %d (27)", b.mapID), "act 27", "result 0", wsResult(reply), r == 0)
	} else {
		wsCheck(b, fmt.Sprintf("Enter port on map %d, without a port (27)", b.mapID), "act 27", "result != 0", wsResult(reply), r != 0)
	}
	// a battle against an enemy the fleet isn't on
	reply, _ = call(&protobuf.CS_40001{System: proto.Uint32(wsSystemWorld), ShipIdList: b.fleetShips[b.active], Data: proto.Uint32(292000)})
	r, _ = Result(reply)
	wsCheck(b, "Battle without standing on the enemy", "CS_40001 system 51 data 292000", "result != 0", wsResult(reply), r != 0)

	// -- securing the zone the fleets are on (OpReqPressingMap)
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpPressing), GroupId: proto.Uint32(b.active), ActArg_1: proto.Uint32(b.mapID)})
	r, _ = Result(reply)
	op := reply.(*protobuf.SC_33104)
	st = state()
	wsCheck(b, fmt.Sprintf("Secure zone %d (OpReqPressingMap 25)", b.mapID), "act 25 arg1 map", "result 0 if no infection is left; clean_chapter += map", fmt.Sprintf("%s drops %s clean %v", wsResult(reply), wsDrops(op.GetDropList()), st.GetCleanChapter()), r == 0)

	// -- transport to zone 21 (enter_cost the first time only)
	visited := false
	for _, m := range st.GetWorld().GetChapterList() {
		if m.GetRandomId() == 21 {
			visited = true
		}
	}
	before := st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	cell, _ := wsTransportPos(wsFirstTemplate(21), b.entrance, 21)
	r1, err := b.op(wsOpTransport, b.active, 21, 21, cell)
	if err != nil {
		t.Fatal(err)
	}
	st = state()
	after := st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	cost := uint32(20)
	label := "Transport to a new zone (NA Ocean SW A, enter_cost 20)"
	if visited {
		cost, label = 0, "Transport to a zone visited before (NA Ocean SW A, no enter_cost)"
	}
	wsCheck(b, label, "act 13 arg1 21 arg2 21", fmt.Sprintf("result 0, -%d AP, map 21", cost), fmt.Sprintf("result %d AP %d -> %d reply AP %d+%d map %d", r1.GetResult(), before, after, r1.GetActionPower(), r1.GetActionPowerExtra(), st.GetWorld().GetMapId()), r1.GetResult() == 0 && after == before-cost && st.GetWorld().GetMapId() == 21)
	b.logf("map 21: %s", b.describeMap())

	// -- a lost battle, the retreat, a sunk ship
	var enemyCell wsCell
	var enemy *protobuf.WORLDITEMINFO
	for _, cell := range b.sortedCells() {
		for _, it := range b.cells[cell] {
			if wsEnemy(it.GetItemType()) && wsAlive(it) && enemy == nil {
				enemyCell, enemy = cell, it
			}
		}
	}
	if enemy == nil {
		b.problem("no enemy on map 21")
	} else {
		mv, err := b.op(wsOpMove, b.active, enemyCell[0], enemyCell[1])
		if err != nil {
			t.Fatal(err)
		}
		if mv.GetResult() == 0 && len(mv.GetMovePath()) > 0 {
			end := mv.GetMovePath()[len(mv.GetMovePath())-1]
			b.fleets[b.active] = wsCell{end.GetRow(), end.GetColumn()}
		}
		b.logf("move to enemy %d at %v: result %d now %v", enemy.GetItemId(), enemyCell, mv.GetResult(), b.fleets[b.active])
		if b.round%2 == 0 {
			b.round++
		}
		if _, err := b.op(wsOpRound, b.active, 0, 0); err != nil {
			t.Fatal(err)
		}
		b.round++
		finish, pushes, err := b.battle(enemy, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		st = state()
		var enemyAfter string
		for _, it := range b.cells[enemyCell] {
			if wsEnemy(it.GetItemType()) {
				enemyAfter = fmt.Sprintf("%d f%d d%d", it.GetItemId(), it.GetItemFlag(), it.GetItemData())
			}
		}
		wsCheck(b, "Lost battle (score 0, hp_rest 0)", "CS_40001/40003 score 0", "result 0; fleet damage_level +1; sunk ships at 1000 with the broken buff; the enemy stays", fmt.Sprintf("%s exp %d drops %s; pushes %v; enemy %s; groups %s; hp %v", wsResult(finish), finish.GetPlayerExp(), wsDrops(finish.GetDropInfo()), Names(pushes), enemyAfter, wsGroups(st.GetWorld()), wsShipHP(st.GetWorld())), finish != nil && finish.GetResult() == 0)
		ret, err := b.op(wsOpRetreat, b.active, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var path string
		for _, a := range ret.GetAiActList() {
			path = fmt.Sprintf("%v", a.GetMovePath())
		}
		wsCheck(b, "Retreat after losing (OpReqRetreat 14)", "act 14", "result 0, the fleet leaves the enemy's cell", fmt.Sprintf("result %d path %s", ret.GetResult(), path), ret.GetResult() == 0)
	}

	// -- NY City's port (map 1)
	cell, _ = wsTransportPos(wsFirstTemplate(1), b.entrance, 1)
	r1, err = b.op(wsOpTransport, b.active, 1, 1, cell)
	if err != nil {
		t.Fatal(err)
	}
	wsCheck(b, "Transport to NY City (port)", "act 13 arg1 1 arg2 1", "result 0", fmt.Sprintf("result %d map %d", r1.GetResult(), b.mapID), r1.GetResult() == 0)
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpEnterPort), GroupId: proto.Uint32(b.active)})
	r, _ = Result(reply)
	wsCheck(b, "Enter the port (OpReqEnterPort 27)", "act 27", "result 0", wsResult(reply), r == 0)
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpTask), GroupId: proto.Uint32(b.active)})
	r, _ = Result(reply)
	wsCheck(b, "Port arrival tasks (OpReqTask 18)", "act 18", "result 0", wsResult(reply), r == 0)
	reply, _ = call(&protobuf.CS_33401{MapId: proto.Uint32(1)})
	port := reply.(*protobuf.SC_33402).GetPort()
	wsCheck(b, "NY City port (CS_33401)", "map_id 1", "port_id != 0, goods and tasks", fmt.Sprintf("port %d goods %v tasks %v next %s", port.GetPortId(), port.GetGoodsList(), port.GetTaskList(), time.Unix(int64(port.GetNextRefreshTime()), 0).Format(time.DateTime)), port.GetPortId() != 0 && len(port.GetGoodsList()) > 0)
	reply, _ = call(&protobuf.CS_33401{MapId: proto.Uint32(21)})
	wsCheck(b, "Port asking for another map (CS_33401 map 21)", "map_id 21", "port_id 0", fmt.Sprintf("port %d", reply.(*protobuf.SC_33402).GetPort().GetPortId()), reply.(*protobuf.SC_33402).GetPort().GetPortId() == 0)

	st = state()
	coins0 := wsItem(st.GetWorld(), 100)
	if len(port.GetGoodsList()) > 0 {
		g := port.GetGoodsList()[0]
		reply, _ = call(&protobuf.CS_33403{ShopId: proto.Uint32(g.GetGoodsId()), ShopType: proto.Uint32(1), Count: proto.Uint32(1)})
		buy := reply.(*protobuf.SC_33404)
		st = state()
		wsCheck(b, fmt.Sprintf("Purchase in the port (goods %d)", g.GetGoodsId()), "CS_33403 type 1 count 1", "result 0, drop, it charges", fmt.Sprintf("%s drop %s coins %d -> %d", wsResult(buy), wsDrops(buy.GetDropList()), coins0, wsItem(st.GetWorld(), 100)), buy.GetResult() == 0)
		reply, _ = call(&protobuf.CS_33403{ShopId: proto.Uint32(g.GetGoodsId()), ShopType: proto.Uint32(1), Count: proto.Uint32(g.GetCount() + 1)})
		r, _ = Result(reply)
		wsCheck(b, "Purchase in the port above the stock", fmt.Sprintf("count %d", g.GetCount()+1), "result != 0", wsResult(reply), r != 0)
		reply, _ = call(&protobuf.CS_33401{MapId: proto.Uint32(1)})
		b.logf("port after buy: goods %v", reply.(*protobuf.SC_33402).GetPort().GetGoodsList())
	}
	reply, _ = call(&protobuf.CS_33403{ShopId: proto.Uint32(1), ShopType: proto.Uint32(2), Count: proto.Uint32(1)})
	b.logf("CHECK [INFO] New port shop (world_newshop_data, type 2) id 1 | got %s (it uses the new shop only after a reset)", wsResult(reply))

	// port tasks
	if len(port.GetTaskList()) > 0 {
		id := port.GetTaskList()[0]
		reply, pushes := call(&protobuf.CS_33205{TaskId: proto.Uint32(id)})
		trig := reply.(*protobuf.SC_33206)
		wsCheck(b, fmt.Sprintf("Accept port task %d (CS_33205)", id), "taskId", "result 0, task", fmt.Sprintf("%s task %v pushes %v", wsResult(trig), trig.GetTask(), Names(pushes)), trig.GetResult() == 0)
		reply, _ = call(&protobuf.CS_33205{TaskId: proto.Uint32(id)})
		r, _ = Result(reply)
		wsCheck(b, "Accept the same task again", "", "result != 0", wsResult(reply), r != 0)
		reply, _ = call(&protobuf.CS_33207{TaskId: proto.Uint32(id)})
		r, _ = Result(reply)
		wsCheck(b, "Deliver an incomplete task", fmt.Sprintf("CS_33207 %d", id), "result != 0", wsResult(reply), r != 0)
	} else {
		b.logf("CHECK [INFO] the port offers no tasks")
	}

	// repair at the port: the damaged and sunk ships
	st = state()
	var damaged []uint32
	for id, s := range wsShipHP(st.GetWorld()) {
		if s != "10000[]" {
			damaged = append(damaged, id)
		}
	}
	coins1 := wsItem(st.GetWorld(), 100)
	if len(damaged) > 0 {
		reply, _ = call(&protobuf.CS_33407{ShipList: damaged})
		r, _ = Result(reply)
		st2 := state()
		wsCheck(b, "Repair in the port (CS_33407)", fmt.Sprintf("%d ships", len(damaged)), "result 0, hp 10000, charges coins", fmt.Sprintf("%s coins %d -> %d hp %v", wsResult(reply), coins1, wsItem(st2.GetWorld(), 100), wsShipHP(st2.GetWorld())), r == 0)
	}
	reply, _ = call(&protobuf.CS_33407{ShipList: []uint32{4000000000}})
	r, _ = Result(reply)
	wsCheck(b, "Repair of an undeployed ship", "", "result != 0", wsResult(reply), r != 0)

	// world items
	st = state()
	ship := b.fleetShips[b.active][0]
	if n := wsItem(st.GetWorld(), 201); n > 0 {
		reply, _ = call(&protobuf.CS_33301{Id: proto.Uint32(201), Count: proto.Uint32(1), Arg: []uint32{ship}})
		r, _ = Result(reply)
		st2 := state()
		wsCheck(b, "Use an Emergency Repair Pack (201) on a ship", "CS_33301 id 201 count 1", "result 0, item -1", fmt.Sprintf("%s count %d -> %d", wsResult(reply), n, wsItem(st2.GetWorld(), 201)), r == 0 && wsItem(st2.GetWorld(), 201) == n-1)
		reply, _ = call(&protobuf.CS_33301{Id: proto.Uint32(201), Count: proto.Uint32(n + 5), Arg: []uint32{ship}})
		r, _ = Result(reply)
		wsCheck(b, "Use more items than there are", "", "result != 0", wsResult(reply), r != 0)
	}
	reply, _ = call(&protobuf.CS_33301{Id: proto.Uint32(100), Count: proto.Uint32(1)})
	r, _ = Result(reply)
	wsCheck(b, "Use coins (usage_undefined)", "CS_33301 id 100", "result != 0", wsResult(reply), r != 0)

	// redeploy at the port (realm 1)
	f1, f2 := b.fleetShips[1], b.fleetShips[2]
	before = st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	reply, _ = call(&protobuf.CS_33409{EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f2}, {ShipIdList: f1}}})
	red := reply.(*protobuf.SC_33410)
	st = state()
	after = st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	wsCheck(b, "Fleet redeployment in the port (CS_33409)", "fleets swapped", "result 0, -100 AP the first time, new groups", fmt.Sprintf("%s groups %d AP %d -> %d", wsResult(red), len(red.GetGroupList()), before, after), red.GetResult() == 0)
	b.setWorld(st.GetWorld())
	reply, _ = call(&protobuf.CS_33409{EliteFleetList: []*protobuf.ELITEFLEETINFO{{ShipIdList: f1}, {ShipIdList: f2}}})
	red = reply.(*protobuf.SC_33410)
	st = state()
	b.logf("CHECK [INFO] second redeployment right away: %s AP %d -> %d (cost by cooldown)", wsResult(red), after, st.GetWorld().GetActionPower()+st.GetWorld().GetActionPowerExtra())
	b.setWorld(st.GetWorld())

	// maintenance order
	before = st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	reply, _ = call(&protobuf.CS_33103{Act: proto.Uint32(wsOpMaintenance), GroupId: proto.Uint32(b.active)})
	r, _ = Result(reply)
	st = state()
	after = st.GetWorld().GetActionPower() + st.GetWorld().GetActionPowerExtra()
	wsCheck(b, "Maintenance order (OpReqMaintenance 20)", "act 20", "result 0, -50 AP", fmt.Sprintf("%s AP %d -> %d", wsResult(reply), before, after), r == 0 && after == before-50)

	// achievements: a star of each entrance visited
	for _, e := range []uint32{21, 22, 24, 31, 32, 33} {
		reply, _ = call(&protobuf.CS_33602{List: []*protobuf.WORLDTARGET_FETCH{{Id: proto.Uint32(e), StarList: []uint32{1}}}})
		ach := reply.(*protobuf.SC_33603)
		b.logf("CHECK [INFO] star 1 of entry %d (CS_33602): %s drops %s", e, wsResult(ach), wsDrops(ach.GetDrops()))
	}
	b.logf("target_list now: %d targets, fetch %v", len(st.GetTargetList()), st.GetTargetFetchList())

	// handover (auto) and dailies
	reply, _ = call(&protobuf.CS_13018{MapIdList: []uint32{22}})
	b.logf("CHECK [INFO] Operational Handover (CS_13018 [22]): %s (it asks for treasure_flag and world_auto_finish_map_limit achievements)", wsResult(reply))
	reply, _ = call(&protobuf.CS_33413{Type: proto.Uint32(0)})
	daily := reply.(*protobuf.SC_33414)
	b.logf("CHECK [INFO] Daily missions (CS_33413, the client asks for them with progress >= 100): %s tasks %v next %d", wsResult(daily), daily.GetTaskList(), daily.GetNextRefreshTime())
	if len(daily.GetTaskList()) > 0 {
		reply, pushes := call(&protobuf.CS_33415{TaskList: daily.GetTaskList()[:1]})
		b.logf("CHECK [INFO] accept daily %d (CS_33415): %s pushes %v", daily.GetTaskList()[0], wsResult(reply), Names(pushes))
	}
	reply, _ = call(&protobuf.CS_33112{Type: proto.Uint32(0)})
	r, _ = Result(reply)
	wsCheck(b, "Tutorial kill outside the tutorial (CS_33112 type 0)", "type 0", "result != 0", wsResult(reply), r != 0)

	b.checkConsistency("features end")
	st = state()
	b.logf("END: map %d progress %d AP %d+%d items %v groups %s", st.GetWorld().GetMapId(), st.GetCountInfo().GetTaskProgress(), st.GetWorld().GetActionPower(), st.GetWorld().GetActionPowerExtra(), st.GetWorld().GetItemList(), wsGroups(st.GetWorld()))
	for _, p := range b.Problems {
		t.Log("PROBLEM:", p)
	}
}
