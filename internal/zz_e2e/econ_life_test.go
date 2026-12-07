package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEconLifeNew: meowfficers, tactical classes, dorm, academy and the
// commander manual on a new account.
func TestEconLifeNew(t *testing.T) {
	c, _ := econNew(t, "life")
	id := c.CommanderID
	c.Close()
	ecAdmin(t, fmt.Sprintf("/api/commanders/%d/grant", id), map[string]any{"drops": []map[string]uint32{
		{"type": 2, "id": 16001, "count": 3}, // offense textbook T1
		{"type": 2, "id": 16002, "count": 3},
	}})
	c, burst, err := LoginCommander(econAddr(t), econDB(t), id)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r0 := ecResources(burst)
	t.Logf("resources: %v", r0)

	// --- meowfficers ---
	reply, pushes := ecCall(t, c, &protobuf.CS_25018{Type: ecU32(1)}, 300*time.Millisecond)
	buy := reply.(*protobuf.SC_25019)
	ecCheck(t, "Meowfficers: comprar caja (1.ª gratis)", "CS_25018 type=1", "result 0, caja élite",
		fmt.Sprintf("result %d, %s", buy.GetResult(), ecDrops(buy.GetAwards())), buy.GetResult() == 0 && len(buy.GetAwards()) == 1)
	pool := uint32(2)
	if len(buy.GetAwards()) > 0 {
		switch buy.GetAwards()[0].GetId() {
		case 20011:
			pool = 1
		case 20013:
			pool = 3
		}
	}
	reply, pushes = ecCall(t, c, &protobuf.CS_25002{Boxid: ecU32(pool)}, 300*time.Millisecond)
	box := reply.(*protobuf.SC_25003)
	dur := int64(box.GetBox().GetFinishTime()) - time.Now().Unix()
	ecCheck(t, "Meowfficers: entrenar caja", fmt.Sprintf("CS_25002 boxid=%d", pool), "result 0, ≤5 s",
		fmt.Sprintf("%s, termina en %d s", ecShort(box, 120), dur), box.GetResult() == 0 && dur <= 5)
	reply, _ = ecCall(t, c, &protobuf.CS_25004{Boxid: box.GetBox().Id}, 0)
	ecCheck(t, "Meowfficers: abrir antes de tiempo", "CS_25004 enseguida", "rechazo", ecShort(reply, 60), ecRes(reply) != 0 || dur <= 0)
	time.Sleep(time.Duration(max(dur, 0)+1) * time.Second)
	reply, pushes = ecCall(t, c, &protobuf.CS_25004{Boxid: box.GetBox().Id}, 300*time.Millisecond)
	open := reply.(*protobuf.SC_25005)
	ecCheck(t, "Meowfficers: abrir caja", "CS_25004 a los ≤6 s", "result 0 con un gato",
		fmt.Sprintf("result %d, gato %d (template %d)", open.GetResult(), open.GetCommander().GetId(), open.GetCommander().GetTemplateId()), open.GetResult() == 0 && open.GetCommander().GetId() != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_25018{Type: ecU32(1)}, 0)
	ecCheck(t, "Meowfficers: 2.ª caja del día (con oro)", "CS_25018 type=1", "result 0 (cuesta oro)", ecShort(reply, 100), ecRes(reply) == 0)

	// --- tactical class ---
	var ship *protobuf.SHIPINFO
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		for _, s := range m.GetShiplist() {
			if ship == nil && len(s.GetSkillIdList()) > 0 {
				ship = s
			}
		}
	}
	if ship != nil {
		skill := ship.GetSkillIdList()[0]
		reply, _ = ecCall(t, c, &protobuf.CS_22201{RoomId: ecU32(1), ShipId: ship.Id, SkillPos: skill.SkillId, ItemId: ecU32(16001)}, 0)
		start := reply.(*protobuf.SC_22202)
		dur = int64(start.GetClassInfo().GetFinishTime()) - time.Now().Unix()
		ecCheck(t, "Clase táctica: empezar", fmt.Sprintf("CS_22201 room=1 ship=%d skill=%d book=16001", ship.GetId(), skill.GetSkillId()), "result 0, ≤5 s",
			fmt.Sprintf("%s, termina en %d s", ecShort(start, 150), dur), start.GetResult() == 0 && dur <= 5)
		reply, _ = ecCall(t, c, &protobuf.CS_22201{RoomId: ecU32(2), ShipId: ship.Id, SkillPos: skill.SkillId, ItemId: ecU32(16002)}, 0)
		ecCheck(t, "Clase táctica: misma nave en otra aula", "CS_22201 room=2 misma nave", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
		time.Sleep(time.Duration(max(dur, 0)+1) * time.Second)
		reply, pushes = ecCall(t, c, &protobuf.CS_22203{RoomId: ecU32(1), Type: ecU32(1)}, 300*time.Millisecond)
		ecCheck(t, "Clase táctica: terminar", "CS_22203 room=1 type=1 (auto)", "result 0 con exp", fmt.Sprintf("%s pushes %v", ecShort(reply, 80), Names(pushes)), ecRes(reply) == 0)
		reply, _ = ecCall(t, c, &protobuf.CS_22203{RoomId: ecU32(1), Type: ecU32(1)}, 0)
		ecCheck(t, "Clase táctica: terminar dos veces", "CS_22203 room=1 otra vez", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
	}

	// --- academy ---
	if ac, ok := Find[*protobuf.SC_22001](burst); ok {
		t.Logf("academy: %s", ecShort(ac, 300))
	}
	reply, pushes = ecCall(t, c, &protobuf.CS_11013{Type: ecU32(1), Number: ecU32(0)}, 300*time.Millisecond)
	ecNote(t, "Academia: cosechar petróleo (comedor)", "CS_11013 type=1", "rechazo (recursos infinitos: el comedor queda en 0)",
		fmt.Sprintf("%s pushes %v", ecShort(reply, 60), Names(pushes)), map[bool]string{true: "LIMITE", false: "INFO"}[ecRes(reply) != 0])
	reply, pushes = ecCall(t, c, &protobuf.CS_11013{Type: ecU32(2), Number: ecU32(0)}, 300*time.Millisecond)
	ecNote(t, "Academia: cosechar oro (mercader)", "CS_11013 type=2", "rechazo (recursos infinitos)",
		fmt.Sprintf("%s pushes %v", ecShort(reply, 60), Names(pushes)), map[bool]string{true: "LIMITE", false: "INFO"}[ecRes(reply) != 0])
	reply, pushes = ecCall(t, c, &protobuf.CS_22009{Type: ecU32(3)}, 300*time.Millisecond)
	ecNote(t, "Academia: cosechar exp del aula", "CS_22009 type=3", "result 0 o rechazo si está vacía",
		fmt.Sprintf("%s pushes %v", ecShort(reply, 100), Names(pushes)), "INFO")

	// --- dorm ---
	if d, ok := Find[*protobuf.SC_19001](burst); ok {
		t.Logf("dorm: lv %d food %d exp_pos %d floors %d ships %d", d.GetLv(), d.GetFood(), d.GetExpPos(), d.GetFloorNum(), len(d.GetShipList()))
	}
	if ship != nil {
		reply, _ = ecCall(t, c, &protobuf.CS_19002{ShipId: ship.Id, Type: ecU32(1)}, 0)
		ecCheck(t, "Dormitorio: poner a entrenar", fmt.Sprintf("CS_19002 ship=%d type=1", ship.GetId()), "result 0", ecShort(reply, 60), ecRes(reply) == 0)
		reply, _ = ecCall(t, c, &protobuf.CS_19002{ShipId: ship.Id, Type: ecU32(1)}, 0)
		ecCheck(t, "Dormitorio: la misma nave dos veces", "CS_19002 misma nave", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
		reply, _ = ecCall(t, c, &protobuf.CS_19002{ShipId: ship.Id, Type: ecU32(2)}, 0)
		ecCheck(t, "Dormitorio: descansar sin 2.º piso", "CS_19002 type=2 (1 piso)", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
		reply, _ = ecCall(t, c, &protobuf.CS_19026{}, 0)
		ecCheck(t, "Dormitorio: liquidar exp", "CS_19026", "SC_19027", ecShort(reply, 200), Name(reply) == "SC_19027")
		reply, _ = ecCall(t, c, &protobuf.CS_19009{Type: ecU32(0)}, 0)
		ecCheck(t, "Dormitorio: burbujas", "CS_19009", "SC_19010", ecShort(reply, 120), Name(reply) == "SC_19010")
		reply, _ = ecCall(t, c, &protobuf.CS_19011{Id: ecU32(0)}, 0)
		ecCheck(t, "Dormitorio: recoger todo", "CS_19011 id=0", "result 0", ecShort(reply, 60), ecRes(reply) == 0)
		reply, _ = ecCall(t, c, &protobuf.CS_19004{ShipId: ship.Id}, 0)
		ecCheck(t, "Dormitorio: sacar nave", "CS_19004", "result 0", ecShort(reply, 80), ecRes(reply) == 0)
	}
	reply, pushes = ecCall(t, c, &protobuf.CS_15002{Id: ecU32(50001), Count: ecU32(1)}, 300*time.Millisecond)
	ecCheck(t, "Dormitorio: reponer comida (cuenta nueva)", "CS_15002 id=50001", "result 0", fmt.Sprintf("%s pushes %v", ecShort(reply, 60), Names(pushes)), ecRes(reply) == 0)

	// --- commander manual: 23069 (join a guild) without a guild ---
	reply, pushes = ecCall(t, c, &protobuf.CS_22302{Id: ecU32(202101), Index: ecU32(1)}, 300*time.Millisecond)
	add, _ := Find[*protobuf.SC_20003](pushes)
	var added []uint32
	if add != nil {
		for _, a := range add.GetInfo() {
			added = append(added, a.GetId())
		}
	}
	ecCheck(t, "Manual: dar tareas de la página del gremio", "CS_22302 id=202101 index=1", "result 0 + SC_20003 con 23069-23073",
		fmt.Sprintf("%s, SC_20003 %v", ecShort(reply, 60), added), ecRes(reply) == 0 && len(added) == 5)
	reply, _ = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(23069)}, 0)
	ecCheck(t, "Manual 23069 sin gremio", "CS_20005 id=23069", "rechazo (no está en un gremio)", ecShort(reply, 60), ecRes(reply) != 0)
}

// TestEconLifeCmd1: weekly missions, archive and medals, dorm on commander 1.
func TestEconLifeCmd1(t *testing.T) {
	c, burst := econCmd1(t)
	// weekly
	type weekly struct {
		Target uint32 `json:"target_num"`
	}
	raw, err := os.ReadFile("../../data/EN/ShareCfg/weekly_task_template.json")
	if err != nil {
		t.Fatal(err)
	}
	var templates map[string]weekly
	json.Unmarshal(raw, &templates)
	if w, ok := Find[*protobuf.SC_20101](burst); ok {
		info := w.GetInfo()
		var done []uint32
		for _, task := range info.GetTask() {
			if tpl, ok := templates[fmt.Sprint(task.GetId())]; ok && task.GetProgress() >= tpl.Target {
				done = append(done, task.GetId())
			}
		}
		t.Logf("weekly: pt %d reward_lv %d, %d tasks, done %v", info.GetPt(), info.GetRewardLv(), len(info.GetTask()), done)
		if len(done) > 0 {
			reply, pushes := ecCall(t, c, &protobuf.CS_20106{Id: ecU32(done[0])}, 300*time.Millisecond)
			ecCheck(t, "Semanales: cobrar una", fmt.Sprintf("CS_20106 id=%d", done[0]), "result 0 y la siguiente de la cadena",
				fmt.Sprintf("%s pushes %v", ecShort(reply, 150), Names(pushes)), ecRes(reply) == 0)
			if len(done) > 1 {
				reply, _ = ecCall(t, c, &protobuf.CS_20108{Id: done[1:]}, 300*time.Millisecond)
				ecCheck(t, "Semanales: cobrar todas", fmt.Sprintf("CS_20108 %v", done[1:]), "result 0 con pt", ecShort(reply, 200), ecRes(reply) == 0)
			}
		} else {
			ecNote(t, "Semanales: cobrar", "—", "alguna cumplida", "ninguna cumplida en la copia", "INFO")
		}
		for _, task := range info.GetTask() {
			if tpl, ok := templates[fmt.Sprint(task.GetId())]; ok && task.GetProgress() < tpl.Target {
				reply, _ := ecCall(t, c, &protobuf.CS_20106{Id: task.Id}, 0)
				ecCheck(t, "Semanales: cobrar sin cumplir", fmt.Sprintf("CS_20106 id=%d (%d/%d)", task.GetId(), task.GetProgress(), tpl.Target), "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
				break
			}
		}
		reply, _ := ecCall(t, c, &protobuf.CS_20110{Id: ecU32(0)}, 300*time.Millisecond)
		ecNote(t, "Semanales: barra de premios", "CS_20110", "result 0 si hay pt suficientes", ecShort(reply, 150), "INFO")
	}

	// archive milestones (storeup 1..)
	results := map[uint32]int{}
	for id := uint32(1); id <= 12; id++ {
		reply, _ := ecCall(t, c, &protobuf.CS_17005{Id: ecU32(id), AwardIndex: ecU32(1)}, 0)
		results[id] = ecRes(reply)
	}
	ecNote(t, "Archivo: hitos (storeup 1-12, índice 1)", "CS_17005 id=1..12 award_index=1", "0 en los que alcanzan las estrellas",
		fmt.Sprintf("%v", results), "INFO")
	reply, _ := ecCall(t, c, &protobuf.CS_17005{Id: ecU32(1), AwardIndex: ecU32(1)}, 0)
	ecCheck(t, "Archivo: el mismo hito dos veces", "CS_17005 id=1 award_index=1", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)
	reply, _ = ecCall(t, c, &protobuf.CS_17005{Id: ecU32(1), AwardIndex: ecU32(5)}, 0)
	ecCheck(t, "Archivo: saltear hitos", "CS_17005 id=1 award_index=5", "rechazo", ecShort(reply, 60), ecRes(reply) != 0)

	// medals
	claimed, refusedN := 0, 0
	if col, ok := Find[*protobuf.SC_17001](burst); ok {
		t.Logf("collection: %d finished, %d progress, %d ship info, %d awards", len(col.GetFinishList()), len(col.GetProgressList()), len(col.GetShipInfoList()), len(col.GetShipAwardList()))
		for _, p := range col.GetProgressList() {
			if p.GetTimestamp() != 0 {
				continue
			}
			reply, _ := ecCall(t, c, &protobuf.CS_17301{Id: p.Id}, 0)
			if ecRes(reply) == 0 {
				claimed++
			} else {
				refusedN++
			}
		}
	}
	ecNote(t, "Medallas: reclamar", "CS_17301 por cada medalla sin reclamar", "0 en las cumplidas", fmt.Sprintf("%d reclamadas, %d rechazadas", claimed, refusedN), "INFO")

	// dorm cmd1
	if d, ok := Find[*protobuf.SC_19001](burst); ok {
		t.Logf("cmd1 dorm: lv %d food %d (max+%d) exp_pos %d floors %d ships %d", d.GetLv(), d.GetFood(), d.GetFoodMaxIncrease(), d.GetExpPos(), d.GetFloorNum(), len(d.GetShipList()))
	}
	reply, _ = ecCall(t, c, &protobuf.CS_19026{}, 0)
	t.Logf("cmd1 dorm settle: %s", ecShort(reply, 200))

	// infinite resources at login
	r := ecResources(burst)
	gold, oil := ecInfinite(t)
	ecCheck(t, "Recursos infinitos (cmd 1)", "login", fmt.Sprintf("oro %d, petróleo %d (infinite_resources.json), monedas de gremio ≥ 50000", gold, oil),
		fmt.Sprintf("oro %d, petróleo %d, gremio %d", r[1], r[2], r[8]), r[1] == gold && r[2] == oil && r[8] >= 50000)
	low := 0
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		for _, s := range m.GetShiplist() {
			if s.GetEnergy() < 150 {
				low++
			}
		}
	}
	ecCheck(t, "Moral 150 al entrar (cmd 1)", "login", "todas las naves con energy 150", fmt.Sprintf("%d naves bajo 150", low), low == 0)
}
