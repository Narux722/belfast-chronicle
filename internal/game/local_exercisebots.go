//go:build !core

package game

// Exercise bots: made-up rivals (server content exercise_bots.json), so a
// server with a single commander has someone to fight in exercises. The
// client fights a rival's defense fleet under AI control from the TARGETINFO
// it got (BattleGateDuel), so a bot is only that: a name, a portrait, a
// season score and a defense fleet.
//
// A bot is no commander: it has no database row, no account and can't log
// in. It lives in memory, read at startup, under a rival id of its own range
// (exerciseBotBase + its id): listExerciseStandings ranks the bots among the
// commanders, targetInfo answers their card and fleet, so the season, the
// rivals drawn, the battles and the leaderboard take them as they take
// commanders. A bot's score is the file's and never changes: a battle against
// it only moves the attacker's.
//
// With "census": true the bots of the census (bot_census.json,
// local_botcensus.go) are rivals too: hundreds of them, each with a set of
// fleets it shows one of at a time, and a season score that grows as it wins
// its own exercises against the others (local_exerciseladder.go).

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	exerciseBotsFile = "exercise_bots.json"
	// exerciseBotBase plus a bot's id is its rival id, far above the
	// commanders' (the table numbers them from 1)
	exerciseBotBase  = 1_000_000_000
	exerciseBotMaxID = 999_999
	// exerciseBotShipBase plus a bot's id x10 plus the ship's place in its
	// fleet (0 to 5) is the ship's id: out of the ships table's range, so the
	// two sides of a battle never share a ship id
	exerciseBotShipBase = 2_000_000_000
	// the affinity (in 1/100) a bot's ships have unless the file says
	exerciseBotAffinity = newShipIntimacy / 100
	// exerciseRivalPoolDefault is how many standings around the commander
	// pickRivals draws from
	exerciseRivalPoolDefault = 2 * exerciseRivals
)

// exercise_bots.json:
//
//	{
//	  "enabled": true,
//	  "rival_pool": 8,
//	  "bots": [{
//	    "id": 1, "tier": "easy", "name": "Rookie", "level": 30, "score": 0,
//	    "secretary": 101171, "skill_level": 1, "affinity": 50, "enhanced": false,
//	    "vanguard": [{"ship": 101171, "name": "Laffey", "level": 30, "limit_break": 1}],
//	    "main": [{"ship": 106011, "level": 30, "gear": [17000, 19000, 0, 0, 0]}]
//	  }]
//	}
//
// The comment fields are ignored, the file has no other way to hold notes.
type exerciseBotsConfig struct {
	Comment json.RawMessage `json:"comment"`
	// false keeps the bots out without removing the file (default true)
	Enabled *bool `json:"enabled"`
	// how many standings around the commander the rivals are drawn from
	// (pickRivals), 0 for exerciseRivalPoolDefault: a small pool keeps a
	// commander's rivals near its score, the bots' tiers apart
	RivalPool int `json:"rival_pool"`
	// true makes the census's bots rivals too (bot_census.json), with the
	// season scores of the ladder (local_exerciseladder.go)
	Census bool                 `json:"census"`
	Ladder exerciseLadderConfig `json:"ladder"`
	// what a commander's win adds to its season score, times this (0 for 1:
	// what the formula gives)
	PlayerGain float64 `json:"player_gain"`
	// a commander's win is also worth up to this many of the attempts that
	// ran out unused this season (the refills that found its attempts full),
	// each as much as the win itself: with 2, five exercises a day score as
	// the fifteen a day gives. 0 for none
	UnusedAttempts uint32              `json:"unused_attempts"`
	Bots           []exerciseBotConfig `json:"bots"`
}

type exerciseBotConfig struct {
	Comment json.RawMessage `json:"comment"`
	// 1 to exerciseBotMaxID, unique; 0 for its place in the list (from 1).
	// The rivals a commander was drawn are kept by id: changing it drops
	// the bot from their lists
	ID uint32 `json:"id"`
	// a free label (easy, medium, hard...) for the logs and the back-office
	Tier  string `json:"tier"`
	Name  string `json:"name"`
	Level uint32 `json:"level"` // commander level, 0 for its best ship's
	Score uint32 `json:"score"` // season score, fixed
	// the portrait: a ship_data_template id and a ship_skin_template id (0
	// the ship's own), 0 for the flagship (the first main ship)
	Secretary     uint32 `json:"secretary"`
	SecretarySkin uint32 `json:"secretary_skin"`
	// the ships' defaults, for those that don't set their own
	ShipLevel  uint32  `json:"ship_level"`  // 0 for the bot's level
	SkillLevel uint32  `json:"skill_level"` // 0 for 1
	Affinity   *uint32 `json:"affinity"`    // 0 to 200, above 100 oathed
	Enhanced   *bool   `json:"enhanced"`    // the stats enhanced to the top
	// the defense fleet, 1 to 3 ships of each team
	Vanguard []exerciseBotShipConfig `json:"vanguard"`
	Main     []exerciseBotShipConfig `json:"main"`
}

