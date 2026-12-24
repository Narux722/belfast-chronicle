package gamedata

// The server content that comes with the code: <region>/server/<name> files the
// engine reads, each made for this version of it. One that is missing isn't an
// error by itself (a region may have none, see ServerFile): what it holds is
// simply not there. In a folder kept from an earlier version that is a mistake
// nothing else tells: the server starts, and stages and pages have less than they
// should.

import (
	"errors"
	"io/fs"
	"os"
)

// serverContent are those files. A new one the engine reads goes here
// (TestEngine_Data_ServerContentListed).
var serverContent = []string{
	"activity_boss_drops.json",
	"battle_exp.json",
	"boss_single_drops.json",
	"boss_single_variable_drops.json",
	"build_times.json",
	"build_times.wiki.json",
	"cattery_play_awards.json",
	"coloring_awards.json",
	"companion_trust.json",
	"daily_awards.json",
	"daily_games.json",
	"drop_packs.json",
	"event_pt_drops.json",
	"island_tech_awards.json",
	"juus_option_replies.json",
	"juus_option_replies.wiki.json",
	"juus_posts.txtpb",
	"juus_posts.wiki.txtpb",
	"login_awards.json",
	"love_letters.json",
	"map_events.json",
	"map_spawns.json",
	"meowfficer_battle_exp.json",
	"meowfficer_talents.json",
	"meowfficer_times.json",
	"minigame_stage_drops.json",
	"new_commander.json",
	"new_educate_outcomes.json",
	"pay_data_display.json",
	"puzzle_clues.json",
	"single_event_awards.json",
	"task_awards.json",
	"world_port_pools.json",
	"world_record_files.json",
	"zuma_drops.json",
}

// MissingServerContent are the files of serverContent the region's folder
// lacks while it has most of them: a folder of an earlier version. A region
// with little or no content of its own lacks nothing.
func MissingServerContent() []string {
	var missing []string
	for _, name := range serverContent {
		if _, err := os.Stat(ServerFilePath(name)); errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, name)
		}
	}
	if len(missing) > len(serverContent)/2 {
		return nil
	}
	return missing
}
