package e2e

import (
	"database/sql"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"

	"github.com/ggmolly/belfast/internal/protobuf"
)

var ecDailies = []uint32{7201, 7202, 7203, 7204, 7205, 7206, 7207, 7208, 7209}

// ecTaskList reads SC_20001 tasks.
func ecTaskList(msgs []proto.Message) map[uint32]*protobuf.TASKINFO {
	out := map[uint32]*protobuf.TASKINFO{}
	for _, m := range ecAll[*protobuf.SC_20001](msgs) {
		for _, task := range m.GetInfo() {
			out[task.GetId()] = task
		}
	}
	return out
}

// ecProgress reads the SC_20002 progress pushes.
func ecProgress(msgs []proto.Message) map[uint32]uint32 {
	out := map[uint32]uint32{}
	for _, m := range ecAll[*protobuf.SC_20002](msgs) {
		for _, p := range m.GetInfo() {
			out[p.GetId()] = p.GetProgress()
		}
	}
	return out
}

func ecDailyState(tasks map[uint32]*protobuf.TASKINFO) string {
	s := ""
	for _, id := range ecDailies {
		task, ok := tasks[id]
		switch {
		case !ok:
			s += fmt.Sprintf("%d:—  ", id)
		case task.GetSubmitTime() != 0:
			s += fmt.Sprintf("%d:claimed  ", id)
		default:
			s += fmt.Sprintf("%d:%d  ", id, task.GetProgress())
		}
	}
	return s
}

