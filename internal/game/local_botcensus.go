//go:build !core

package game

// The bot census (server content bot_census.json): one made-up population for
// everything a commander playing alone would meet other players in. Each bot
// has a number, a name, a commander level, a set of fleets it switches
// between and, some of them, a guild. The features that are on read it: the
// exercise rivals and their season ladder (local_exerciseladder.go), the
// guild members' names, the world bosses' owners and the guilds of the join
// page. Nothing here acts: a bot is data.
//
// A fleet is written once and shared by the bots that have it; its power is
// a measured number (exercises fought between the fleets, fitted so that 400
// points are ten to one), the only thing the ladder knows of how strong a
// fleet is.
//
//	{
//	  "attack_bonus": 60,
//	  "fleets": [{"id": 1, "power": 2310,
//	    "main": [{"ship": 205124, "level": 125, "skill_level": 10, "affinity": 200,
//	              "gear": [24413, 22293, 26653, 613, 633], "augment": 14170}],
//	    "vanguard": [...]}],
//	  "bots": [{"id": 1, "name": "Mistral", "level": 118, "fleets": [1, 7, 12],
//	            "guild": 2, "seat": 0, "activity": 100}],
//	  "guilds": [{"id": 1, "home": true},
//	             {"id": 2, "name": "Iron Tide", "level": 8, "faction": 1, "policy": 1, "manifesto": "..."}]
//	}
//
// The file is data, not a feature: it has no switch and is only read when a
// feature that is on asks for it. A ship or a piece of gear the tables don't
// have is left out with a warning, as in exercise_bots.json; a fleet left
// without a side, or a bot without a fleet, is left out too.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const botCensusFile = "bot_census.json"

type botCensusConfig struct {
	Comment json.RawMessage `json:"_comment"`
	// what attacking is worth, in the fleets' power: the attacker of an
	// exercise wins more often than its fleet alone would
	AttackBonus int                 `json:"attack_bonus"`
	Fleets      []censusFleetConfig `json:"fleets"`
	Bots        []censusBotConfig   `json:"bots"`
	Guilds      []censusGuildConfig `json:"guilds"`
}

type censusFleetConfig struct {
	ID       uint32                  `json:"id"`
	Power    int                     `json:"power"`
	Vanguard []exerciseBotShipConfig `json:"vanguard"`
	Main     []exerciseBotShipConfig `json:"main"`
}

type censusBotConfig struct {
	ID     uint32   `json:"id"`
	Name   string   `json:"name"`
	Level  uint32   `json:"level"`
	Fleets []uint32 `json:"fleets"`
	// its guild (a guilds id, 0 none) and, in the home guild, its seat (the
	// member slot it is, from 1)
	Guild uint32 `json:"guild"`
	Seat  uint32 `json:"seat"`
	// the share of the exercise refills it plays, in percent (0 for all)
	Activity int `json:"activity"`
}

type censusGuildConfig struct {
	ID uint32 `json:"id"`
	// the guild of the commander the bots keep company: its bots are that
	// guild's members, whatever its name
	Home      bool   `json:"home"`
	Name      string `json:"name"`
	Level     uint32 `json:"level"`
	Faction   uint32 `json:"faction"`
	Policy    uint32 `json:"policy"`
	Manifesto string `json:"manifesto"`
}

// censusFleet is a fleet ready to be shown: the SHIPINFO of its ships under
// placeholder ids (shipsFor gives a bot its own).
type censusFleet struct {
	id       uint32
	power    int
	vanguard []*protobuf.SHIPINFO
	main     []*protobuf.SHIPINFO
	levels   uint32 // the ships' levels, exerciseShipExp's
}

type censusBot struct {
	n        uint32 // its number, from 1
	name     string
	level    uint32
	fleets   []*censusFleet
	power    int // the mean of its fleets'
	guild    uint32
	seat     uint32
	activity int // percent
}

type census struct {
	attackBonus int
	fleets      []*censusFleet
	bots        []*censusBot // by number
	byNumber    map[uint32]*censusBot
	guilds      []censusGuildConfig
	home        uint32 // the home guild's id, 0 none
}

var censusState struct {
	mu     sync.Mutex
	loaded bool
	value  *census
}

// resetBotCensus forgets the census read, so the next feature that asks
// reads the file again (the features' files are read again in tests).
func resetBotCensus() error {
	censusState.mu.Lock()
	defer censusState.mu.Unlock()
	censusState.loaded, censusState.value = false, nil
	return nil
}

// botCensus is the census, read the first time a feature asks for it: nil
// without the file or with a file that can't be read (logged).
func botCensus() *census {
	censusState.mu.Lock()
	defer censusState.mu.Unlock()
	if !censusState.loaded {
		censusState.loaded = true
		value, err := readBotCensus()
		if err != nil {
			logger.WithFields("Census").Warn(botCensusFile + ": " + err.Error() + " (no census)")
		}
		censusState.value = value
	}
	return censusState.value
}

func censusWarning(format string, args ...any) {
	logger.WithFields("Census").Warn(botCensusFile + ": " + fmt.Sprintf(format, args...))
}

