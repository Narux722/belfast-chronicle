package e2e

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// gShips are commander 1's level 100 ships (ids), for fleets.
var gShips = []uint32{57, 59, 816, 883, 993, 994, 1081, 1093, 1156, 1254, 1542, 1569, 1678, 1772, 1998, 2000, 2001, 2003, 2004, 2006, 2007, 2008, 2009, 2010}

// gBossStage reads guild_boss_event: boss id -> stage (expedition_id[0]).
func gBossStage(t *testing.T, boss uint32) uint32 {
	raw, err := os.ReadFile("../../data/EN/ShareCfg/guild_boss_event.json")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]struct {
		Expedition []json.RawMessage `json:"expedition_id"`
	}{}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	row := rows[strconv.Itoa(int(boss))]
	if len(row.Expedition) == 0 {
		return 0
	}
	stage, _ := strconv.Atoi(string(row.Expedition[0]))
	return uint32(stage)
}

func gOperation(t *testing.T, c *Client) *protobuf.CURRENT_OPERATION {
	reply, _ := gCall(t, c, &protobuf.CS_61005{Type: proto.Uint32(0)}, 200*time.Millisecond, 2500)
	if op, ok := reply.(*protobuf.SC_61006); ok && op.GetResult() == 0 {
		return op.GetOperation()
	}
	return nil
}