type exerciseBotShipConfig struct {
	Comment json.RawMessage `json:"comment"`
	// a ship_data_template id, usually a base one (ending in 1)
	Ship uint32 `json:"ship"`
	// the ship's name, optional: a check of the id (a warning when the
	// table names it otherwise)
	Name       string `json:"name"`
	Level      uint32 `json:"level"`
	LimitBreak uint32 `json:"limit_break"` // 0 to 3, ship_data_breakout steps from ship
	Skin       uint32 `json:"skin"`
	// equip_data_statistics ids of slots 1 to 5 (0 an empty slot); left
	// out, what the ship comes with (equip_id_1..3)
	Gear       []uint32 `json:"gear"`
	SkillLevel uint32   `json:"skill_level"`
	Affinity   *uint32  `json:"affinity"`
	Enhanced   *bool    `json:"enhanced"`
	// a spweapon_data_statistics id, the augment it wears at its best rolls
	// (0 none)
	Augment uint32 `json:"augment"`
	// its retrofit done, when it has one that keeps its template (a ship
	// given as the template its retrofit turns it into always has it)
	Retrofit *bool `json:"retrofit"`
}

// exerciseBot is a bot as a rival: its card's fields and its fleet's
// SHIPINFO, cloned into each TARGETINFO (the sending fills them in).
type exerciseBot struct {
	id       uint32 // rival id, exerciseBotBase + the file's
	tier     string
	name     string
	level    uint32
	score    uint32
	icon     uint32 // portrait ship_data_template
	skin     uint32
	marry    uint32
	vanguard []*protobuf.SHIPINFO
	main     []*protobuf.SHIPINFO
	levels   uint32 // the fleet's levels, exerciseShipExp's
}

var (
	// exerciseBots are the bots by rival id, exerciseBotList in file order
	exerciseBots      map[uint32]*exerciseBot
	exerciseBotList   []*exerciseBot
	exerciseRivalPool = exerciseRivalPoolDefault
	// exercisePlayerGain is player_gain (1 without the file),
	// exerciseUnusedAttempts unused_attempts
	exercisePlayerGain     = 1.0
	exerciseUnusedAttempts uint32
)

// exerciseBotOf is the bot of a rival id, nil for a commander.
func exerciseBotOf(id uint32) *exerciseBot {
	return exerciseBots[id]
}

// display is the bot's DISPLAYINFO: its portrait.
func (bot *exerciseBot) display() *protobuf.DISPLAYINFO {
	return &protobuf.DISPLAYINFO{Icon: proto.Uint32(bot.icon), Skin: proto.Uint32(bot.skin), MarryFlag: proto.Uint32(bot.marry)}
}

// targetInfo is the bot as an exercise rival (Rival.New), at its place in
// the standings.
func (bot *exerciseBot) targetInfo(standings exerciseStandings) *protobuf.TARGETINFO {
	info := &protobuf.TARGETINFO{
		Id:      proto.Uint32(bot.id),
		Level:   proto.Uint32(bot.level),
		Name:    proto.String(bot.name),
		Score:   proto.Uint32(bot.score),
		Rank:    proto.Uint32(standings.rank(bot.id)),
		Display: bot.display(),
	}
	for _, ship := range bot.vanguard {
		info.VanguardShipList = append(info.VanguardShipList, proto.Clone(ship).(*protobuf.SHIPINFO))
	}
	for _, ship := range bot.main {
		info.MainShipList = append(info.MainShipList, proto.Clone(ship).(*protobuf.SHIPINFO))
	}
	return info
}

// withExerciseBots ranks the bots among the commanders' standings: by score,
// then by id (a bot after the commanders it ties with).
func withExerciseBots(standings exerciseStandings) exerciseStandings {
	ladder := exerciseLadderRows(serverNow())
	if len(exerciseBotList) == 0 && len(ladder) == 0 {
		return standings
	}
	// among equals: the ladder's bots as it orders them (the strongest
	// first), then the file's own, then the commanders, who start a season
	// below everyone
	merged := make(exerciseStandings, 0, len(ladder)+len(exerciseBotList)+len(standings))
	merged = append(merged, ladder...)
	for _, bot := range exerciseBotList {
		merged = append(merged, db.ListExerciseStandingsRow{ID: bot.id, Name: bot.name, Level: bot.level, Score: int64(bot.score)})
	}
	if len(ladder) == 0 {
		// the file's bots alone, as before the census: after the commanders they tie with
		merged = append(standings, merged...)
		slices.SortStableFunc(merged, func(a, b db.ListExerciseStandingsRow) int {
			return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.ID, b.ID))
		})
		return merged
	}
	merged = append(merged, standings...)
	slices.SortStableFunc(merged, func(a, b db.ListExerciseStandingsRow) int { return cmp.Compare(b.Score, a.Score) })
	return merged
}