func readBotCensus() (*census, error) {
	started := time.Now()
	raw, err := gamedata.ServerFile(botCensusFile)
	if err != nil || raw == nil {
		return nil, err
	}
	var config botCensusConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return nil, fmt.Errorf("%w (a typo?)", err)
	}
	out := &census{attackBonus: config.AttackBonus, byNumber: map[uint32]*censusBot{}, guilds: config.Guilds}
	fleets := map[uint32]*censusFleet{}
	defaults := exerciseBotDefaults{level: 1, skillLevel: 1, affinity: exerciseBotAffinity, enhanced: true, retrofit: true}
	skipped := 0
	for _, entry := range config.Fleets {
		where := fmt.Sprintf("fleet %d", entry.ID)
		if _, taken := fleets[entry.ID]; taken || entry.ID == 0 {
			censusWarning("%s left out: its id is 0 or another fleet's", where)
			skipped++
			continue
		}
		fleet := &censusFleet{id: entry.ID, power: entry.Power}
		place := uint32(0)
		for _, side := range []struct {
			team    string
			entries []exerciseBotShipConfig
			ships   *[]*protobuf.SHIPINFO
		}{{teamVanguard, entry.Vanguard, &fleet.vanguard}, {teamMain, entry.Main, &fleet.main}} {
			for i, ship := range side.entries[:min(len(side.entries), teamShipMax)] {
				at := fmt.Sprintf("%s, %s ship %d (%d)", where, side.team, i+1, ship.Ship)
				if info, ok := buildExerciseBotShip(at, side.team, ship, defaults, exerciseBotShipBase+place, nil); ok {
					*side.ships = append(*side.ships, info)
					fleet.levels += info.GetLevel()
				}
				place++
			}
		}
		if len(fleet.vanguard) == 0 || len(fleet.main) == 0 {
			censusWarning("%s left out: a fleet has 1 to %d ships it can field on each side", where, teamShipMax)
			skipped++
			continue
		}
		fleets[entry.ID] = fleet
		out.fleets = append(out.fleets, fleet)
	}
	for _, guild := range config.Guilds {
		if guild.Home {
			out.home = guild.ID
		}
	}
	names := map[string]bool{}
	for _, entry := range config.Bots {
		name := strings.TrimSpace(entry.Name)
		where := fmt.Sprintf("bot %d %q", entry.ID, name)
		switch {
		case entry.ID == 0 || entry.ID > exerciseBotMaxID || out.byNumber[entry.ID] != nil:
			censusWarning("%s left out: ids go from 1 to %d, each once", where, exerciseBotMaxID)
			skipped++
			continue
		case name == "" || names[strings.ToLower(name)]:
			censusWarning("%s left out: no name, or another bot's", where)
			skipped++
			continue
		}
		bot := &censusBot{n: entry.ID, name: name, guild: entry.Guild, seat: entry.Seat, activity: entry.Activity}
		if bot.activity <= 0 || bot.activity > 100 {
			bot.activity = 100
		}
		best := uint32(0)
		for _, id := range entry.Fleets {
			fleet := fleets[id]
			if fleet == nil {
				continue // told when the fleet was left out
			}
			bot.fleets = append(bot.fleets, fleet)
			bot.power += fleet.power
			for _, ship := range slices.Concat(fleet.vanguard, fleet.main) {
				best = max(best, ship.GetLevel())
			}
		}
		if len(bot.fleets) == 0 {
			censusWarning("%s left out: none of its fleets can be fielded", where)
			skipped++
			continue
		}
		bot.power /= len(bot.fleets)
		bot.level = entry.Level
		if bot.level == 0 {
			bot.level = best
		}
		if commanderMaxLevel > 0 {
			bot.level = min(bot.level, commanderMaxLevel)
		}
		bot.level = max(bot.level, 1)
		names[strings.ToLower(name)] = true
		out.byNumber[bot.n] = bot
		out.bots = append(out.bots, bot)
	}
	slices.SortFunc(out.bots, func(a, b *censusBot) int { return int(a.n) - int(b.n) })
	if len(out.bots) == 0 {
		return nil, fmt.Errorf("no bot it can use")
	}
	level := logger.LOG_LEVEL_INFO
	summary := fmt.Sprintf("%s: %d bots, %d fleets, %d guilds (%d ms)", botCensusFile, len(out.bots), len(out.fleets), len(out.guilds), time.Since(started).Milliseconds())
	if skipped > 0 {
		level = logger.LOG_LEVEL_WARN
		summary += fmt.Sprintf(", %d entries left out (see the warnings above)", skipped)
	}
	logger.LogEvent("Census", "Load", summary, level)
	return out, nil
}

// shipsFor are the fleet's ships as bot number n's: its own ship ids (out of
// the ships table's range, as the exercise bots'), the same every time.
func (fleet *censusFleet) shipsFor(n uint32) (vanguard, main []*protobuf.SHIPINFO) {
	place := uint32(0)
	own := func(ships []*protobuf.SHIPINFO) []*protobuf.SHIPINFO {
		out := make([]*protobuf.SHIPINFO, len(ships))
		for i, ship := range ships {
			clone := proto.Clone(ship).(*protobuf.SHIPINFO)
			clone.Id = proto.Uint32(exerciseBotShipBase + n*10 + place)
			if clone.Spweapon != nil {
				clone.Spweapon.Id = clone.Id
			}
			out[i] = clone
			place++
		}
		return out
	}
	return own(fleet.vanguard), own(fleet.main)
}

// display is the fleet's flagship as a portrait.
func (fleet *censusFleet) display() *protobuf.DISPLAYINFO {
	flagship := fleet.main[0]
	return &protobuf.DISPLAYINFO{Icon: proto.Uint32(flagship.GetTemplateId()), Skin: proto.Uint32(flagship.GetSkinId()), MarryFlag: proto.Uint32(min(flagship.GetPropose(), 1))}
}

// homeBots are the bots of the home guild that have a seat, by seat.
func (census *census) homeBots() map[uint32]*censusBot {
	seats := map[uint32]*censusBot{}
	for _, bot := range census.bots {
		if census.home != 0 && bot.guild == census.home && bot.seat != 0 {
			seats[bot.seat] = bot
		}
	}
	return seats
}
