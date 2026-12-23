//go:build !core

package game

// What the game does on its own and a profile changes (local): the battle
// speeds of the speed button, the cap of multiple sorties and Clearing Mode
// on stages not cleared yet. They reach the game with the server's tables, so
// each profile sends its own and a game without them does the official. The
// server does something only with the last one: it takes those sorties.
// With data/<region>/server/client_options.json:
//
//	{"enabled": true, "battle_speeds": [1, 2, 4, 6, 8], "multiple_sorties": 99,
//	 "clearing_mode_anytime": true, "grand_capture": true}
//
//   - battle_speeds: the speeds the speed button cycles through (a modified
//     game; without this, 1, 2 and 4);
//   - multiple_sorties: the most sorties in a row on campaign, event, hard
//     and archive stages (gameset *_multiple_sorties_times; official 3 or 4);
//   - clearing_mode_anytime: Clearing Mode, and the auto search it brings, on
//     a stage below 100 % (a modified game). For testing. A stage with no
//     chapter_template_loop row (EX, escorts) has no Clearing Mode to open;
//   - grand_capture: the Siren transport of Ink-Stained Steel Sakura (a modified
//     game: the official one can't show it and its map freezes).
//
// The game's constants (const.lua) a feature changes go in the tables file
// as rows of mod_constants, one per constant by its name, which a modified
// game applies once the file is read.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const clientOptionsFile = "client_options.json"

// clientConstantsTable is the tables file's table of the game's constants
// to change, by name, each with its value.
const clientConstantsTable = "mod_constants"

// clientOptions is client_options.json when it is on.
var clientOptions struct {
	on              bool
	battleSpeeds    []uint32
	multipleSorties uint32
	clearingAnytime bool
	grandCapture    bool
}

func init() {
	clearingModeOpenExt = func() bool { return clientOptions.on && clientOptions.clearingAnytime }
	transportDrawnExt = func() bool { return clientOptions.on && clientOptions.grandCapture }
}

// multipleSortiesKeys are the gameset rows with the cap of sorties in a row.
var multipleSortiesKeys = []string{
	"main_level_multiple_sorties_times",
	"activity_level_multiple_sorties_times",
	"hard_level_multiple_sorties_times",
	"archives_level_multiple_sorties_times",
}

func loadClientOptions() error {
	clientOptions.on, clientOptions.battleSpeeds, clientOptions.multipleSorties, clientOptions.clearingAnytime = false, nil, 0, false
	clientOptions.grandCapture = false
	raw, err := gamedata.ServerFile(clientOptionsFile)
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled         bool     `json:"enabled"`
		BattleSpeeds    []uint32 `json:"battle_speeds"`
		MultipleSorties uint32   `json:"multiple_sorties"`
		ClearingAnytime bool     `json:"clearing_mode_anytime"`
		GrandCapture    bool     `json:"grand_capture"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("%s: %w", clientOptionsFile, err)
	}
	if !file.Enabled {
		return nil
	}
	for _, speed := range file.BattleSpeeds {
		if speed < 1 || speed > 16 {
			return fmt.Errorf("%s: battle speed %d: from 1 to 16", clientOptionsFile, speed)
		}
	}
	if file.MultipleSorties > 99 {
		return fmt.Errorf("%s: multiple_sorties %d: at most 99", clientOptionsFile, file.MultipleSorties)
	}
	clientOptions.on, clientOptions.battleSpeeds, clientOptions.multipleSorties = true, file.BattleSpeeds, file.MultipleSorties
	clientOptions.clearingAnytime = file.ClearingAnytime
	clientOptions.grandCapture = file.GrandCapture
	logger.WithFields("ClientOptions").Info(fmt.Sprintf("on: battle speeds %v, multiple sorties %d, Clearing Mode anytime %t", file.BattleSpeeds, file.MultipleSorties, file.ClearingAnytime))
	return nil
}

// clientOptionsRows sets what the game reads of client_options.json.
func clientOptionsRows(set func(table, key, field string, value any)) {
	if clientOptions.on {
		if len(clientOptions.battleSpeeds) > 0 {
			set(clientConstantsTable, "MOD_BATTLE_SPEEDS", "value", clientOptions.battleSpeeds)
		}
		if n := clientOptions.multipleSorties; n > 0 {
			for _, key := range multipleSortiesKeys {
				set("gameset", key, "key_value", n)
			}
		}
		if clientOptions.clearingAnytime {
			set(clientConstantsTable, "MOD_CLEARING_MODE_ANYTIME", "value", true)
		}
	}
}
