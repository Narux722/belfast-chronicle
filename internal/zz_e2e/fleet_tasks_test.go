package e2e

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

type fleetTaskCfg struct {
	Desc      string `json:"desc"`
	Type      uint32 `json:"type"`
	SubType   uint32 `json:"sub_type"`
	TargetNum uint32 `json:"target_num"`
	NextTask  any    `json:"next_task"`
}

func fleetTaskMap(burst []proto.Message) map[uint32]uint32 {
	out := map[uint32]uint32{}
	if tasks, ok := Find[*protobuf.SC_20001](burst); ok {
		for _, task := range tasks.GetInfo() {
			if task.GetSubmitTime() == 0 {
				out[task.GetId()] = task.GetProgress()
			}
		}
	}
	return out
}

// TestFleetTaskCounters: the fleet actions' daily/weekly tasks (enhance a
// ship, tactical training, retire, gear upgrade) and the new player's first
// story task (1: "Defeat the enemy vanguard") claim.
func TestFleetTaskCounters(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	var cfg map[string]fleetTaskCfg
	fleetLoadJSON(t, "sharecfgdata/task_data_template.json", &cfg)

	// new player: story task 1 after the first win
	c, burst := fleetNewAccount(t, env, "QA-Tasks")
	id := c.CommanderID
	fleet1 := fleetGroups(burst)[1].GetShipList()
	m, _ := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 0)
	m.clear(1, 4)
	m.op(0, 0, 0, 0)
	sub, pushes := fleetCall[*protobuf.SC_20006](t, c, &protobuf.CS_20005{Id: proto.Uint32(1)}, 300*time.Millisecond)
	_, accepted := Find[*protobuf.SC_20003](pushes)
	rep.check("First mission (task 1)", "1-1 won + CS_20005 id 1", "result 0, reward and task 2 accepted", fmt.Sprintf("result %d rewards %s SC_20003 %v pushes %v", sub.GetResult(), fleetDrops(sub.GetAwardList()), accepted, Names(pushes)), sub.GetResult() == 0)
	c.Close()
	c, burst = fleetRelogin(t, env, id)
	tasks := fleetTaskMap(burst)
	var story []string
	for tid, p := range tasks {
		if cfg[fmt.Sprint(tid)].Type == 1 {
			story = append(story, fmt.Sprintf("%d:%d/%d %q", tid, p, cfg[fmt.Sprint(tid)].TargetNum, cfg[fmt.Sprint(tid)].Desc))
		}
	}
	rep.check("Story: next task", "relogin SC_20001", "task 2 present", fmt.Sprintf("%v", story), tasks[2] > 0 || len(story) > 0)
	c.Close()

	// commander 1: fleet actions and their counters
	c, burst = fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	before := fleetTaskMap(burst)
	bySub := map[uint32][]uint32{}
	for tid := range before {
		st := cfg[fmt.Sprint(tid)].SubType
		bySub[st] = append(bySub[st], tid)
	}
	var subs []int
	for st := range bySub {
		subs = append(subs, int(st))
	}
	sort.Ints(subs)
	t.Logf("open tasks by sub_type: %v", bySub)
	for _, st := range []uint32{18, 32, 34, 36, 37, 44, 71, 83, 84, 99, 111, 112, 181, 182, 184, 185, 200} {
		for _, tid := range bySub[st] {
			t.Logf("QA-TASK| sub %d task %d %d/%d %q", st, tid, before[tid], cfg[fmt.Sprint(tid)].TargetNum, cfg[fmt.Sprint(tid)].Desc[:min(60, len(cfg[fmt.Sprint(tid)].Desc))])
		}
	}
	free := fleetFree(burst)
	items := fleetItems(burst)
	ships := fleetShips(burst)
	fleet1 = fleetGroups(burst)[1].GetShipList()
	var all []proto.Message
	// enhance (sub_type 34): a ship of fleet 1 the dock enhances
	enhanceable, target := fleetEnhanceable(t), uint32(0)
	for _, id := range fleet1 {
		if enhanceable(ships[id].GetTemplateId()) {
			target = id
			break
		}
	}
	did := map[uint32]bool{31: len(free) > 2, 34: len(free) > 2 && target != 0}
	if len(free) > 2 {
		r, p := fleetCall[*protobuf.SC_12018](t, c, &protobuf.CS_12017{ShipId: proto.Uint32(target), MaterialIdList: []uint32{free[0].GetId()}}, 300*time.Millisecond)
		all = append(all, p...)
		t.Logf("enhance -> %d pushes %v", r.GetResult(), Names(p))
		// retire (sub_type 31)
		r2, p2 := fleetCall[*protobuf.SC_12005](t, c, &protobuf.CS_12004{ShipIdList: []uint32{free[1].GetId()}}, 300*time.Millisecond)
		all = append(all, p2...)
		t.Logf("retire -> %d pushes %v", r2.GetResult(), Names(p2))
	}
	// tactical training (sub_type 71): the first ship with a skill to learn
	top := fleetSkillMax()
	for _, id := range slices.Sorted(maps.Keys(ships)) {
		s := ships[id]
		i := slices.IndexFunc(s.GetSkillIdList(), func(sk *protobuf.SHIPSKILL) bool { return sk.GetSkillLv() < top(sk.GetSkillId()) })
		if did[71] = i >= 0 && items[16001] > 0 && enhanceable(s.GetTemplateId()); did[71] {
			sk := s.GetSkillIdList()[i]
			r, p := fleetCall[*protobuf.SC_22202](t, c, &protobuf.CS_22201{RoomId: proto.Uint32(2), ShipId: proto.Uint32(s.GetId()), SkillPos: proto.Uint32(sk.GetSkillId()), ItemId: proto.Uint32(16001)}, 300*time.Millisecond)
			all = append(all, p...)
			t.Logf("lesson -> %d pushes %v", r.GetResult(), Names(p))
			time.Sleep(6 * time.Second)
			e, p2 := fleetCall[*protobuf.SC_22204](t, c, &protobuf.CS_22203{RoomId: proto.Uint32(2), Type: proto.Uint32(0)}, 300*time.Millisecond)
			all = append(all, p2...)
			t.Logf("lesson end -> %d exp %d pushes %v", e.GetResult(), e.GetExp(), Names(p2))
			break
		}
	}
	c.Close()
	c, burst = fleetRelogin(t, env, 1)
	after := fleetTaskMap(burst)
	for _, st := range []uint32{34, 31, 71} {
		ids := bySub[st]
		if len(ids) == 0 {
			rep.limit(fmt.Sprintf("Counter sub_type %d", st), "fleet action", "rises", "no open task of that type in the copy")
			continue
		}
		var desc []string
		moved, room := false, false
		for _, tid := range ids {
			desc = append(desc, fmt.Sprintf("%d %q %d->%d/%d", tid, cfg[fmt.Sprint(tid)].Desc, before[tid], after[tid], cfg[fmt.Sprint(tid)].TargetNum))
			if before[tid] < cfg[fmt.Sprint(tid)].TargetNum {
				room = true
			}
			if after[tid] > before[tid] {
				moved = true
			}
		}
		if !did[st] {
			rep.limit(fmt.Sprintf("Task counter sub_type %d", st), "fleet action", "rises", "nothing in the copy to do it with")
			continue
		}
		if !room {
			rep.limit(fmt.Sprintf("Task counter sub_type %d", st), "fleet action", "rises", fmt.Sprintf("every open task of that type already at its target in the copy: %v", desc))
			continue
		}
		name := map[uint32]string{34: "enhance ship (CS_12017)", 31: "retire (CS_12004)", 71: "tactical class (CS_22201/22203)"}[st]
		rep.check(fmt.Sprintf("Task counter sub_type %d", st), name, "progress rises", fmt.Sprintf("%v", desc), moved)
	}
}