// ecSQL opens the TEST server's DB copy for a direct write.
func ecSQL(t *testing.T) *sql.DB {
	conn, err := sql.Open("sqlite", "file:"+econDB(t)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestEconTasksCmd1(t *testing.T) {
	c, burst := econCmd1(t)
	tasks := ecTaskList(burst)
	t.Logf("login: %d tasks; dailies: %s", len(tasks), ecDailyState(tasks))

	// 7203: restock food (usage_food item 50001)
	it := ecItems(burst)
	t.Logf("food items: 50001=%d 50002=%d 50003=%d", it[50001], it[50002], it[50003])
	reply, pushes := ecCall(t, c, &protobuf.CS_15002{Id: ecU32(50001), Count: ecU32(1)}, 300*time.Millisecond)
	prog := ecProgress(pushes)
	ecCheck(t, "Daily 7203 (refill food)", "CS_15002 id=50001 count=1", "result 0 and SC_20002 7203→1",
		fmt.Sprintf("%s, 7203 → %d, pushes %v", ecShort(reply, 80), prog[7203], Names(pushes)), ecRes(reply) == 0 && prog[7203] >= 1)

	// 7206: guild donation
	reply, _ = ecCall(t, c, &protobuf.CS_60102{Type: ecU32(0)}, 0)
	user := reply.(*protobuf.SC_60103).GetUserInfo()
	t.Logf("guild user: %s", ecShort(reply, 200))
	if len(user.GetDonateTasks()) > 0 {
		reply, pushes = ecCall(t, c, &protobuf.CS_62002{Id: ecU32(user.GetDonateTasks()[0])}, 300*time.Millisecond)
		prog = ecProgress(pushes)
		ecCheck(t, "Daily 7206 (guild contribution)", fmt.Sprintf("CS_62002 id=%d", user.GetDonateTasks()[0]), "result 0 and SC_20002 7206→1",
			fmt.Sprintf("%s, 7206 → %d, pushes %v", ecShort(reply, 80), prog[7206], Names(pushes)), ecRes(reply) == 0 && prog[7206] >= 1)
	}

	// 7207: commission 30102 (2 ships of any type) with 2 ships outside fleets
	inFleet := map[uint32]bool{}
	for _, m := range ecAll[*protobuf.SC_12101](burst) {
		for _, g := range m.GetGroupList() {
			for _, id := range g.GetShipList() {
				inFleet[id] = true
			}
		}
	}
	busy := map[uint32]bool{}
	for _, m := range ecAll[*protobuf.SC_13002](burst) {
		for _, col := range m.GetCollectionList() {
			for _, id := range col.GetShipIdList() {
				busy[id] = true
			}
		}
		t.Logf("commissions offered: %d, max team %d", len(m.GetCollectionList()), m.GetMaxTeam())
	}
	// destroyers (template digits 2-3 "01") outside fleets and commissions
	var free []uint32
	for _, m := range ecAll[*protobuf.SC_12001](burst) {
		for _, s := range m.GetShiplist() {
			tid := fmt.Sprint(s.GetTemplateId())
			if !inFleet[s.GetId()] && !busy[s.GetId()] && len(tid) == 6 && tid[1:3] == "01" && s.GetLevel() >= 10 && len(free) < 6 {
				free = append(free, s.GetId())
			}
		}
	}
	commission := uint32(0)
	var tried []string
	for _, m := range ecAll[*protobuf.SC_13002](burst) {
		for _, col := range m.GetCollectionList() {
			if commission != 0 || col.GetFinishTime() != 0 {
				continue
			}
			for n := 1; n <= min(6, len(free)) && commission == 0; n++ {
				reply, pushes = ecCall(t, c, &protobuf.CS_13003{Id: col.Id, ShipIdList: free[:n]}, 300*time.Millisecond)
				if ecRes(reply) == 0 {
					commission = col.GetId()
				}
			}
			tried = append(tried, fmt.Sprintf("%d→%v", col.GetId(), commission != 0))
		}
	}
	t.Logf("commission tries: %v", tried)
	var finish uint32
	if p, ok := Find[*protobuf.SC_13011](pushes); ok && len(p.GetCollection()) > 0 {
		finish = p.GetCollection()[0].GetFinishTime()
	}
	ecCheck(t, "Commission: start", fmt.Sprintf("CS_13003 id=%d with free destroyers", commission), "result 0, SC_13011 with an end ≤5 s",
		fmt.Sprintf("%s, end in %d s, pushes %v", ecShort(reply, 80), int64(finish)-time.Now().Unix(), Names(pushes)), ecRes(reply) == 0 && finish > 0 && int64(finish)-time.Now().Unix() <= 5)
	reply, _ = ecCall(t, c, &protobuf.CS_13005{Id: ecU32(commission)}, 0)
	ecCheck(t, "Commission: finish early", "CS_13005 right away", "refusal", ecShort(reply, 80), ecRes(reply) != 0)
	time.Sleep(6 * time.Second)
	reply, pushes = ecCall(t, c, &protobuf.CS_13005{Id: ecU32(commission)}, 300*time.Millisecond)
	prog = ecProgress(pushes)
	var drops string
	if f, ok := reply.(*protobuf.SC_13006); ok {
		drops = fmt.Sprintf("exp %d cri %d drops %s new %d", f.GetExp(), f.GetIsCri(), ecDrops(f.GetDropList()), len(f.GetNewCollection()))
	}
	ecCheck(t, "Commission: finish (Daily 7207)", fmt.Sprintf("CS_13005 id=%d after 6 s", commission), "result 0, rewards and SC_20002 7207→1",
		fmt.Sprintf("result %d, %s, 7207 → %d, pushes %v", ecRes(reply), drops, prog[7207], Names(pushes)), ecRes(reply) == 0 && prog[7207] >= 1)
	reply, _ = ecCall(t, c, &protobuf.CS_13009{Type: ecU32(0)}, 0)
	ecNote(t, "Commissions: refresh", "CS_13009", "result 0", ecShort(reply, 120), map[bool]string{true: "OK", false: "FAIL"}[ecRes(reply) == 0])

	// 7209: research project
	if sc, ok := Find[*protobuf.SC_63000](burst); ok {
		t.Logf("research: %s", ecShort(sc, 500))
		var techID, refreshID uint32
		for _, q := range sc.GetQueue() {
			t.Logf("queue: %d time %d", q.GetId(), q.GetTime())
		}
		// stop what a previous run left running
		for _, r := range sc.GetRefreshList() {
			for _, tech := range r.GetTechnologys() {
				if tech.GetTime() > 0 {
					stop, _ := ecCall(t, c, &protobuf.CS_63005{TechId: tech.Id, RefreshId: r.Id}, 300*time.Millisecond)
					t.Logf("stopped running research %d: %s", tech.GetId(), ecShort(stop, 60))
				}
			}
		}
		// the first offer the server lets start (some need items or a task)
		var tried []string
		for _, r := range sc.GetRefreshList() {
			for _, tech := range r.GetTechnologys() {
				if techID != 0 {
					break
				}
				reply, pushes = ecCall(t, c, &protobuf.CS_63001{TechId: ecU32(tech.GetId()), RefreshId: ecU32(r.GetId())}, 300*time.Millisecond)
				tried = append(tried, fmt.Sprintf("%d→%d", tech.GetId(), ecRes(reply)))
				if ecRes(reply) == 0 {
					if _, condition := Find[*protobuf.SC_20003](pushes); condition {
						// a project with a condition task: stop it, try the next
						stop, _ := ecCall(t, c, &protobuf.CS_63005{TechId: ecU32(tech.GetId()), RefreshId: ecU32(r.GetId())}, 300*time.Millisecond)
						tried = append(tried, fmt.Sprintf("(with a task, stop: %d)", ecRes(stop)))
						continue
					}
					techID, refreshID = tech.GetId(), r.GetId()
					t.Logf("start research %d/%d: %s pushes %v", techID, refreshID, ecShort(reply, 120), Names(pushes))
				}
			}
		}
		ecNote(t, "Research: start", "CS_63001 with each offer", "some at 0 (those that ask for items or a task are refused)", fmt.Sprintf("%v", tried), map[bool]string{true: "OK", false: "FAIL"}[techID != 0])
		time.Sleep(6 * time.Second)
		reply, pushes = ecCall(t, c, &protobuf.CS_63003{TechId: ecU32(techID), RefreshId: ecU32(refreshID)}, 300*time.Millisecond)
		prog = ecProgress(pushes)
		ecCheck(t, "Research (Daily 7209)", fmt.Sprintf("CS_63001 + CS_63003 tech=%d refresh=%d", techID, refreshID), "result 0 and 7209→1",
			fmt.Sprintf("%s, 7209 → %d, pushes %v", ecShort(reply, 150), prog[7209], Names(pushes)), ecRes(reply) == 0 && prog[7209] >= 1)
	}

	// claim what is done
	c.Close()
	c, burst = econCmd1(t)
	tasks = ecTaskList(burst)
	t.Logf("relogin dailies: %s", ecDailyState(tasks))
	var ready []uint32
	for _, id := range ecDailies {
		if task, ok := tasks[id]; ok && task.GetSubmitTime() == 0 && task.GetProgress() >= 1 && id != 7201 {
			ready = append(ready, id)
		}
	}
	if len(ready) > 0 {
		reply, pushes = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(ready[0])}, 300*time.Millisecond)
		ecCheck(t, "Claim daily", fmt.Sprintf("CS_20005 id=%d", ready[0]), "result 0 with a reward",
			fmt.Sprintf("%s pushes %v", ecShort(reply, 200), Names(pushes)), ecRes(reply) == 0)
		reply, _ = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(ready[0])}, 0)
		ecCheck(t, "Claim a daily twice", fmt.Sprintf("CS_20005 id=%d again", ready[0]), "refusal", ecShort(reply, 80), ecRes(reply) != 0)
	}
	for _, id := range ecDailies {
		if task, ok := tasks[id]; ok && task.GetSubmitTime() == 0 && task.GetProgress() == 0 {
			reply, _ = ecCall(t, c, &protobuf.CS_20005{Id: ecU32(id)}, 0)
			ecCheck(t, "Claim an unmet daily", fmt.Sprintf("CS_20005 id=%d (progress 0)", id), "refusal", ecShort(reply, 80), ecRes(reply) != 0)
			break
		}
	}
	if len(ready) > 1 {
		reply, pushes = ecCall(t, c, &protobuf.CS_20011{IdList: ready[1:]}, 300*time.Millisecond)
		got := reply.(*protobuf.SC_20012)
		ecCheck(t, "Claim all (claim-all)", fmt.Sprintf("CS_20011 %v", ready[1:]), "the same ids in SC_20012 with rewards",
			fmt.Sprintf("ids %v, rewards %s, pushes %v", got.GetIdList(), ecDrops(got.GetAwardList()), Names(pushes)), len(got.GetIdList()) == len(ready)-1)
	}

	// the combat ones (7204 daily challenge, 7205 hard, 7208 exercise and 7201 if open) set done in the COPY
	c.Close()
	conn := ecSQL(t)
	for _, id := range []uint32{7201, 7204, 7205, 7208, 7203, 7206, 7207, 7209} {
		if _, err := conn.Exec("UPDATE commander_tasks SET progress = (CASE task_id WHEN 7201 THEN 3 ELSE 1 END) WHERE commander_id = 1 AND task_id = ? AND submit_time = 0", id); err != nil {
			t.Fatal(err)
		}
	}
	c, burst = econCmd1(t)
	tasks = ecTaskList(burst)
	t.Logf("after DB set: %s", ecDailyState(tasks))
	var open []uint32
	for _, id := range ecDailies {
		if task, ok := tasks[id]; ok && task.GetSubmitTime() == 0 {
			open = append(open, id)
		}
	}
	reply, pushes = ecCall(t, c, &protobuf.CS_20011{IdList: open}, 800*time.Millisecond)
	got := reply.(*protobuf.SC_20012)
	removed, _ := Find[*protobuf.SC_20004](pushes)
	added, _ := Find[*protobuf.SC_20003](pushes)
	var addedIDs []uint32
	if added != nil {
		for _, a := range added.GetInfo() {
			addedIDs = append(addedIDs, a.GetId())
		}
	}
	slices.Sort(addedIDs)
	// the dailies come back at the day's change, as the official game's
	// (the local layer's renewal on claiming the 9 is off)
	ecCheck(t, "Dailies: claiming the 9", fmt.Sprintf("CS_20011 %v (the missing ones)", open), "SC_20012 with them, no new dailies until the day changes",
		fmt.Sprintf("claimed %v; pushes %v; SC_20004 %v; SC_20003 %v", got.GetIdList(), Names(pushes), removed.GetIdList(), addedIDs),
		len(got.GetIdList()) == len(open) && len(addedIDs) == 0)
	c.Close()
	c, burst = econCmd1(t)
	tasks = ecTaskList(burst)
	ecCheck(t, "Dailies: state after claiming (relogin)", "login", "none open again before the day changes",
		ecDailyState(tasks), tasks[7203] == nil || tasks[7203].GetSubmitTime() != 0)

	// handbook (commander manual) task 23069 on cmd1 (already claimed live)
	if task, ok := tasks[23069]; ok {
		t.Logf("23069 on cmd1: %v", task)
	} else {
		t.Logf("23069 not in cmd1's open task list")
	}
}