// exerciseBotWarning logs a problem of the file: what was left out and why.
func exerciseBotWarning(format string, args ...any) {
	logger.LogEvent("Exercise", "Bots", exerciseBotsFile+": "+fmt.Sprintf(format, args...), logger.LOG_LEVEL_WARN)
}

// loadExerciseBots reads exercise_bots.json, after the ship, skill and
// equipment tables (it checks the bots against them). No file is no bot. A
// file that isn't JSON or has a key the reader doesn't know leaves the bots
// off (its error returned); a bot or a ship the tables refuse is left out
// with a warning, the rest loads.
func loadExerciseBots() error {
	exerciseBots, exerciseBotList, exerciseRivalPool, exercisePlayerGain, exerciseUnusedAttempts = nil, nil, exerciseRivalPoolDefault, 1, 0
	setExerciseLadder(nil, exerciseLadderConfig{})
	raw, err := gamedata.ServerFile(exerciseBotsFile)
	if err != nil {
		return fmt.Errorf("server content %s: %w", exerciseBotsFile, err)
	}
	if raw == nil {
		logger.LogEvent("Exercise", "Bots", "no "+exerciseBotsFile+": the exercise rivals are the server's commanders", logger.LOG_LEVEL_INFO)
		return nil
	}
	var config exerciseBotsConfig
	if err := decodeExerciseBots(raw, &config); err != nil {
		return err
	}
	if config.Enabled != nil && !*config.Enabled {
		logger.LogEvent("Exercise", "Bots", exerciseBotsFile+": disabled (enabled: false)", logger.LOG_LEVEL_INFO)
		return nil
	}
	switch {
	case config.RivalPool == 0:
	case config.RivalPool < exerciseRivals:
		exerciseBotWarning("rival_pool %d is below the %d rivals a list holds, using %d", config.RivalPool, exerciseRivals, exerciseRivals)
		exerciseRivalPool = exerciseRivals
	default:
		exerciseRivalPool = config.RivalPool
	}
	if config.PlayerGain < 0 {
		exerciseBotWarning("player_gain %v is below 0, using 1", config.PlayerGain)
	} else if config.PlayerGain > 0 {
		exercisePlayerGain = config.PlayerGain
	}
	exerciseUnusedAttempts = config.UnusedAttempts
	names, err := exerciseBotShipNames()
	if err != nil {
		return err
	}
	if config.Census {
		census := botCensus()
		if census == nil {
			exerciseBotWarning("census: true, but there is no usable %s: only the bots of this file", botCensusFile)
		} else {
			setExerciseLadder(census, config.Ladder)
		}
	}
	exerciseBots = map[uint32]*exerciseBot{}
	tiers, tierOrder := map[string]int{}, []string{}
	skipped := 0
	for i, entry := range config.Bots {
		bot, ok := buildExerciseBot(i, entry, names)
		if !ok {
			skipped++
			continue
		}
		exerciseBots[bot.id] = bot
		exerciseBotList = append(exerciseBotList, bot)
		if tiers[bot.tier] == 0 {
			tierOrder = append(tierOrder, bot.tier)
		}
		tiers[bot.tier]++
		logger.LogEvent("Exercise", "Bots", fmt.Sprintf("bot %d %q (%s) Lv.%d, score %d: %s", bot.id-exerciseBotBase, bot.name, cmp.Or(bot.tier, "no tier"), bot.level, bot.score, exerciseBotFleetSummary(bot, names)), logger.LOG_LEVEL_INFO)
	}
	var counts []string
	for _, tier := range tierOrder {
		counts = append(counts, fmt.Sprintf("%s %d", cmp.Or(tier, "no tier"), tiers[tier]))
	}
	summary := fmt.Sprintf("%s: %d bots loaded", exerciseBotsFile, len(exerciseBotList))
	if len(counts) > 0 {
		summary += " (" + strings.Join(counts, ", ") + ")"
	}
	if skipped > 0 {
		summary += fmt.Sprintf(", %d left out (see the warnings above)", skipped)
	}
	summary += fmt.Sprintf(", rivals drawn from the %d nearest standings", exerciseRivalPool)
	if ladder := exerciseLadder.Load(); ladder != nil {
		summary += fmt.Sprintf("; the census: %d bots with %d fleets, a season ladder", len(ladder.bots), len(ladder.census.fleets))
	}
	if exercisePlayerGain != 1 {
		summary += fmt.Sprintf("; a commander's win adds x%g", exercisePlayerGain)
	}
	if exerciseUnusedAttempts > 0 {
		summary += fmt.Sprintf("; a win is worth up to %d attempts that ran out unused too", exerciseUnusedAttempts)
	}
	level := logger.LOG_LEVEL_INFO
	if skipped > 0 {
		level = logger.LOG_LEVEL_WARN
	}
	logger.LogEvent("Exercise", "Bots", summary, level)
	return nil
}

