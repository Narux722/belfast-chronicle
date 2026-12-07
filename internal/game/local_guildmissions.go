//go:build !core

package game

// A new weekly guild mission as soon as one is done (local).
// Officially a guild has one mission a week: its master picks it
// (CS_62013), the members' completions count up to guild_mission_template
// max_num (100), and the client shows it done (GuildTask STATE_FINISHED,
// "Mission Complete") until monday_0clock + 7 days, when GuildTask:getState
// turns STATE_EMPTY and GuildProxy's day call drops the personal task. The
// guild bots finish it in about a day (mission_completions_per_day x count).
// With data/EN/server/guild_missions.json
//
//	{"enabled": true, "new_mission_when_done": true}
//
// a mission is cleared as soon as it is done: the members get SC_62004
// without a mission (GuildTask id 0: STATE_EMPTY, the master's "select"
// button; GuildProxy also clears its weekly task flag) and the master picks
// the next one the same week (handleGuildSelectWeeklyTask: activeGuildMission
// finds none). The guild coins of the personal task stay once a week
// (guildTaskClaimed): the client shows the personal award again after
// SC_62004, but a second claim that week brings none.

import (
	"fmt"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildMissionsRepeat is guild_missions.json's new_mission_when_done (off
// without the file), read the first time a weekly mission is done.
var guildMissionsRepeat = sync.OnceValue(func() bool {
	raw, err := gamedata.ServerFile("guild_missions.json")
	if err != nil || raw == nil {
		return false
	}
	file := struct {
		Enabled bool `json:"enabled"`
		Repeat  bool `json:"new_mission_when_done"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("GuildMissions").Warn(fmt.Sprintf("guild_missions.json: %v (off)", err))
		return false
	}
	on := file.Enabled && file.Repeat
	logger.WithFields("GuildMissions").Info(fmt.Sprintf("a new weekly mission as soon as one is done: %v", on))
	return on
})

// noGuildMission is SC_62004 without a mission (GuildTask STATE_EMPTY).
func noGuildMission() *protobuf.SC_62004 {
	return &protobuf.SC_62004{ThisWeeklyTasks: &protobuf.WEEKLY_TASK{
		Id: proto.Uint32(0), Progress: proto.Uint32(0), Monday_0Clock: proto.Uint32(0),
	}}
}

// localGuildMissionDone clears a weekly mission whose progress just reached
// max_num (guildTaskClaimed's hook), the members told with the claim.
func (tx *Tx) localGuildMissionDone(guildID uint32, logistics db.GuildLogistic, notices *guildNotices) error {
	if !guildMissionsRepeat() {
		return nil
	}
	if err := tx.SetGuildWeeklyTask(tx.ctx, db.SetGuildWeeklyTaskParams{
		WeeklyTaskID: 0, WeeklyTaskProgress: 0, WeeklyTaskWeek: logistics.WeeklyTaskWeek, GuildID: guildID,
	}); err != nil {
		return err
	}
	notices.everyone = append(notices.everyone, noGuildMission())
	return nil
}

// missionDone is the same for a bot's completion (missionCompletion): the
// tick saves the cleared mission (saveLogistics) and pushes SC_62004.
func (t *guildBotsTick) missionDone() {
	if !guildMissionsRepeat() {
		return
	}
	t.logistics.WeeklyTaskID, t.logistics.WeeklyTaskProgress = 0, 0
	t.pushes = append(t.pushes, noGuildMission())
	t.done["weekly mission cleared for a new one"]++
}

// The layer comes in through the engine's extension points.
func init() {
	guildMissionDoneExt = (*Tx).localGuildMissionDone
}
