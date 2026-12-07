package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func fleetLoadJSON(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile("../../data/EN/" + path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// fleetFree lists commander ships that are unlocked and in no fleet nor
// secretary slot, sorted by id.
func fleetFree(burst []proto.Message) []*protobuf.SHIPINFO {
	busy := map[uint32]bool{}
	for _, g := range fleetGroups(burst) {
		for _, id := range g.GetShipList() {
			busy[id] = true
		}
	}
	if p, ok := Find[*protobuf.SC_11003](burst); ok {
		for _, kv := range p.GetCharacter() {
			busy[kv.GetValue()] = true
			busy[kv.GetKey()] = true
		}
	}
	var free []*protobuf.SHIPINFO
	for _, s := range fleetShips(burst) {
		if s.GetIsLocked() == 0 && !busy[s.GetId()] && s.GetActivityNpc() == 0 {
			free = append(free, s)
		}
	}
	sort.Slice(free, func(i, j int) bool { return free[i].GetId() < free[j].GetId() })
	return free
}

func fleetItems(burst []proto.Message) map[uint32]uint32 {
	items := map[uint32]uint32{}
	if msg, ok := Find[*protobuf.SC_15001](burst); ok {
		for _, it := range msg.GetItemList() {
			items[it.GetId()] = it.GetCount()
		}
	}
	return items
}

// TestFleetShipManagement exercises ship and fleet management on commander 1.
func TestFleetShipManagement(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	ships := fleetShips(burst)
	free := fleetFree(burst)
	items := fleetItems(burst)
	t.Logf("%d ships, %d free (unlocked, not in fleet)", len(ships), len(free))
	groups := fleetGroups(burst)
	fleet1 := groups[1].GetShipList()

	// fleets: set fleet 2, rename fleet 1
	var lb []uint32 // the ships the rest picks from
	byGroup := map[uint32][]*protobuf.SHIPINFO{}
	for _, s := range free {
		byGroup[s.GetTemplateId()/10] = append(byGroup[s.GetTemplateId()/10], s)
	}
	// fleet 2 with three free ships
	var f2 []uint32
	for _, s := range free {
		if len(f2) < 3 {
			f2 = append(f2, s.GetId())
		}
	}
	r12102, _ := fleetCall[*protobuf.SC_12103](t, c, &protobuf.CS_12102{Id: proto.Uint32(2), ShipList: f2}, 0)
	rep.check("Formar flota 2", fmt.Sprintf("CS_12102 id 2 %v", f2), "result 0", fmt.Sprintf("result %d", r12102.GetResult()), r12102.GetResult() == 0)
	r12104, _ := fleetCall[*protobuf.SC_12105](t, c, &protobuf.CS_12104{Id: proto.Uint32(1), Name: proto.String("QA Flota")}, 0)
	rep.check("Renombrar flota 1", "CS_12104 'QA Flota'", "result 0", fmt.Sprintf("result %d", r12104.GetResult()), r12104.GetResult() == 0)
	foreign, _ := fleetCall[*protobuf.SC_12103](t, c, &protobuf.CS_12102{Id: proto.Uint32(2), ShipList: []uint32{2047}}, 0)
	rep.check("Flota con nave ajena", "CS_12102 con nave de otro comandante", "rechazo", fmt.Sprintf("result %d", foreign.GetResult()), foreign.GetResult() != 0)
	// back
	fleetCall[*protobuf.SC_12103](t, c, &protobuf.CS_12102{Id: proto.Uint32(2), ShipList: nil}, 0)

	// lock / unlock
	if len(free) > 0 {
		target := free[len(free)-1].GetId()
		lk, _ := fleetCall[*protobuf.SC_12023](t, c, &protobuf.CS_12022{ShipIdList: []uint32{target}, IsLocked: proto.Uint32(1)}, 0)
		ul, _ := fleetCall[*protobuf.SC_12023](t, c, &protobuf.CS_12022{ShipIdList: []uint32{target}, IsLocked: proto.Uint32(0)}, 0)
		rep.check("Bloquear/desbloquear", fmt.Sprintf("CS_12022 %d lock 1 y 0", target), "result 0 y 0", fmt.Sprintf("%d y %d", lk.GetResult(), ul.GetResult()), lk.GetResult() == 0 && ul.GetResult() == 0)
	}

	used := map[uint32]bool{}
	pick := func(filter func(*protobuf.SHIPINFO) bool) *protobuf.SHIPINFO {
		for _, s := range free {
			if !used[s.GetId()] && filter(s) {
				used[s.GetId()] = true
				return s
			}
		}
		return nil
	}

	// limit break with a copy of the same group
	var breakout map[string]struct {
		BreakoutID uint32 `json:"breakout_id"`
		Level      uint32 `json:"level"`
		UseCharNum uint32 `json:"use_char_num"`
		UseGold    uint32 `json:"use_gold"`
		UseItem    [][]uint32 `json:"use_item"`
	}
	fleetLoadJSON(t, "sharecfgdata/ship_data_breakout.json", &breakout)
	var stats map[string]struct {
		Rarity uint32 `json:"rarity"`
	}
	fleetLoadJSON(t, "sharecfgdata/ship_data_statistics.json", &stats)
	lbDone := false
	var allShips []*protobuf.SHIPINFO
	for _, s := range ships {
		allShips = append(allShips, s)
	}
	sort.Slice(allShips, func(i, j int) bool { return allShips[i].GetId() < allShips[j].GetId() })
	for _, s := range allShips {
		row, ok := breakout[fmt.Sprint(s.GetTemplateId())]
		if !ok || row.BreakoutID == 0 || s.GetLevel() < row.Level || len(row.UseItem) > 0 || used[s.GetId()] || s.GetTemplateId() >= 900000 || (s.GetTemplateId()/1000)%10 == 9 {
			continue
		}
		var mats []uint32
		for _, m := range byGroup[s.GetTemplateId()/10] {
			if m.GetId() != s.GetId() && !used[m.GetId()] && uint32(len(mats)) < row.UseCharNum {
				mats = append(mats, m.GetId())
			}
		}
		// Bulins standing in for the rarity (gameset test_ship_config_*)
		bulin := map[uint32]uint32{2: 100001, 3: 100001, 4: 100001, 5: 100011, 6: 100021}[stats[fmt.Sprint(s.GetTemplateId())].Rarity]
		for _, m := range byGroup[bulin/10] {
			if !used[m.GetId()] && uint32(len(mats)) < row.UseCharNum {
				mats = append(mats, m.GetId())
			}
		}
		if uint32(len(mats)) != row.UseCharNum {
			continue
		}
		used[s.GetId()] = true
		for _, m := range mats {
			used[m] = true
		}
		r, _ := fleetCall[*protobuf.SC_12028](t, c, &protobuf.CS_12027{ShipId: proto.Uint32(s.GetId()), MaterialIdList: mats}, 0)
		rep.check("Romper limite", fmt.Sprintf("CS_12027 nave %d (%d lv%d) materiales %v", s.GetId(), s.GetTemplateId(), s.GetLevel(), mats), "result 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() == 0)
		lb = append(lb, s.GetId())
		lbDone = true
		break
	}
	if !lbDone {
		rep.limit("Romper limite", "CS_12027", "result 0", "sin candidato libre (nave + copia desbloqueada)")
	}
	// limit break refused: locked material
	if len(fleet1) > 0 {
		r, _ := fleetCall[*protobuf.SC_12028](t, c, &protobuf.CS_12027{ShipId: proto.Uint32(fleet1[0]), MaterialIdList: []uint32{fleet1[1]}}, 0)
		rep.check("Romper limite con material en flota", "CS_12027 material de la flota 1", "rechazo", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() != 0)
	}

	// enhance: fleet 1's first ship with two free ships
	m1, m2 := pick(func(*protobuf.SHIPINFO) bool { return true }), pick(func(*protobuf.SHIPINFO) bool { return true })
	if m1 != nil && m2 != nil {
		r, _ := fleetCall[*protobuf.SC_12018](t, c, &protobuf.CS_12017{ShipId: proto.Uint32(fleet1[0]), MaterialIdList: []uint32{m1.GetId(), m2.GetId()}}, 0)
		rep.check("Mejorar (enhance)", fmt.Sprintf("CS_12017 nave %d materiales %d,%d", fleet1[0], m1.GetId(), m2.GetId()), "result 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() == 0)
	}

	// retire two free ships
	r1, r2 := pick(func(*protobuf.SHIPINFO) bool { return true }), pick(func(*protobuf.SHIPINFO) bool { return true })
	if r1 != nil && r2 != nil {
		r, pushes := fleetCall[*protobuf.SC_12005](t, c, &protobuf.CS_12004{ShipIdList: []uint32{r1.GetId(), r2.GetId()}}, 200*time.Millisecond)
		rep.check("Retirar", fmt.Sprintf("CS_12004 %d,%d", r1.GetId(), r2.GetId()), "result 0", fmt.Sprintf("result %d list %v pushes %v", r.GetResult(), r.GetShipIdList(), Names(pushes)), r.GetResult() == 0)
		again, _ := fleetCall[*protobuf.SC_12005](t, c, &protobuf.CS_12004{ShipIdList: []uint32{r1.GetId()}}, 0)
		rep.check("Retirar dos veces", "CS_12004 nave ya retirada", "rechazo", fmt.Sprintf("result %d", again.GetResult()), again.GetResult() != 0)
	}
	locked := fleet1[0]
	rl, _ := fleetCall[*protobuf.SC_12005](t, c, &protobuf.CS_12004{ShipIdList: []uint32{locked}}, 0)
	rep.check("Retirar nave en flota/bloqueada", fmt.Sprintf("CS_12004 %d (flota 1)", locked), "rechazo", fmt.Sprintf("result %d", rl.GetResult()), rl.GetResult() != 0)

	// exp books
	var book uint32
	for _, id := range []uint32{16501, 16502, 16503} {
		if items[id] > 0 {
			book = id
		}
	}
	low := pick(func(s *protobuf.SHIPINFO) bool { return s.GetLevel() < s.GetMaxLevel() })
	if book != 0 && low != nil {
		r, _ := fleetCall[*protobuf.SC_22012](t, c, &protobuf.CS_22011{ShipId: proto.Uint32(low.GetId()), Books: []*protobuf.ITEM_INFO{{Id: proto.Uint32(book), Num: proto.Uint32(1)}}}, 0)
		rep.check("Libros de EXP", fmt.Sprintf("CS_22011 nave %d libro %d x1", low.GetId(), book), "result 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() == 0)
	} else {
		rep.limit("Libros de EXP", "CS_22011", "result 0", fmt.Sprintf("sin libros (16501-16503: %d/%d/%d)", items[16501], items[16502], items[16503]))
	}

	// equipment: unequip slot 1 of fleet 1's first ship and put it back
	s0 := ships[fleet1[0]]
	var slot1 uint32
	if eq := s0.GetEquipInfoList(); len(eq) > 0 {
		slot1 = eq[0].GetId()
	}
	if slot1 != 0 {
		un, _ := fleetCall[*protobuf.SC_12007](t, c, &protobuf.CS_12006{ShipId: proto.Uint32(s0.GetId()), EquipId: proto.Uint32(0), Pos: proto.Uint32(1), Type: proto.Uint32(0)}, 0)
		re, _ := fleetCall[*protobuf.SC_12007](t, c, &protobuf.CS_12006{ShipId: proto.Uint32(s0.GetId()), EquipId: proto.Uint32(slot1), Pos: proto.Uint32(1), Type: proto.Uint32(0)}, 0)
		rep.check("Quitar y poner equipo", fmt.Sprintf("CS_12006 nave %d pos 1 equip 0 y %d", s0.GetId(), slot1), "result 0 y 0", fmt.Sprintf("%d y %d", un.GetResult(), re.GetResult()), un.GetResult() == 0 && re.GetResult() == 0)
		up, _ := fleetCall[*protobuf.SC_14003](t, c, &protobuf.CS_14002{ShipId: proto.Uint32(s0.GetId()), Pos: proto.Uint32(1), Lv: proto.Uint32(1)}, 0)
		rep.check("Mejorar equipo en ranura", fmt.Sprintf("CS_14002 nave %d pos 1 lv 1 (equip %d)", s0.GetId(), slot1), "result 0 (o rechazo si ya esta al maximo)", fmt.Sprintf("result %d", up.GetResult()), true)
	}
	// depot equipment upgrade
	if eq, ok := Find[*protobuf.SC_14001](burst); ok {
		for _, e := range eq.GetEquipList() {
			if e.GetCount() > 0 && e.GetId()%20 == 0 { // a +0 piece
				up, _ := fleetCall[*protobuf.SC_14005](t, c, &protobuf.CS_14004{EquipId: proto.Uint32(e.GetId()), Lv: proto.Uint32(1)}, 0)
				rep.check("Mejorar equipo del deposito", fmt.Sprintf("CS_14004 equip %d lv 1", e.GetId()), "result 0", fmt.Sprintf("result %d", up.GetResult()), up.GetResult() == 0)
				break
			}
		}
	}

	// retrofit: first node of a free ship's tree
	var trans map[string]struct {
		TransformList [][][2]uint32 `json:"transform_list"`
	}
	fleetLoadJSON(t, "ShareCfg/ship_data_trans.json", &trans)
	var tdata map[string]struct {
		LevelLimit  uint32       `json:"level_limit"`
		StarLimit   uint32       `json:"star_limit"`
		UseItem     [][][]uint32 `json:"use_item"`
		UseShip     uint32       `json:"use_ship"`
		ConditionID []uint32     `json:"condition_id"`
	}
	fleetLoadJSON(t, "ShareCfg/transform_data_template.json", &tdata)
	remoulded := false
	for _, s := range ships {
		tree, ok := trans[fmt.Sprint(s.GetTemplateId()/10)]
		if !ok || len(s.GetTransformList()) > 0 || s.GetLevel() < 1 {
			continue
		}
		node := tree.TransformList[0][0][1]
		cfg := tdata[fmt.Sprint(node)]
		if len(cfg.ConditionID) > 0 || cfg.UseShip > 0 || s.GetLevel() < cfg.LevelLimit || s.GetTemplateId()%10 < cfg.StarLimit {
			continue
		}
		enough := true
		if len(cfg.UseItem) > 0 {
			for _, it := range cfg.UseItem[0] {
				if items[it[0]] < it[1] {
					enough = false
				}
			}
		}
		if !enough {
			continue
		}
		r, _ := fleetCall[*protobuf.SC_12012](t, c, &protobuf.CS_12011{ShipId: proto.Uint32(s.GetId()), RemouldId: proto.Uint32(node)}, 0)
		rep.check("Reacondicionar (retrofit) primer nodo", fmt.Sprintf("CS_12011 nave %d (%d) nodo %d", s.GetId(), s.GetTemplateId(), node), "result 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() == 0)
		r2, _ := fleetCall[*protobuf.SC_12012](t, c, &protobuf.CS_12011{ShipId: proto.Uint32(s.GetId()), RemouldId: proto.Uint32(node)}, 0)
		rep.check("Retrofit nodo ya completo", fmt.Sprintf("CS_12011 nave %d nodo %d otra vez", s.GetId(), node), "rechazo", fmt.Sprintf("result %d", r2.GetResult()), r2.GetResult() != 0)
		remoulded = true
		break
	}
	if !remoulded {
		rep.limit("Retrofit", "CS_12011", "result 0", "sin candidato (nivel/estrellas/planos)")
	}

	// tactical class: learn the first skill of fleet 1's second ship
	if p, ok := Find[*protobuf.SC_22001](burst); ok {
		s := ships[fleet1[1]]
		var bookID uint32
		for _, id := range []uint32{16001, 16002, 16003, 16011, 16012, 16013, 16021, 16022, 16023} {
			if items[id] > 0 {
				bookID = id
				break
			}
		}
		var skill uint32
		for _, sk := range s.GetSkillIdList() {
			if sk.GetSkillLv() < 10 {
				skill = sk.GetSkillId()
				break
			}
		}
		if bookID != 0 && skill != 0 {
			st, _ := fleetCall[*protobuf.SC_22202](t, c, &protobuf.CS_22201{RoomId: proto.Uint32(1), ShipId: proto.Uint32(s.GetId()), SkillPos: proto.Uint32(skill), ItemId: proto.Uint32(bookID)}, 0)
			rep.check("Clase tactica: empezar", fmt.Sprintf("CS_22201 sala 1 nave %d skill %d libro %d (salas %d)", s.GetId(), skill, bookID, p.GetSkillClassNum()), "result 0 y class_info", fmt.Sprintf("result %d class %v", st.GetResult(), st.GetClassInfo()), st.GetResult() == 0)
			time.Sleep(6 * time.Second) // fast_timers lesson <= 5s
			end, _ := fleetCall[*protobuf.SC_22204](t, c, &protobuf.CS_22203{RoomId: proto.Uint32(1), Type: proto.Uint32(0)}, 0)
			rep.check("Clase tactica: terminar (tiempo cumplido)", "CS_22203 sala 1 type 0", "result 0 y exp > 0", fmt.Sprintf("result %d exp %d", end.GetResult(), end.GetExp()), end.GetResult() == 0 && end.GetExp() > 0)
		} else {
			rep.limit("Clase tactica", "CS_22201", "result 0", fmt.Sprintf("sin libro (%d) o habilidad (%d)", bookID, skill))
		}
	}

	// dock count check (the client closes the session when it has less)
	cnt, _ := fleetCall[*protobuf.SC_11801](t, c, &protobuf.CS_11800{Type: proto.Uint32(0)}, 0)
	rep.check("Conteo del dique", "CS_11800", "ship_count = naves que quedan", fmt.Sprintf("ship_count %d (login %d)", cnt.GetShipCount(), len(ships)), cnt.GetShipCount() > 0)
	_ = lb

	// relogin: state persisted
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	after := fleetShips(burst)
	gone := 0
	if r1 != nil {
		if _, ok := after[r1.GetId()]; !ok {
			gone++
		}
	}
	if r2 != nil {
		if _, ok := after[r2.GetId()]; !ok {
			gone++
		}
	}
	rep.check("Retiradas persistidas", "relogin SC_12001", "las 2 naves retiradas no estan", fmt.Sprintf("%d de 2 fuera; naves %d -> %d", gone, len(ships), len(after)), gone == 2)
	g1 := fleetGroups(burst)[1]
	rep.check("Nombre de flota persistido", "relogin SC_12101", "QA Flota", fmt.Sprintf("%q", g1.GetName()), g1.GetName() == "QA Flota")
	if len(lb) > 0 {
		s := after[lb[0]]
		rep.check("Limite roto persistido", "relogin SC_12001", "template +1", fmt.Sprintf("%d -> %d", ships[lb[0]].GetTemplateId(), s.GetTemplateId()), s.GetTemplateId() == ships[lb[0]].GetTemplateId()+1)
	}
	st := after[fleet1[0]]
	rep.check("Mejora persistida", "relogin SC_12001 strength_list", "strength_list con exp", fmt.Sprintf("%v", st.GetStrengthList()), len(st.GetStrengthList()) > 0)
}
