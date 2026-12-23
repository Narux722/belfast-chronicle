package game

// What a minigame stage gives when the client tables don't say (motor). A
// hub's stages pay what mini_game.simple_config_data lists (miniGameStages);
// some games leave it empty because the official server held the rewards:
// the Lantern Quiz (LanternFestivalView, one question a day) gives two
// things each day. Their rewards come from the wiki (EN, the "Lantern
// Festival" page, one table a year) in data/<region>/server/
// minigame_stage_drops.json:
//
//	{"games": {"<mini_game id>": [[[type, id, count], ...], ...]},
//	 "hubs": {"<mini_game_hub id>": the same, for one run of a game that ran again}}
//
// one list per stage, day 1 first (an empty one gives nothing). The random items go as the client's
// Mystery items of the same tier, drawn when given (mysterydrops.go).

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const miniGameStageDropsFile = "minigame_stage_drops.json"

// miniGameDrops are the stage rewards by mini_game id and, over them, by
// mini_game_hub id.
type miniGameDrops struct{ games, hubs map[uint32][][][]uint32 }

var miniGameStageDrops = sync.OnceValue(func() miniGameDrops {
	raw, err := gamedata.ServerFile(miniGameStageDropsFile)
	if err != nil || raw == nil {
		return miniGameDrops{}
	}
	var file struct {
		Games map[string][][][]uint32 `json:"games"`
		Hubs  map[string][][][]uint32 `json:"hubs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("MiniGame").Warn(fmt.Sprintf("%s: %v (its stages give nothing)", miniGameStageDropsFile, err))
		return miniGameDrops{}
	}
	byID := func(lists map[string][][][]uint32) map[uint32][][][]uint32 {
		out := map[uint32][][][]uint32{}
		for key, stages := range lists {
			if id, err := strconv.ParseUint(key, 10, 32); err == nil {
				out[uint32(id)] = stages
			}
		}
		return out
	}
	return miniGameDrops{games: byID(file.Games), hubs: byID(file.Hubs)}
})

// miniGameServerStage is what stage n (0 first) of a hub gives from
// minigame_stage_drops.json, for a hub whose games list no stage rewards.
func miniGameServerStage(hub miniGameHubConfig, n uint32) ([]*protobuf.DROPINFO, bool) {
	stages, ok := miniGameStageDrops().hubs[hub.ID]
	for _, id := range hub.games {
		if ok {
			break
		}
		stages, ok = miniGameStageDrops().games[id]
	}
	if int(n) >= len(stages) {
		return nil, false
	}
	return resolveMysteryDrops(configDrops(stages[n])), true
}

// miniGameKeyItems are the items that are the tickets of a hub without daily
// ones (reborn_times 0), by the hub's activity: the Info Pts of
// Darkness Within Dawn (60234, of 4263), four or six a mission, "1 key is one
// grid" [client: item_virtual_data_statistics, virtual_type 99 and link_id;
// DecodeMiniGameView, which opens a grid per ticket left; wiki EN, Darkness
// Within Dawn].
var miniGameKeyItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	items := map[uint32]uint32{}
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == 99 && row.LinkID != 0 && (items[row.LinkID] == 0 || id < items[row.LinkID]) {
			items[row.LinkID] = id
		}
	}
	return items
})
