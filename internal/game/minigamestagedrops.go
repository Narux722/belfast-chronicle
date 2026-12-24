package game

// What a minigame gives when the client tables don't say (motor). A
// hub's stages pay what mini_game.simple_config_data lists (miniGameStages);
// some games leave it empty because the official server held the rewards:
// the Lantern Quiz (LanternFestivalView, one question a day) gives two
// things each day. Their rewards come from the wiki (EN, the "Lantern
// Festival" page, one table a year) in data/<region>/server/
// minigame_stage_drops.json:
//
//	{"games": {"<mini_game id>": [[[type, id, count], ...], ...]},
//	 "hubs": {"<mini_game_hub id>": the same, for one run of a game that ran again},
//	 "finals": {"<mini_game_hub id>": [[type, id, count], ...]},
//	 "tiers": {"<mini_game_hub id>": [[[type, id, count], ...], ...]}}
//
// one list per stage, day 1 first (an empty one gives nothing). The random items go as the client's
// Mystery items of the same tier, drawn when given (mysterydrops.go).
//
//   - A hub's list goes before the client's: a game that ran again keeps in the
//     client the list of its last run, and some have one that isn't theirs.
//   - finals is the final reward (CMD_ULTIMATE) where the client's row has a
//     stand-in or another run's, an empty one when the rounds already gave it all.
//   - tiers is what a round gives by how well it went, best first: the client
//     sends the tier in args1[1] when it completes it.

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

var errMiniGameFinal = refusal{"what the mini-game gives at the end isn't known", resultFailed}

// miniGameDrops are the stage rewards by mini_game id and, over them, by
// mini_game_hub id; and the final rewards and the ones of each tier, by hub.
type miniGameDrops struct {
	games, hubs, tiers map[uint32][][][]uint32
	finals             map[uint32][][]uint32
}

var miniGameStageDrops = sync.OnceValue(func() miniGameDrops {
	raw, err := gamedata.ServerFile(miniGameStageDropsFile)
	if err != nil || raw == nil {
		return miniGameDrops{}
	}
	var file struct {
		Games  map[string][][][]uint32 `json:"games"`
		Hubs   map[string][][][]uint32 `json:"hubs"`
		Tiers  map[string][][][]uint32 `json:"tiers"`
		Finals map[uint32][][]uint32   `json:"finals"`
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
	return miniGameDrops{games: byID(file.Games), hubs: byID(file.Hubs), tiers: byID(file.Tiers), finals: file.Finals}
})

// miniGameRound is what round n (0 first) of a hub gives, args the ones of its
// CMD_COMPLETE: the file's for the hub, else the client's list, else the file's
// for the game; and, on top, what its tier does.
func miniGameRound(hub miniGameHubConfig, args []uint32, n uint32) []*protobuf.DROPINFO {
	drops := miniGameTierDrops(hub, argAt(args, 0))
	stages := miniGameStages(hub, args)
	if _, ok := miniGameStageDrops().hubs[hub.ID]; !ok && len(stages) > 0 {
		if int(n) < len(stages) {
			drops = append(drops, configDrops(stages[n:n+1])...)
		}
		return drops
	}
	given, _ := miniGameServerStage(hub, n)
	return append(drops, given...)
}

// miniGameTierDrops is what the tier a round reached gives, 1 the best. The
// client's screens send none, or one past the last, for the worst.
func miniGameTierDrops(hub miniGameHubConfig, tier uint32) []*protobuf.DROPINFO {
	tiers := miniGameStageDrops().tiers[hub.ID]
	if len(tiers) == 0 {
		return nil
	}
	if tier == 0 || int(tier) > len(tiers) {
		tier = uint32(len(tiers))
	}
	return configDrops(tiers[tier-1])
}

// miniGameFinal is a hub's final reward, false when it isn't known: the row
// names one of the official server's (reward) and shows a stand-in.
//
// The client's row has it in reward_display, also when reward is 0 (Fushun's
// Adventure: "after the 7 stages, the character Fushun", CN patch notes of
// 2021-02-04). With neither, the hub gives nothing more than its rounds, and the
// screens ask for it all the same.
func miniGameFinal(hub miniGameHubConfig) ([][]uint32, bool) {
	if drops, ok := miniGameStageDrops().finals[hub.ID]; ok {
		return drops, true
	}
	drops := clientHoldableDrops(hub.ultimate)
	return drops, len(drops) > 0 || hub.Reward == 0 && len(hub.ultimate) == 0
}

// miniGameServerStage is what stage n (0 first) of a hub gives from
// minigame_stage_drops.json.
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