// decodeExerciseBots decodes the file, a syntax or type error told with its
// line and column. A key it doesn't know (a typo of one) is an error too, so
// the bots stay off; the keys that start with "_" are notes.
func decodeExerciseBots(raw []byte, config *exerciseBotsConfig) error {
	err := json.Unmarshal(raw, config)
	if err == nil {
		*config = exerciseBotsConfig{}
		if err := gamedata.DecodeStrict(raw, config); err != nil {
			return fmt.Errorf("server content %s: %w (a typo?)", exerciseBotsFile, err)
		}
		return nil
	}
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		line, column := jsonPosition(raw, syntax.Offset)
		return fmt.Errorf("server content %s: line %d, column %d: %w", exerciseBotsFile, line, column, err)
	case errors.As(err, &kind):
		line, column := jsonPosition(raw, kind.Offset)
		return fmt.Errorf("server content %s: line %d, column %d: %s takes a %s, not a JSON %s", exerciseBotsFile, line, column, cmp.Or(kind.Field, "the file"), kind.Type, kind.Value)
	}
	return fmt.Errorf("server content %s: %w", exerciseBotsFile, err)
}

// jsonPosition is the line and column (from 1) of a byte offset.
func jsonPosition(raw []byte, offset int64) (int, int) {
	offset = min(max(offset, 0), int64(len(raw)))
	before := raw[:offset]
	line := bytes.Count(before, []byte("\n")) + 1
	column := len(before) - bytes.LastIndexByte(before, '\n')
	return line, column
}

// exerciseBotShipName is a ship_data_statistics name and English name (with
// its prefix): the file's ships are checked against them and logged with
// them.
type exerciseBotShipName struct {
	Name        string `json:"name"`
	EnglishName string `json:"english_name"`
}

func exerciseBotShipNames() (map[uint32]exerciseBotShipName, error) {
	names, err := gamedata.Table[exerciseBotShipName]("ship_data_statistics")
	if err != nil {
		return nil, err
	}
	for id, name := range names {
		// some names end in a space ("New Jersey ")
		names[id] = exerciseBotShipName{Name: strings.TrimSpace(name.Name), EnglishName: strings.TrimSpace(name.EnglishName)}
	}
	return names, nil
}

func exerciseBotFleetSummary(bot *exerciseBot, names map[uint32]exerciseBotShipName) string {
	side := func(ships []*protobuf.SHIPINFO) string {
		list := make([]string, len(ships))
		for i, ship := range ships {
			// a ship_data_template id is its group x10 + 1 + its limit breaks
			stars := ""
			if steps := ship.GetTemplateId()%10 - 1; steps >= 1 && steps <= 3 {
				stars = fmt.Sprintf(" LB%d", steps)
			}
			list[i] = fmt.Sprintf("%s Lv.%d%s", cmp.Or(names[ship.GetTemplateId()].Name, fmt.Sprint(ship.GetTemplateId())), ship.GetLevel(), stars)
		}
		return strings.Join(list, ", ")
	}
	return "vanguard " + side(bot.vanguard) + " | main " + side(bot.main)
}

// exerciseBotDefaults are what a bot's ships take unless they set their own.
type exerciseBotDefaults struct {
	level, skillLevel, affinity uint32
	enhanced                    bool
	// a retrofit that keeps the ship's template is done unless the ship says
	// otherwise (the census's ships; the file's own bots say when)
	retrofit bool
}

