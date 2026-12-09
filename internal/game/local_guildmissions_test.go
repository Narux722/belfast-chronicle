//go:build !core

package game

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// missionAlmostComplete creates a guild with the commander as leader and
// weekly mission 12 (Guild Operation III, personal task 70033) at max_num -
// 1, and claims the personal task: the completion that finishes it. Returns
// the claim's notices and the logistics as they were left.
func missionAlmostComplete(t *testing.T) (*Game, db.Commander, *guildNotices, db.GuildLogistic) {
	t.Helper()
	game := newGame(t)
	now := serverNow()
	c := newTestCommander(t, game.DB, now)
	mission, ok := guildMissions[12]
	if !ok || taskConfigs[mission.TaskID].Type != taskTypeGuildWeekly {
		t.Fatalf("no mission 12 or its personal task %d", mission.TaskID)
	}
	ctx := context.Background()
	var guildID uint32
	err := game.DB.InTx(ctx, func(q *db.Queries) error {
		var err error
		if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())}); err != nil {
			return err
		}
		if err := q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: guildID, Duty: guildDutyCommander, JoinTime: uint32(now.Unix())}); err != nil {
			return err
		}
		if err := q.CreateGuildLogistics(ctx, guildID); err != nil {
			return err
		}
		return q.SetGuildWeeklyTask(ctx, db.SetGuildWeeklyTaskParams{
			WeeklyTaskID: 12, WeeklyTaskProgress: mission.MaxNum - 1, WeeklyTaskWeek: guildWeek(now), GuildID: guildID,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	var notices *guildNotices
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, n, err := game.guildTaskClaimed(tx, mission.TaskID, taskConfigs[mission.TaskID])
		notices = n
		return err
	})
	logistics, err := guildLogistics(ctx, game.DB.Queries, guildID)
	if err != nil {
		t.Fatal(err)
	}
	return game, c, notices, logistics
}

func withoutMission(notices *guildNotices) bool {
	for _, msg := range notices.everyone {
		if push, ok := msg.(*protobuf.SC_62004); ok && push.GetThisWeeklyTasks().GetId() == 0 {
			return true
		}
	}
	return false
}

// TestEngine_Guild_WeeklyMissionComplete: like the official game, the
// completed mission stays (100/100, "Mission Complete") until Monday; the
// leader cannot pick another that week.
func TestEngine_Guild_WeeklyMissionComplete(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"guild_missions.json": absent}) {
		return
	}
	game, c, notices, logistics := missionAlmostComplete(t)
	if logistics.WeeklyTaskID != 12 || logistics.WeeklyTaskProgress != guildMissions[12].MaxNum {
		t.Fatalf("logistics %+v: mission 12 complete was expected", logistics)
	}
	if withoutMission(notices) {
		t.Fatal("an empty mission was notified without guild_missions.json")
	}
	client := fakeClient(c.ID)
	if err := game.handleGuildSelectWeeklyTask(client, &protobuf.CS_62013{Id: proto.Uint32(4)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_62014](t, client, 62014).GetResult(); r == 0 {
		t.Fatal("another mission was picked the same week")
	}
}

// TestLocal_Guild_WeeklyNewMission: with new_mission_when_done, on
// completion the mission is cleared, the members receive SC_62004 without a
// mission and the leader picks another the same week.
func TestLocal_Guild_WeeklyNewMission(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"guild_missions.json": text(`{"enabled": true, "new_mission_when_done": true}`)}) {
		return
	}
	game, c, notices, logistics := missionAlmostComplete(t)
	if logistics.WeeklyTaskID != 0 || logistics.WeeklyTaskProgress != 0 {
		t.Fatalf("logistics %+v: the mission cleared was expected", logistics)
	}
	if !withoutMission(notices) {
		t.Fatal("the empty mission was not notified (SC_62004)")
	}
	client := fakeClient(c.ID)
	if err := game.handleGuildSelectWeeklyTask(client, &protobuf.CS_62013{Id: proto.Uint32(4)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_62014](t, client, 62014).GetResult(); r != 0 {
		t.Fatalf("picking the next mission: result %d", r)
	}
}
