package e2e

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestGuildLiveBoss replays the client's boss flow on a copy of the live
// state (operation 1, boss 90002 up): the guild load burst GuildProxy sends,
// the event page, the boss page, the formation (CS_61011, CS_61013), the
// battle (CS_40001 / CS_40003 system 5) as BattleGateGuild builds them.
// E2E_FLEET: comma-separated ship ids (main fleet), default 6 level-100 ships.
func TestGuildLiveBoss(t *testing.T) {
	c := gLogin1(t) // CS_60037 -> SC_60000
	defer c.Close()
	// GuildProxy on a new guild
	gCall(t, c, &protobuf.CS_60100{Count: proto.Uint32(100)}, 100*time.Millisecond, 150)
	gCall(t, c, &protobuf.CS_60102{Type: proto.Uint32(0)}, 100*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_61009{Type: proto.Uint32(0)}, 100*time.Millisecond, 300)
	gCall(t, c, &protobuf.CS_61011{Type: proto.Uint32(0)}, 100*time.Millisecond, 300)
	op := gOperation(t, c)
	if op == nil {
		t.Fatal("no operation")
	}
	t.Logf("is_participant %d daily_count %d join_times %d fleets %s boss %s",
		op.GetIsParticipant(), op.GetDailyCount(), op.GetJoinTimes(), gText(&protobuf.CURRENT_OPERATION{Fleets: op.GetFleets()}, 0), gText(op.GetBossEvent(), 0))
	gCall(t, c, &protobuf.CS_60003{Id: proto.Uint32(100001)}, 100*time.Millisecond, 100)
	// event page
	gCall(t, c, &protobuf.CS_61017{Index: proto.Uint32(0)}, 100*time.Millisecond, 400)
	gCall(t, c, &protobuf.CS_61027{Type: proto.Uint32(0)}, 100*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61029{Type: proto.Uint32(0)}, 100*time.Millisecond, 0)
	// formation page: assault fleets again, then the save
	gCall(t, c, &protobuf.CS_61011{Type: proto.Uint32(0)}, 100*time.Millisecond, 200)
	fleet := []uint32{57, 59, 816, 883, 993, 994}
	if v := os.Getenv("E2E_FLEET"); v != "" {
		fleet = nil
		for _, s := range strings.Split(v, ",") {
			n, _ := strconv.Atoi(strings.TrimSpace(s))
			fleet = append(fleet, uint32(n))
		}
	}
	var cells []*protobuf.TEAM_CELL
	for _, id := range fleet {
		cells = append(cells, &protobuf.TEAM_CELL{UserId: proto.Uint32(1), ShipId: proto.Uint32(id)})
	}
	// as GuildUpdateBossMissionFleetCommand sends it: both fleets when edited,
	// commanders an empty list
	gCall(t, c, &protobuf.CS_61013{Fleet: []*protobuf.BOSSEVENTFLEET{
		{FleetId: proto.Uint32(1), Ships: cells, Commanders: []*protobuf.COMMANDERSINFO{}},
	}}, 200*time.Millisecond, 0)
	op = gOperation(t, c)
	t.Logf("after save: fleets %s", gText(&protobuf.CURRENT_OPERATION{Fleets: op.GetFleets()}, 0))
	boss := op.GetBossEvent()
	stage := gBossStage(t, boss.GetBossId())
	// BattleGateGuild.Entrance: ship_id_list = GetMyShipIds (both fleets),
	// data = stage, data2 = nil, other_ship_id_list = support ships
	start, _ := gCall(t, c, &protobuf.CS_40001{System: proto.Uint32(5), ShipIdList: fleet, Data: proto.Uint32(stage), OtherShipIdList: []*protobuf.OTHERSHIPID{}}, 300*time.Millisecond, 400)
	s, ok := start.(*protobuf.SC_40002)
	if !ok || s.GetResult() != 0 {
		t.Fatalf("FALLA: CS_40001 refused: %s", gText(start, 0))
	}
	if os.Getenv("E2E_FINISH") == "" {
		return
	}
	damage := uint32(100000)
	if v := os.Getenv("E2E_BOSS_DAMAGE"); v != "" {
		n, _ := strconv.Atoi(v)
		damage = uint32(n)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(damage / uint32(len(fleet))), HpRest: proto.Uint32(5000), ShipGearScore: proto.Uint32(100)})
	}
	gCall(t, c, &protobuf.CS_40003{System: proto.Uint32(5), Data: proto.Uint32(stage), Key: proto.Uint32(s.GetKey()), Score: proto.Uint32(4),
		Statistics: stats, Otherstatistics: []*protobuf.STATISTICSINFO{}, KillIdList: []uint32{},
		EnemyInfo:  []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(stage), DamageTaken: proto.Uint32(damage), TotalHp: proto.Uint32(boss.GetHp())}},
		TotalTime:  proto.Uint32(90), BotPercentage: proto.Uint32(0), ExtraParam: proto.Uint32(30000), CommanderIdList: []uint32{}}, 500*time.Millisecond, 1500)
	gCall(t, c, &protobuf.CS_61027{Type: proto.Uint32(0)}, 100*time.Millisecond, 0)
	gCall(t, c, &protobuf.CS_61029{Type: proto.Uint32(0)}, 100*time.Millisecond, 0)
	gOperation(t, c)
	gCall(t, c, &protobuf.CS_61017{Index: proto.Uint32(0)}, 100*time.Millisecond, 600)
}