// buildExerciseBot checks a bot of the file and builds it, false (with a
// warning) when it is left out: a bad id, or no ship left on a side.
func buildExerciseBot(index int, entry exerciseBotConfig, names map[uint32]exerciseBotShipName) (*exerciseBot, bool) {
	id := entry.ID
	if id == 0 {
		id = uint32(index + 1)
	}
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		name = fmt.Sprintf("Bot %d", id)
	}
	where := fmt.Sprintf("bot %d %q", id, name)
	if id > exerciseBotMaxID {
		exerciseBotWarning("%s left out: ids go from 1 to %d", where, exerciseBotMaxID)
		return nil, false
	}
	if _, taken := exerciseBots[exerciseBotBase+id]; taken {
		exerciseBotWarning("%s left out: another bot has id %d", where, id)
		return nil, false
	}
	defaults := exerciseBotDefaults{level: cmp.Or(entry.ShipLevel, entry.Level, 1), skillLevel: cmp.Or(entry.SkillLevel, 1), affinity: exerciseBotAffinity}
	if entry.Affinity != nil {
		defaults.affinity = *entry.Affinity
	}
	if entry.Enhanced != nil {
		defaults.enhanced = *entry.Enhanced
	}
	bot := &exerciseBot{id: exerciseBotBase + id, tier: strings.TrimSpace(entry.Tier), name: name, score: entry.Score}
	place := uint32(0)
	sides := []struct {
		team    string
		entries []exerciseBotShipConfig
		ships   *[]*protobuf.SHIPINFO
	}{{teamVanguard, entry.Vanguard, &bot.vanguard}, {teamMain, entry.Main, &bot.main}}
	for _, side := range sides {
		if len(side.entries) > teamShipMax {
			exerciseBotWarning("%s: %d %s ships, a side holds %d: the rest left out", where, len(side.entries), side.team, teamShipMax)
			side.entries = side.entries[:teamShipMax]
		}
		for i, shipEntry := range side.entries {
			at := fmt.Sprintf("%s, %s ship %d (%d)", where, side.team, i+1, shipEntry.Ship)
			ship, ok := buildExerciseBotShip(at, side.team, shipEntry, defaults, exerciseBotShipBase+id*10+place, names)
			place++
			if ok {
				*side.ships = append(*side.ships, ship)
			}
		}
	}
	for _, side := range sides {
		if len(*side.ships) == 0 {
			exerciseBotWarning("%s left out: no %s ship it can field (a defense fleet has 1 to %d on each side)", where, side.team, teamShipMax)
			return nil, false
		}
	}
	best := uint32(0)
	for _, ship := range slices.Concat(bot.vanguard, bot.main) {
		bot.levels += ship.GetLevel()
		best = max(best, ship.GetLevel())
	}
	bot.level = cmp.Or(entry.Level, best)
	if commanderMaxLevel > 0 && bot.level > commanderMaxLevel {
		exerciseBotWarning("%s: level %d above the commanders' %d, using %d", where, bot.level, commanderMaxLevel, commanderMaxLevel)
		bot.level = commanderMaxLevel
	}
	bot.level = max(bot.level, 1)

	flagship := bot.main[0]
	bot.icon, bot.skin, bot.marry = flagship.GetTemplateId(), flagship.GetSkinId(), flagship.GetPropose()
	if entry.Secretary != 0 {
		if template, ok := ownableShip(entry.Secretary); !ok {
			exerciseBotWarning("%s: secretary %d is no ship_data_template a ship can be, the flagship's portrait is used", where, entry.Secretary)
		} else {
			bot.icon, bot.skin, bot.marry = entry.Secretary, 0, 0
			if entry.SecretarySkin != 0 {
				if exerciseBotSkinFits(entry.SecretarySkin, template) {
					bot.skin = entry.SecretarySkin
				} else {
					exerciseBotWarning("%s: secretary_skin %d is no skin of ship %d, its own is used", where, entry.SecretarySkin, entry.Secretary)
				}
			}
		}
	} else if entry.SecretarySkin != 0 {
		exerciseBotWarning("%s: secretary_skin %d without a secretary, ignored (set the flagship's skin instead)", where, entry.SecretarySkin)
	}
	return bot, true
}

// exerciseBotSkinFits is whether skin is a ship_skin_template of the ship's
// group.
func exerciseBotSkinFits(skin uint32, template shipTemplate) bool {
	row, ok := shipSkins[skin]
	return ok && row.group == template.GroupType
}

