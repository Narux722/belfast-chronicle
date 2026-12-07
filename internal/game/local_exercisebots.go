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

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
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
	RivalPool int                 `json:"rival_pool"`
	Bots      []exerciseBotConfig `json:"bots"`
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
	if len(exerciseBotList) == 0 {
		return standings
	}
	for _, bot := range exerciseBotList {
		standings = append(standings, db.ListExerciseStandingsRow{ID: bot.id, Name: bot.name, Level: bot.level, Score: int64(bot.score)})
	}
	slices.SortStableFunc(standings, func(a, b db.ListExerciseStandingsRow) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return int(int64(a.ID) - int64(b.ID))
	})
	return standings
}

// exerciseBotWarning logs a problem of the file: what was left out and why.
func exerciseBotWarning(format string, args ...any) {
	logger.LogEvent("Exercise", "Bots", exerciseBotsFile+": "+fmt.Sprintf(format, args...), logger.LOG_LEVEL_WARN)
}

// loadExerciseBots reads exercise_bots.json, after the ship, skill and
// equipment tables (it checks the bots against them). No file is no bot. A
// file that isn't JSON stops the server; a bot or a ship the tables refuse
// is left out with a warning, the rest loads.
func loadExerciseBots() error {
	exerciseBots, exerciseBotList, exerciseRivalPool = nil, nil, exerciseRivalPoolDefault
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
	names, err := exerciseBotShipNames()
	if err != nil {
		return err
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
	level := logger.LOG_LEVEL_INFO
	if skipped > 0 {
		level = logger.LOG_LEVEL_WARN
	}
	logger.LogEvent("Exercise", "Bots", summary, level)
	return nil
}

// decodeExerciseBots decodes the file, a syntax or type error told with its
// line and column. An unknown field (a typo of one) is a warning: it is
// ignored and the rest decoded.
func decodeExerciseBots(raw []byte, config *exerciseBotsConfig) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(config)
	if err != nil && strings.HasPrefix(err.Error(), "json: unknown field") {
		exerciseBotWarning("%s ignored (a typo?)", strings.TrimPrefix(err.Error(), "json: "))
		*config = exerciseBotsConfig{}
		err = json.Unmarshal(raw, config)
	}
	if err == nil {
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

	skillLevel := cmp.Or(entry.SkillLevel, defaults.skillLevel)
	shipSkills := make([]db.ShipSkill, len(template.Skills))
	for i, skill := range template.Skills {
		shipSkills[i] = db.ShipSkill{ShipID: shipID, SkillID: skill, Level: max(1, min(skillLevel, skillMaxLevel(skill)))}
	}

	enhanced := defaults.enhanced
	if entry.Enhanced != nil {
		enhanced = *entry.Enhanced
	}
	var strengths []db.ShipStrength
	if strengthen, ok := strengthens[template.StrengthenID]; enhanced && ok && !specialShip(templateID) {
		for i, attr := range shipModAttrs {
			if limit := shipModTopLimit(ship, strengthen, i); limit > 0 {
				strengths = append(strengths, db.ShipStrength{ShipID: shipID, AttrID: attr.id, Exp: limit * shipModExpRatio(ship, strengthen, i)})
			}
		}
	}

	info := fullShipInfo(ship, equips, shipSkills)
	info.StrengthList = strengthInfo(strengths)
	return info, true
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
	standingNotCommanderExt = func(id uint32) bool { return exerciseBotOf(id) != nil }
}
