package game

// What a minigame stage gives when the client tables don't say (motor). A
// hub's stages pay what mini_game.simple_config_data lists (miniGameStages);
// some games leave it empty because the official server held the rewards:
// the Lantern Quiz (LanternFestivalView, one question a day) gives two
// things each day. Their rewards come from the wiki (EN, the "Lantern
// Festival" page, one table a year) in data/<region>/server/
// minigame_stage_drops.json:
//
//	{"games": {"<mini_game id>": [[[type, id, count], ...], ...]}}
//
// one list per stage, day 1 first. The random items go as the client's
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

// miniGameStageDrops are the stage rewards by mini_game id.
var miniGameStageDrops = sync.OnceValue(func() map[uint32][][][]uint32 {
	raw, err := gamedata.ServerFile(miniGameStageDropsFile)
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Games map[string][][][]uint32 `json:"games"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("MiniGame").Warn(fmt.Sprintf("%s: %v (its stages give nothing)", miniGameStageDropsFile, err))
		return nil
	}
	games := map[uint32][][][]uint32{}
	for key, stages := range file.Games {
		id, err := strconv.ParseUint(key, 10, 32)
		if err != nil {
			continue
		}
		games[uint32(id)] = stages
	}
	return games
})

// miniGameServerStage is what stage n (0 first) of a hub gives from
// minigame_stage_drops.json, for a hub whose games list no stage rewards.
func miniGameServerStage(hub miniGameHubConfig, n uint32) ([]*protobuf.DROPINFO, bool) {
	for _, id := range hub.games {
		stages, ok := miniGameStageDrops()[id]
		if !ok {
			continue
		}
		if int(n) >= len(stages) {
			return nil, false
		}
		return resolveMysteryDrops(configDrops(stages[n])), true
	}
	return nil, false
}