// buildExerciseBotShip checks a ship of a bot and builds its SHIPINFO as
// fullShipInfo does a commander's, false (with a warning) when it is left
// out: no such ship or not of the side's team. What can be corrected (a
// level, a limit break, a piece of gear) is, with a warning.
func buildExerciseBotShip(at, team string, entry exerciseBotShipConfig, defaults exerciseBotDefaults, shipID uint32, names map[uint32]exerciseBotShipName) (*protobuf.SHIPINFO, bool) {
	base, ok := ownableShip(entry.Ship)
	if !ok {
		if entry.Ship == 0 {
			exerciseBotWarning("%s left out: no ship id (\"ship\": a ship_data_template id)", at)
		} else {
			exerciseBotWarning("%s left out: no ship_data_template %d a ship can be", at, entry.Ship)
		}
		return nil, false
	}
	shipName := names[entry.Ship]
	if hint := strings.TrimSpace(entry.Name); hint != "" && !strings.EqualFold(hint, shipName.Name) && !strings.EqualFold(hint, shipName.EnglishName) {
		exerciseBotWarning("%s: ship %d is %q, not %q: check the id", at, entry.Ship, shipName.Name, hint)
	}
	if shipTeam := shipTeams[base.Type]; shipTeam != team {
		exerciseBotWarning("%s left out: %s is a %s ship (type %d), it can't be in the %s", at, cmp.Or(shipName.Name, fmt.Sprint(entry.Ship)), cmp.Or(shipTeam, "unknown team"), base.Type, team)
		return nil, false
	}

	templateID := entry.Ship
	for step := range entry.LimitBreak {
		next := breakouts[templateID].BreakoutID
		if _, ok := ownableShips[next]; next == 0 || !ok {
			exerciseBotWarning("%s: limit_break %d, but ship_data_breakout has %d steps from %d: using %d", at, entry.LimitBreak, step, entry.Ship, step)
			break
		}
		templateID = next
	}
	template := ownableShips[templateID]

	level := cmp.Or(entry.Level, defaults.level)
	if level > shipConfigMaxLevel {
		exerciseBotWarning("%s: level %d above the ships' %d, using %d", at, level, shipConfigMaxLevel, shipConfigMaxLevel)
		level = shipConfigMaxLevel
	}
	affinity := defaults.affinity
	if entry.Affinity != nil {
		affinity = *entry.Affinity
	}
	if affinity > 2*maxIntimacy/100 {
		exerciseBotWarning("%s: affinity %d above %d, using %d", at, affinity, 2*maxIntimacy/100, 2*maxIntimacy/100)
		affinity = 2 * maxIntimacy / 100
	}
	ship := db.Ship{
		ID:         shipID,
		TemplateID: templateID,
		Level:      level,
		Energy:     template.Energy,
		Intimacy:   affinity * 100,
		MaxLevel:   max(min(shipConfigMaxLevel, template.MaxLevel), level),
		CreatedAt:  time.Now().Unix(),
	}
	if ship.Intimacy > maxIntimacy {
		ship.Propose = uint32(ship.CreatedAt) // oathed: Ship.propose is when
	}
	if entry.Skin != 0 {
		if exerciseBotSkinFits(entry.Skin, template) {
			ship.SkinID = entry.Skin
		} else {
			exerciseBotWarning("%s: skin %d is no skin of the ship, its own is used", at, entry.Skin)
		}
	}

	gear := entry.Gear
	if gear == nil {
		given := base.equips()
		gear = given[:]
	}
	if len(gear) > shipEquipSlots {
		exerciseBotWarning("%s: %d pieces of gear, a ship has %d slots: the rest left out", at, len(gear), shipEquipSlots)
		gear = gear[:shipEquipSlots]
	}
	var equips []db.ShipEquipment
	for i, equipID := range gear {
		pos := uint32(i + 1)
		if equipID == 0 {
			continue
		}
		if _, known := equipTemplates[equipID]; !known {
			exerciseBotWarning("%s: slot %d left empty: no equip_data_template %d", at, pos, equipID)
			continue
		}
		if !fitsSlot(templateID, equipID, pos) {
			// the type and restrictions are on the +0 (fitsSlot)
			equip := equipTemplates[equipID]
			if equip.Base != 0 {
				equip = equipTemplates[equip.Base]
			}
			if slices.Contains(equip.ShipTypeForbidden, template.Type) {
				exerciseBotWarning("%s: slot %d left empty: equipment %d is forbidden to ship type %d (its ship_type_forbidden)", at, pos, equipID, template.Type)
			} else {
				exerciseBotWarning("%s: slot %d left empty: equipment %d is of type %d, the slot takes types %v", at, pos, equipID, equip.Type, template.slotTypes(pos))
			}
			continue
		}
		equips = append(equips, db.ShipEquipment{ShipID: shipID, Pos: pos, EquipID: equipID})
	}

	enhanced := defaults.enhanced
	if entry.Enhanced != nil {
		enhanced = *entry.Enhanced
	}
	learnt := slices.Clone(template.Skills)
	var strengths []db.ShipStrength
	if blueprint, ok := blueprintConfigs[template.GroupType]; ok && template.blueprint {
		// a research ship developed to the end: its last level (the fate
		// simulation's phases counted after it), and the skills its levels
		// teach or turn into others
		if enhanced {
			strengths = append(strengths, db.ShipStrength{ShipID: shipID, AttrID: blueprint.maxLevel() + uint32(blueprint.maxFate())})
			for _, step := range slices.Concat(blueprint.levels, blueprint.fates) {
				if step.Special != 1 {
					continue
				}
				learnt = append(learnt, step.skills...)
				if len(step.changeSkill) == 2 {
					if at := slices.Index(learnt, step.changeSkill[0]); at >= 0 {
						learnt[at] = step.changeSkill[1]
					}
				}
			}
		}
	} else if strengthen, ok := strengthens[template.StrengthenID]; enhanced && ok && !specialShip(templateID) {
		for i, attr := range shipModAttrs {
			if limit := shipModTopLimit(ship, strengthen, i); limit > 0 {
				strengths = append(strengths, db.ShipStrength{ShipID: shipID, AttrID: attr.id, Exp: limit * shipModExpRatio(ship, strengthen, i)})
			}
		}
	}
	asked := defaults.retrofit
	if entry.Retrofit != nil {
		asked = *entry.Retrofit
	}
	retrofit, taught, retrofitSkin := wholeRetrofit(shipID, templateID, asked)
	learnt = append(learnt, taught...)
	if ship.SkinID == 0 && retrofitSkin != 0 {
		ship.SkinID = retrofitSkin
	}

	skillLevel := cmp.Or(entry.SkillLevel, defaults.skillLevel)
	var shipSkills []db.ShipSkill
	for _, skill := range learnt {
		if slices.ContainsFunc(shipSkills, func(row db.ShipSkill) bool { return row.SkillID == skill }) {
			continue
		}
		shipSkills = append(shipSkills, db.ShipSkill{ShipID: shipID, SkillID: skill, Level: max(1, min(skillLevel, skillMaxLevel(skill)))})
	}

	info := fullShipInfo(ship, equips, shipSkills)
	info.StrengthList = strengthInfo(strengths)
	info.TransformList = transformInfo(retrofit)
	if config, ok := metaShips[template.GroupType]; ok && enhanced {
		// a META ship with every repair made (MetaCharacter reads the list)
		for _, repairs := range config.repairs() {
			info.MetaRepairList = append(info.MetaRepairList, repairs...)
		}
	}
	if entry.Augment != 0 {
		if augment, known := spweapons[entry.Augment]; !known {
			exerciseBotWarning("%s: no augment: no spweapon_data_statistics %d", at, entry.Augment)
		} else if !augment.fits(ship) {
			exerciseBotWarning("%s: no augment: %d is not one the ship can wear", at, entry.Augment)
		} else {
			// at its best: the most its two attributes can roll
			info.Spweapon = &protobuf.SPWEAPONINFO{
				Id: proto.Uint32(shipID), TemplateId: proto.Uint32(entry.Augment),
				Attr_1: proto.Uint32(augment.Random1), Attr_2: proto.Uint32(augment.Random2),
				AttrTemp_1: proto.Uint32(0), AttrTemp_2: proto.Uint32(0), Pt: proto.Uint32(0),
			}
		}
	}
	return info, true
}