// TestGuildOpStart: start an operation, join, dispatch through the missions
// until the boss shows up (fast timers: missions done in <=5s).
func TestGuildOpStart(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	if gOperation(t, c) == nil {
		chapter := uint32(4)
		if v := os.Getenv("E2E_OP"); v != "" {
			n, _ := strconv.Atoi(v)
			chapter = uint32(n)
		}
		gCall(t, c, &protobuf.CS_61001{ChapterId: proto.Uint32(chapter)}, 500*time.Millisecond, 0)
		gCall(t, c, &protobuf.CS_61001{ChapterId: proto.Uint32(chapter)}, 300*time.Millisecond, 0) // second: refused
	}
	gCall(t, c, &protobuf.CS_61031{Type: proto.Uint32(0)}, 300*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61031{Type: proto.Uint32(0)}, 300*time.Millisecond, 0) // again: refused
	next := 0
	for round := 0; round < 14; round++ {
		op := gOperation(t, c)
		if op == nil {
			t.Fatal("no operation")
		}
		if op.GetBossEvent() != nil {
			t.Logf("boss up: %s", gText(op.GetBossEvent(), 0))
			break
		}
		finished := map[uint32]bool{}
		for _, done := range op.GetCompletedEvents() {
			finished[done.GetPosition()] = true
		}
		sent := false
		for _, ev := range op.GetBaseEvents() {
			if ev.GetPosition() > 1 && !finished[ev.GetPosition()-1] {
				continue
			}
			mine := len(ev.GetPersonship()) > 0
			others := map[uint32]int{}
			for _, s := range ev.GetShipinevent() {
				others[s.GetUserId()]++
			}
			t.Logf("mission %d pos %d eff %d start %d complete %d ships by user %v mine %v nodes %d",
				ev.GetEventId(), ev.GetPosition(), ev.GetEfficiency(), ev.GetStartTime(), ev.GetCompleteTime(), others, mine, len(ev.GetEventnodes()))
			if mine || next+4 > len(gShips) {
				continue
			}
			ids := gShips[next : next+4]
			next += 4
			gCall(t, c, &protobuf.CS_61007{EventTid: proto.Uint32(ev.GetEventId()), ShipIds: ids}, 300*time.Millisecond, 0)
			sent = true
		}
		if !sent {
			t.Logf("round %d: nothing to dispatch", round)
		}
		time.Sleep(6 * time.Second)
		if next+4 > len(gShips) {
			next = 0 // missions done free the ships
		}
	}
	reply, _ := gCall(t, c, &protobuf.CS_61017{Index: proto.Uint32(0)}, 300*time.Millisecond, 3000)
	var unlocked []uint32
	if reps, ok := reply.(*protobuf.SC_61018); ok {
		for _, r := range reps.GetReports() {
			if r.GetStatus() == 1 {
				unlocked = append(unlocked, r.GetId())
			}
		}
	}
	if len(unlocked) > 0 {
		gCall(t, c, &protobuf.CS_61019{Ids: unlocked}, 300*time.Millisecond, 1500)
		gCall(t, c, &protobuf.CS_61019{Ids: unlocked}, 300*time.Millisecond, 0) // twice: refused
	}
	gCall(t, c, &protobuf.CS_61025{Perf: []*protobuf.EVENT_PERFORMANCE{}}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61027{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61029{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
}

// TestGuildBoss: boss fleets, a boss battle (CS_40001/40003 system 5),
// ranks, reports.
func TestGuildBoss(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	op := gOperation(t, c)
	if op == nil || op.GetBossEvent() == nil {
		t.Fatal("no boss up")
	}
	boss := op.GetBossEvent()
	stage := gBossStage(t, boss.GetBossId())
	t.Logf("boss %d stage %d hp %d damage %d (%.1f%%)", boss.GetBossId(), stage, boss.GetHp(), boss.GetDamage(), 100*float64(boss.GetDamage())/float64(boss.GetHp()))
	gCall(t, c, &protobuf.CS_61029{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	fleet := []uint32{57, 59, 816, 883, 993, 994}
	var cells []*protobuf.TEAM_CELL
	for _, id := range fleet {
		cells = append(cells, &protobuf.TEAM_CELL{UserId: proto.Uint32(1), ShipId: proto.Uint32(id)})
	}
	gCall(t, c, &protobuf.CS_61013{Fleet: []*protobuf.BOSSEVENTFLEET{{FleetId: proto.Uint32(1), Ships: cells}}}, 200*time.Millisecond, 0)
	// a bot's ship as support: refused (bots lend none)
	gCall(t, c, &protobuf.CS_61013{Fleet: []*protobuf.BOSSEVENTFLEET{{FleetId: proto.Uint32(1), Ships: append(cells[:5:5],
		&protobuf.TEAM_CELL{UserId: proto.Uint32(1100000001), ShipId: proto.Uint32(2100100110)})}}}, 200*time.Millisecond, 0)
	start, _ := gCall(t, c, &protobuf.CS_40001{System: proto.Uint32(5), Data: proto.Uint32(stage), ShipIdList: fleet}, 300*time.Millisecond, 0)
	key := uint32(0)
	if s, ok := start.(*protobuf.SC_40002); ok {
		key = s.GetKey()
	}
	damage := boss.GetHp() - boss.GetDamage()
	if v := os.Getenv("E2E_BOSS_DAMAGE"); v != "" {
		n, _ := strconv.Atoi(v)
		damage = uint32(n)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(damage / 6), HpRest: proto.Uint32(10000)})
	}
	gCall(t, c, &protobuf.CS_40003{System: proto.Uint32(5), Data: proto.Uint32(stage), Key: proto.Uint32(key), Score: proto.Uint32(1),
		Statistics: stats, EnemyInfo: []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(stage), DamageTaken: proto.Uint32(damage), TotalHp: proto.Uint32(boss.GetHp())}},
		TotalTime: proto.Uint32(60)}, 500*time.Millisecond, 1500)
	gCall(t, c, &protobuf.CS_40001{System: proto.Uint32(5), Data: proto.Uint32(stage), ShipIdList: fleet}, 300*time.Millisecond, 0) // second today
	gCall(t, c, &protobuf.CS_61029{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61027{Type: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gOperation(t, c)
	reply, _ := gCall(t, c, &protobuf.CS_61017{Index: proto.Uint32(0)}, 300*time.Millisecond, 3000)
	if reps, ok := reply.(*protobuf.SC_61018); ok {
		for _, r := range reps.GetReports() {
			if r.GetEventType() == 2 {
				gCall(t, c, &protobuf.CS_61037{Id: proto.Uint32(r.GetId())}, 200*time.Millisecond, 0)
				if r.GetStatus() == 1 {
					gCall(t, c, &protobuf.CS_61019{Ids: []uint32{r.GetId()}}, 300*time.Millisecond, 0)
				}
			}
		}
	}
	g, _ := gCallAs(t, c, &protobuf.CS_60037{Type: proto.Uint32(0)}, "SC_60000", 300*time.Millisecond, 0)
	_ = g
}

// TestGuildAssault: assault (support) fleet, recommendations.
func TestGuildAssault(t *testing.T) {
	c := gLogin1(t)
	defer c.Close()
	gCall(t, c, &protobuf.CS_61003{ShipIds: []*protobuf.SHIPID_POS{{Pos: proto.Uint32(1), ShipId: proto.Uint32(1772)}, {Pos: proto.Uint32(2), ShipId: proto.Uint32(2000)}}}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61003{ShipIds: []*protobuf.SHIPID_POS{{Pos: proto.Uint32(1), ShipId: proto.Uint32(2001)}}}, 200*time.Millisecond, 0) // cooldown: refused
	gCall(t, c, &protobuf.CS_61009{Type: proto.Uint32(0)}, 200*time.Millisecond, 400)
	gCall(t, c, &protobuf.CS_61011{Type: proto.Uint32(0)}, 200*time.Millisecond, 400)
	gCall(t, c, &protobuf.CS_61033{RecommendUid: proto.Uint32(1), RecommendShipid: proto.Uint32(1772), Cmd: proto.Uint32(0)}, 200*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61033{RecommendUid: proto.Uint32(1100000001), RecommendShipid: proto.Uint32(2100100110), Cmd: proto.Uint32(0)}, 200*time.Millisecond, 0) // a bot's: refused
	gCall(t, c, &protobuf.CS_61035{Type: proto.Uint32(0)}, 200*time.Millisecond, 400)
}