// wholeRetrofit is the whole retrofit of a ship at templateID: its nodes at
// their last level (the ones a later node replaces left out, as doing them in
// order leaves them), the skills they teach and the skin they put on. A
// retrofit that moves the ship to another template is done when templateID is
// that template; one that keeps the template, when asked. Nothing otherwise.
func wholeRetrofit(shipID, templateID uint32, asked bool) ([]db.ShipTransform, []uint32, uint32) {
	nodes := transformGroups[shipGroup(templateID)]
	if len(nodes) == 0 {
		return nil, nil, 0
	}
	turned := uint32(0)
	for _, id := range nodes {
		for _, pair := range transforms[id].ShipID {
			if len(pair) >= 2 {
				turned = pair[1]
			}
		}
	}
	if templateID != turned && (turned != 0 || !asked) {
		return nil, nil, 0
	}
	levels, removed := map[uint32]uint32{}, map[uint32]bool{}
	var skills []uint32
	skin := uint32(0)
	for progress := true; progress; {
		progress = false
		for _, id := range nodes {
			config := transforms[id]
			if removed[id] || levels[id] != 0 || config.MaxLevel == 0 {
				continue
			}
			ready := true
			for _, condition := range config.ConditionID {
				if levels[condition] == 0 && !removed[condition] {
					ready = false
				}
			}
			if !ready {
				continue
			}
			levels[id] = config.MaxLevel
			for _, gone := range config.EditTrans {
				delete(levels, gone)
				removed[gone] = true
			}
			if config.SkillID != 0 {
				skills = append(skills, config.SkillID)
			}
			if config.SkinID != 0 {
				skin = config.SkinID
			}
			progress = true
		}
	}
	rows := make([]db.ShipTransform, 0, len(levels))
	for _, id := range nodes {
		if level := levels[id]; level != 0 {
			rows = append(rows, db.ShipTransform{ShipID: shipID, TransformID: id, Level: level})
		}
	}
	return rows, skills, skin
}

// localWithExerciseBots is listExerciseStandings' hook (exercise.go): the
// commanders' standings with the exercise bots ranked among them.
func localWithExerciseBots(rows []db.ListExerciseStandingsRow, err error) (exerciseStandings, error) {
	if err != nil {
		return nil, err
	}
	return withExerciseBots(rows), nil
}

// localBotTarget is targetInfo's hook: an exercise bot as a rival, from its
// file, false for a commander.
func localBotTarget(standings exerciseStandings, id uint32) (*protobuf.TARGETINFO, uint32, bool) {
	if info, levels, ok := ladderTarget(standings, id, serverNow()); ok {
		return info, levels, true
	}
	bot := exerciseBotOf(id)
	if bot == nil {
		return nil, 0, false
	}
	return bot.targetInfo(standings), bot.levels, true
}

// localRivalPool is how many standings around the commander pickRivals draws
// its rivals from (exercise_bots.json rival_pool; 2 x exerciseRivals, as
// upstream, without the file).
func localRivalPool() int {
	return exerciseRivalPool
}

// localBotArenaRank is handleArenaRank's hook: an exercise bot's row of the
// leaderboard, with its portrait (it has no commander row), false for a
// commander.
func localBotArenaRank(row db.ListExerciseStandingsRow) (*protobuf.ARENARANK, bool) {
	if display, ok := ladderDisplay(row.ID, serverNow()); ok {
		return &protobuf.ARENARANK{
			Id: proto.Uint32(row.ID), Level: proto.Uint32(row.Level), Name: proto.String(row.Name),
			Score: proto.Uint32(uint32(row.Score)), Display: display,
		}, true
	}
	bot := exerciseBotOf(row.ID)
	if bot == nil {
		return nil, false
	}
	return &protobuf.ARENARANK{
		Id:      proto.Uint32(row.ID),
		Level:   proto.Uint32(row.Level),
		Name:    proto.String(row.Name),
		Score:   proto.Uint32(uint32(row.Score)),
		Display: bot.display(),
	}, true
}

// localRival is what the back-office shows of a rival that is an exercise
// bot (ExerciseRival embeds it): Bot (exercise_bots.json, no commander to
// open), its tier, and its portrait IconShip and IconSkin.
type localRival = rivalExtra

// localRivalOf is a rival's localRival, empty for a commander.
func localRivalOf(id uint32) rivalExtra {
	if display, ok := ladderDisplay(id, serverNow()); ok {
		return localRival{Bot: true, Tier: "census", IconShip: display.GetIcon(), IconSkin: display.GetSkin()}
	}
	bot := exerciseBotOf(id)
	if bot == nil {
		return localRival{}
	}
	return localRival{Bot: true, Tier: bot.tier, IconShip: bot.icon, IconSkin: bot.skin}
}

// The layer comes in through the engine's extension points.
func init() {
	exerciseStandingsExt = localWithExerciseBots
	exerciseTargetExt = localBotTarget
	exerciseRivalPoolExt = localRivalPool
	exerciseArenaRankExt = localBotArenaRank
	rivalExtraExt = localRivalOf
	standingNotCommanderExt = func(id uint32) bool { return exerciseBotOf(id) != nil || isLadderBot(id) }
	exerciseDuelExt = localExerciseDuel
	exerciseInfoSentExt = localWatchExercise
}

// exerciseUnusedKey is the settings value with the attempts each commander
// let run out this season.
const exerciseUnusedKey = "local_exercise_unused"

// exerciseUnused is a commander's attempts that ran out unused: the season
// they are of, when it last fought an exercise and the attempts it had left
// then, and how many ran out since the season began that no win took yet.
type exerciseUnused struct {
	Season int64  `json:"season"`
	At     int64  `json:"at"`
	Stock  uint32 `json:"stock"`
	Pool   uint32 `json:"pool"`
}

// localExerciseDuel is what an exercise the commander just fought adds to
// its season score (finishDuel's hook): what the formula gives a win, times
// player_gain, and once more for each attempt that ran out unused it takes
// (unused_attempts at most a win). The attempts run out when a refill finds
// them full: counted from the last exercise fought, or from the season's
// start for the first one.
func localExerciseDuel(tx *Tx, state db.CommanderExercise, win bool, gain uint32, now time.Time) (uint32, error) {
	if exerciseUnusedAttempts == 0 {
		return localPlayerGain(gain), nil
	}
	all := map[uint32]exerciseUnused{}
	raw, err := tx.GetLocalSetting(tx.ctx, exerciseUnusedKey)
	if err != nil {
		return 0, err
	}
	if len(raw) > 0 && json.Unmarshal(raw, &all) != nil {
		all = map[uint32]exerciseUnused{} // unreadable: the count starts over
	}
	entry := all[state.CommanderID]
	if entry.Season != state.Season {
		// a new season gives exerciseRefillCount attempts (loadExercise)
		entry = exerciseUnused{Season: state.Season, At: state.Season, Stock: exerciseRefillCount}
	}
	stock := entry.Stock
	for next := nextExerciseReset(time.Unix(entry.At, 0).In(now.Location())); !next.After(now); next = nextExerciseReset(next) {
		filled := min(stock+exerciseRefillCount, exerciseFightCount)
		entry.Pool += stock + exerciseRefillCount - filled
		stock = filled
	}
	entry.At, entry.Stock = now.Unix(), state.FightCount
	gain = localPlayerGain(gain)
	if win && gain > 0 {
		taken := min(entry.Pool, exerciseUnusedAttempts)
		entry.Pool -= taken
		gain *= 1 + taken
	}
	all[state.CommanderID] = entry
	if raw, err = json.Marshal(all); err != nil {
		return 0, err
	}
	return gain, tx.SetLocalSetting(tx.ctx, exerciseUnusedKey, raw)
}

// localPlayerGain is what a commander's win adds to its season score:
// exercise_bots.json player_gain times what the formula gives (1 at least for
// a win that gave something).
func localPlayerGain(gain uint32) uint32 {
	if exercisePlayerGain == 1 || gain == 0 {
		return gain
	}
	return max(uint32(math.Round(float64(gain)*exercisePlayerGain)), 1)
}
