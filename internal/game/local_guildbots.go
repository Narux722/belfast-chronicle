//go:build !core

package game

// Guild bots (local): made-up members in the guild of a commander playing
// alone (server content guild_bots.json), who appear in its member list and
// do each day what a member does for the guild: their donations (funds,
// tech points, guild exp, their liveness and the donation rank), their share
// of the weekly guild mission and, while an operation runs, joining it,
// dispatching fleets to its missions and fighting its boss. Now and then one
// says something in the guild chat.
//
// A bot is no commander: guild_members references commanders, and a
// commander row would put the bots in every system that lists commanders
// (exercise standings, rankings, the back-office, friends). So a bot is
// virtual, as the exercise bots are: its own id range (guildBotBase), no
// account, never online in the server's sense (game.isOnline is false), and
// its state (name, duty, liveness, what it did today) is a JSON value of the
// settings table, written in the same transaction as what it does. What a bot
// does goes to the guild's own tables, which don't reference commanders: the
// funds and their log, the rank scores, the weekly mission, the operation's
// members, ships and boss damage, the guild log and chat. The guild packets
// add the bots where they list members (guildInfo, guildBaseInfo, the chat
// list), the members page's buttons take them (duty, fire, profile card), and
// guildbotstick.go makes them act every tick_minutes and at the commander's
// login.
//
// <data dir>/<region>/server/guild_bots.json (off without it, with
// "enabled": false or with an error in it: logged, the server starts anyway).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	guildBotsFile = "guild_bots.json"
	// guildBotsSettingKey is the settings row holding the bots' state
	guildBotsSettingKey = "local_guild_bots"
	// guildBotBase plus a bot's key (generation x 1000 + slot) is its member
	// id: above the commanders' and the exercise bots' (exerciseBotBase)
	guildBotBase = 1_100_000_000
	guildBotSpan = 1_000_000
	// guildBotShipBase plus a bot's key x 100 plus fleet x 10 plus the ship's
	// place is a ship id of the fleets it dispatches: above the ships table's
	// and the exercise bots' (exerciseBotShipBase)
	guildBotShipBase = 2_100_000_000
	// guildBotMaxSlot caps the bots' slots (a guild holds 40 members at
	// level 10, more with technologies)
	guildBotMaxSlot = 60
	// guildBotJoinSession is how long a bot stays online after joining
	guildBotJoinSession = 45 * 60
)

// guildBotsConfig is guild_bots.json, its defaults filled in.
type guildBotsConfig struct {
	Comment json.RawMessage `json:"_comment"`
	Enabled bool            `json:"enabled"`
	// whose guild the bots are in (they follow it to a new guild)
	CommanderID uint32 `json:"commander_id"`
	// how many bots, within the guild's seats left by its real members
	Count int `json:"count"`
	// minutes between two ticks, and how many hours of activity a tick or
	// a login catches up after the server was off
	TickMinutes     int `json:"tick_minutes"`
	CatchupMaxHours int `json:"catchup_max_hours"`
	// the duties of the first bots (the rest are ordinary members; bots
	// joining later start as recruits)
	Deputies int `json:"deputies"`
	Picked   int `json:"picked"`
	// commander levels drawn for the bots
	LevelMin uint32 `json:"level_min"`
	LevelMax uint32 `json:"level_max"`
	// the hours (server time) the bots' sessions fall in, and the chance a
	// bot skips a day
	ActiveFromHour int `json:"active_from_hour"`
	ActiveToHour   int `json:"active_to_hour"`
	SkipDayPercent int `json:"skip_day_percent"`
	// what a bot does in a day (a week for weekly tasks)
	DonationsPerDay    int `json:"donations_per_day"`
	DailyTasksPerDay   int `json:"daily_tasks_per_day"`
	WeeklyTasksPerWeek int `json:"weekly_tasks_per_week"`
	MissionPerDay      int `json:"mission_completions_per_day"`
	// in a running operation
	OperationJoin      bool  `json:"operation_join"`
	OperationDispatch  bool  `json:"operation_dispatch"`
	OperationBoss      bool  `json:"operation_boss"`
	BossDamagePercent  []int `json:"boss_damage_percent"`
	BossLeaveHPPercent int   `json:"boss_leave_hp_percent"`
	// operation_anytime: the bots take part in the running operation at
	// every tick, online or not (they join it and fight its boss), and only
	// dispatch to missions a member already started (never one first)
	OperationAnytime bool `json:"operation_anytime"`
	// the guild chat: the chance an online bot says a line at a tick
	ChatPercent int      `json:"chat_percent"`
	ChatOnJoin  bool     `json:"chat_on_join"`
	ChatLines   []string `json:"chat_lines"`
	ChatGreets  []string `json:"chat_greetings"`
	// hours before a fired bot's seat takes a new recruit (0 never)
	ReplaceFiredHours int `json:"replace_fired_hours"`
	// a guild_mission_template id a deputy bot picks when the week has no
	// mission after pick_after_hours (0 never: the commander picks)
	PickWeeklyMission uint32 `json:"pick_weekly_mission"`
	PickAfterHours    int    `json:"pick_after_hours"`
	// the pools names, flagships and manifestos are drawn from
	Names      []string `json:"names"`
	Flagships  []uint32 `json:"flagships"`
	Manifestos []string `json:"manifestos"`
	// per slot (from 1) overrides of the drawn identity
	Bots []guildBotEntry `json:"bots"`
	// true gives each slot the name, level and flagship of the bot the census
	// seats there (bot_census.json, the home guild's seats), where bots
	// doesn't say: the guild's members are then the same bots met elsewhere
	Census bool `json:"census"`

	// what loading worked out
	ships     []uint32 // the flagships a ship can be, max limit break when it can
	bossMin   int
	bossMax   int
	shipLevel uint32
	groups    uint32 // ship groups in the archive, for the profile card
}

type guildBotEntry struct {
	Comment   json.RawMessage `json:"_comment"`
	Name      string          `json:"name"`
	Level     uint32          `json:"level"`
	Flagship  uint32          `json:"flagship"`
	Manifesto *string         `json:"manifesto"`
}

func defaultGuildBotsConfig() guildBotsConfig {
	return guildBotsConfig{
		CommanderID: 1, Count: 8, TickMinutes: 30, CatchupMaxHours: 24,
		Deputies: 1, Picked: 2, LevelMin: 45, LevelMax: 120,
		ActiveFromHour: 7, ActiveToHour: 24, SkipDayPercent: 10,
		DonationsPerDay: 3, DailyTasksPerDay: 6, WeeklyTasksPerWeek: 3, MissionPerDay: 2,
		OperationJoin: true, OperationDispatch: true, OperationBoss: true,
		BossDamagePercent: []int{2, 5}, BossLeaveHPPercent: 10,
		ChatPercent: 5, ChatOnJoin: true, ReplaceFiredHours: 24, PickAfterHours: 12,
	}
}

var defaultGuildBotNames = []string{
	"Shikikan", "KagaMain", "TeaTimeBelfast", "IronBlood88", "UnicornHugs", "LaffeyNap",
	"AkagiFox", "PrinzEugenX", "HoodSalute", "CV6Enterprise", "Z23Study", "AyanamiDemon",
	"JavelinSpear", "SiriusMaid", "NJBunny", "ClevelandBro", "YukikazeLuck", "TaihouNoMore",
	"OilAddict", "CubeHoarder", "NeptuneSama", "SakuraAdmiral", "RoyalNavyFan", "EagleUnion42",
}

// defaultGuildBotFlagships are ship_data_template ids (base ones; the max
// limit break is used when the ship has one): Belfast, Enterprise, Prinz
// Eugen, Hood, Akagi, Kaga, Illustrious, Atago, New Jersey, Unicorn,
// Bismarck, Sirius, Cleveland, Taihou, Yukikaze, Javelin, Laffey, Ayanami,
// Z23, Formidable
var defaultGuildBotFlagships = []uint32{
	202121, 107061, 403031, 204031, 307011, 307021, 207031, 303121, 105171, 206031,
	405011, 202201, 102091, 307071, 301161, 201211, 101171, 301051, 401231, 207051,
}

var defaultGuildBotManifestos = []string{
	"", "Daily donations, every day.", "Oil is life.", "Farming the event, send help.", "",
	"Here for the operations!", "Collecting them all.", "", "Will do the weekly mission.", "o7",
}

var defaultGuildBotChat = []string{
	"Morning everyone!", "Donated for today o7", "Anyone doing the operation?", "Good luck with your pulls!",
	"gn all", "Finally got her to 120!", "Weekly mission is going well", "Back from work, time for dailies",
	"The boss is getting low, nice work", "Thanks for running the guild, commander!", "Event farming again...",
	"Just got a new ship, so happy", "Remember to collect the supplies", "Out of oil again lol",
}

var defaultGuildBotGreetings = []string{"Hello everyone!", "Hi! Glad to be here", "Hello o/", "Hi all, nice to meet you"}

// guildBotsConf is the loaded guild_bots.json, nil when the bots are off.
var guildBotsConf *guildBotsConfig

// guildBots is the bots' runtime: one change at a time (a tick, a login
// catch-up, the commander setting a duty or firing one), and the client of
// the commander that loaded its guild in this connection (the pushes go to
// it only: SC_60008 needs the guild loaded).
var guildBots struct {
	mu   sync.Mutex
	seen atomic.Pointer[connection.Client]
	view atomic.Pointer[guildBotsView]
}

func guildBotsWarning(format string, args ...any) {
	logger.WithFields("GuildBots").Warn(guildBotsFile + ": " + fmt.Sprintf(format, args...))
}

// loadGuildBots reads server/guild_bots.json, after the ship and guild
// tables. A missing file, "enabled": false or an error in the file leaves the
// bots off (logged); it never stops the server.
func loadGuildBots() error {
	guildBotsConf = nil
	guildBots.view.Store(nil)
	raw, err := gamedata.ServerFile(guildBotsFile)
	if err != nil {
		guildBotsWarning("%v (off)", err)
		return nil
	}
	if raw == nil {
		logger.WithFields("GuildBots").Info("off (no " + guildBotsFile + ")")
		return nil
	}
	config := defaultGuildBotsConfig()
	if err := decodeGuildBots(raw, &config); err != nil {
		logger.WithFields("GuildBots").Warn(guildBotsFile + ": " + err.Error() + " (off)")
		return nil
	}
	if !config.Enabled {
		logger.WithFields("GuildBots").Info("off (enabled: false)")
		return nil
	}
	config.check()
	guildBotsConf = &config
	ops := []string{}
	for name, on := range map[string]bool{"join": config.OperationJoin, "dispatch": config.OperationDispatch, "boss": config.OperationBoss, "anytime": config.OperationAnytime} {
		if on {
			ops = append(ops, name)
		}
	}
	slices.Sort(ops)
	opsText := strings.Join(ops, ", ")
	if opsText == "" {
		opsText = "none"
	}
	pick := "the commander picks the weekly mission"
	if config.PickWeeklyMission != 0 {
		pick = fmt.Sprintf("a deputy picks weekly mission %d after %d h", config.PickWeeklyMission, config.PickAfterHours)
	}
	logger.WithFields("GuildBots").Info(fmt.Sprintf(
		"on: %d bots in commander %d's guild (levels %d-%d, %d deputies, %d picked), a tick every %d min, catch-up up to %d h; a day: %d donations, %d daily tasks, %d mission completions, %d weekly tasks a week; operations: %s (boss %d-%d%%, leaves %d%% hp); chat %d%%; %s",
		config.Count, config.CommanderID, config.LevelMin, config.LevelMax, config.Deputies, config.Picked,
		config.TickMinutes, config.CatchupMaxHours, config.DonationsPerDay, config.DailyTasksPerDay, config.MissionPerDay,
		config.WeeklyTasksPerWeek, opsText, config.bossMin, config.bossMax,
		config.BossLeaveHPPercent, config.ChatPercent, pick))
	return nil
}

// decodeGuildBots decodes the file over the defaults; a syntax or type error
// is returned with its line and column. A key it doesn't know (a typo of
// one) is an error too, so the bots stay off; the keys that start with "_"
// are notes.
func decodeGuildBots(raw []byte, config *guildBotsConfig) error {
	loose := *config
	err := json.Unmarshal(raw, &loose)
	if err == nil {
		strict := *config
		if err := gamedata.DecodeStrict(raw, &strict); err != nil {
			return fmt.Errorf("%w (a typo?)", err)
		}
		*config = strict
		return nil
	}
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		line, column := jsonPosition(raw, syntax.Offset)
		return fmt.Errorf("line %d, column %d: %w", line, column, err)
	case errors.As(err, &kind):
		line, column := jsonPosition(raw, kind.Offset)
		return fmt.Errorf("line %d, column %d: %s takes a %s, not a JSON %s", line, column, kind.Field, kind.Type, kind.Value)
	}
	return err
}

// clampInt keeps a setting within [low, high], with a warning.
func clampInt(name string, value *int, low, high int) {
	if *value < low || *value > high {
		fixed := min(max(*value, low), high)
		guildBotsWarning("%s %d out of %d-%d, using %d", name, *value, low, high, fixed)
		*value = fixed
	}
}

// check corrects what is out of range (with a warning) and works out the
// flagship pool.
func (config *guildBotsConfig) check() {
	if config.CommanderID == 0 {
		config.CommanderID = 1
	}
	clampInt("count", &config.Count, 0, guildBotMaxSlot)
	clampInt("tick_minutes", &config.TickMinutes, 1, 24*60)
	clampInt("catchup_max_hours", &config.CatchupMaxHours, 0, 7*24)
	clampInt("deputies", &config.Deputies, 0, 4)
	clampInt("picked", &config.Picked, 0, guildBotMaxSlot)
	clampInt("active_from_hour", &config.ActiveFromHour, 0, 23)
	clampInt("active_to_hour", &config.ActiveToHour, config.ActiveFromHour+1, 24)
	clampInt("skip_day_percent", &config.SkipDayPercent, 0, 100)
	clampInt("donations_per_day", &config.DonationsPerDay, 0, int(guildDonateTaskNum))
	clampInt("daily_tasks_per_day", &config.DailyTasksPerDay, 0, 15)
	clampInt("weekly_tasks_per_week", &config.WeeklyTasksPerWeek, 0, 30)
	clampInt("mission_completions_per_day", &config.MissionPerDay, 0, 20)
	clampInt("boss_leave_hp_percent", &config.BossLeaveHPPercent, 0, 100)
	clampInt("chat_percent", &config.ChatPercent, 0, 100)
	clampInt("replace_fired_hours", &config.ReplaceFiredHours, 0, 24*365)
	clampInt("pick_after_hours", &config.PickAfterHours, 0, 7*24)
	maxLevel := max(commanderMaxLevel, 1)
	config.LevelMin = min(max(config.LevelMin, 1), maxLevel)
	config.LevelMax = min(max(config.LevelMax, config.LevelMin), maxLevel)
	config.shipLevel = max(min(config.LevelMax, shipConfigMaxLevel), 1)
	config.bossMin, config.bossMax = 2, 5
	switch len(config.BossDamagePercent) {
	case 0:
		config.bossMin, config.bossMax = 0, 0
	case 1:
		config.bossMin, config.bossMax = config.BossDamagePercent[0], config.BossDamagePercent[0]
	default:
		config.bossMin, config.bossMax = config.BossDamagePercent[0], config.BossDamagePercent[1]
	}
	clampInt("boss_damage_percent min", &config.bossMin, 0, 100)
	clampInt("boss_damage_percent max", &config.bossMax, config.bossMin, 100)
	if config.PickWeeklyMission != 0 {
		if _, ok := guildMissions[config.PickWeeklyMission]; !ok {
			guildBotsWarning("pick_weekly_mission %d is no guild_mission_template id, the commander picks", config.PickWeeklyMission)
			config.PickWeeklyMission = 0
		}
	}
	if len(config.Names) == 0 {
		config.Names = defaultGuildBotNames
	}
	if len(config.ChatLines) == 0 {
		config.ChatLines = defaultGuildBotChat
	}
	if len(config.ChatGreets) == 0 {
		config.ChatGreets = defaultGuildBotGreetings
	}
	if config.Manifestos == nil {
		config.Manifestos = defaultGuildBotManifestos
	}
	pool := config.Flagships
	if len(pool) == 0 {
		pool = defaultGuildBotFlagships
	}
	config.ships = nil
	for _, id := range pool {
		if ship, ok := guildBotShip(id); ok {
			config.ships = append(config.ships, ship)
		} else {
			guildBotsWarning("flagship %d is no ship_data_template a ship can be, left out", id)
		}
	}
	if len(config.ships) == 0 {
		config.ships = []uint32{101171} // Laffey, GuildMember's own fallback
	}
	if config.Census {
		if census := botCensus(); census == nil {
			guildBotsWarning("census: true, but there is no usable %s: the identities are drawn", botCensusFile)
		} else {
			for seat, bot := range census.homeBots() {
				if seat == 0 || seat > guildBotMaxSlot {
					continue
				}
				for uint32(len(config.Bots)) < seat {
					config.Bots = append(config.Bots, guildBotEntry{})
				}
				entry := &config.Bots[seat-1]
				if strings.TrimSpace(entry.Name) == "" {
					entry.Name = bot.name
				}
				if entry.Level == 0 {
					entry.Level = bot.level
				}
				if entry.Flagship == 0 {
					entry.Flagship = bot.fleets[0].main[0].GetTemplateId()
				}
			}
		}
	}
	for i, entry := range config.Bots {
		if entry.Flagship != 0 {
			if ship, ok := guildBotShip(entry.Flagship); ok {
				config.Bots[i].Flagship = ship
			} else {
				guildBotsWarning("bots[%d] flagship %d is no ship_data_template a ship can be, one is drawn", i, entry.Flagship)
				config.Bots[i].Flagship = 0
			}
		}
		if entry.Level != 0 {
			config.Bots[i].Level = min(entry.Level, maxLevel)
		}
	}
	groups := map[uint32]bool{}
	for _, template := range ownableShips {
		groups[template.GroupType] = true
	}
	config.groups = uint32(len(groups))
}

// guildBotShip is the ship a flagship id is shown as: its max limit break
// (the next ids of its group, the stars the member card draws) when one
// exists, false when the id can't be a ship.
func guildBotShip(id uint32) (uint32, bool) {
	template, ok := ownableShip(id)
	if !ok {
		return 0, false
	}
	best := id
	for next := id + 1; next <= id+3; next++ {
		if other, ok := ownableShip(next); ok && other.GroupType == template.GroupType {
			best = next
		}
	}
	if _, ok := guildShipAttrs[best]; !ok {
		return id, true
	}
	return best, true
}

// guildBotsState is the bots' state, the settings value guildBotsSettingKey.
type guildBotsState struct {
	// the guild they are in (0 none) and when they last acted
	GuildID  uint32          `json:"guild_id"`
	LastTick int64           `json:"last_tick"`
	Bots     []*guildBotData `json:"bots"`
}

// guildBotData is a bot: who it is, its membership and what it did.
type guildBotData struct {
	Slot      uint32 `json:"slot"`
	Gen       uint32 `json:"gen"`
	Name      string `json:"name"`
	Level     uint32 `json:"level"`
	Icon      uint32 `json:"icon"`
	Marry     uint32 `json:"marry"`
	Manifesto string `json:"manifesto"`
	Duty      uint32 `json:"duty"`
	Liveness  uint32 `json:"liveness"`
	JoinTime  uint32 `json:"join_time"`
	// when it quit or was fired (0 a member)
	LeftAt int64 `json:"left_at,omitempty"`
	Fired  bool  `json:"fired,omitempty"`
	// online as the commander was last told
	Online bool `json:"online,omitempty"`
	// today's counts (Day the server midnight they are for), this week's
	// weekly tasks, this month's operations joined, the last dispatch
	Day          int64  `json:"day"`
	Donations    uint32 `json:"donations"`
	DailyTasks   uint32 `json:"daily_tasks"`
	Missions     uint32 `json:"missions"`
	Week         int64  `json:"week"`
	WeeklyTasks  uint32 `json:"weekly_tasks"`
	Month        int64  `json:"month"`
	OpJoins      uint32 `json:"op_joins"`
	LastDispatch int64  `json:"last_dispatch"`
}

func (bot *guildBotData) key() uint32 { return bot.Gen*1000 + bot.Slot }
func (bot *guildBotData) id() uint32  { return guildBotBase + bot.key() }

// commander is the bot as the guild log and the funds log name it.
func (bot *guildBotData) commander() db.Commander { return db.Commander{ID: bot.id(), Name: bot.Name} }

// isGuildBotID tells whether a member id is a guild bot's.
func isGuildBotID(id uint32) bool { return id >= guildBotBase && id < guildBotBase+guildBotSpan }

// active is the state's bot of member id still in the guild, nil otherwise.
func (state *guildBotsState) active(id uint32) *guildBotData {
	for _, bot := range state.Bots {
		if bot.LeftAt == 0 && bot.id() == id {
			return bot
		}
	}
	return nil
}

// members are the bots in the guild, by slot.
func (state *guildBotsState) members() []*guildBotData {
	var bots []*guildBotData
	for _, bot := range state.Bots {
		if bot.LeftAt == 0 {
			bots = append(bots, bot)
		}
	}
	slices.SortFunc(bots, func(a, b *guildBotData) int { return int(a.Slot) - int(b.Slot) })
	return bots
}

func loadGuildBotsState(ctx context.Context, queries *db.Queries) (*guildBotsState, error) {
	raw, err := queries.GetLocalSetting(ctx, guildBotsSettingKey)
	if err != nil {
		return nil, err
	}
	state := &guildBotsState{}
	if raw == nil {
		return state, nil
	}
	if err := json.Unmarshal(raw, state); err != nil {
		guildBotsWarning("the saved state is unreadable (%v): the bots start over", err)
		return &guildBotsState{}, nil
	}
	return state, nil
}

func saveGuildBotsState(ctx context.Context, queries *db.Queries, state *guildBotsState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return queries.SetLocalSetting(ctx, guildBotsSettingKey, raw)
}

// guildBotsView is the committed state the guild packets read: the guild
// and its bots, copies.
type guildBotsView struct {
	guildID uint32
	bots    []guildBotData
}

// setGuildBotsView publishes a committed state.
func setGuildBotsView(state *guildBotsState) {
	view := &guildBotsView{guildID: state.GuildID}
	for _, bot := range state.members() {
		view.bots = append(view.bots, *bot)
	}
	guildBots.view.Store(view)
}

// guildBotsIn are the bots in guild guildID, none when they are off or in
// another guild.
func guildBotsIn(guildID uint32) []guildBotData {
	if guildBotsConf == nil {
		return nil
	}
	view := guildBots.view.Load()
	if view == nil || view.guildID != guildID || guildID == 0 {
		return nil
	}
	return view.bots
}

// guildBotsNow are the bots in the commander's guild as last committed, none
// when they are off.
func guildBotsNow() []guildBotData {
	if guildBotsConf == nil {
		return nil
	}
	view := guildBots.view.Load()
	if view == nil || view.guildID == 0 {
		return nil
	}
	return view.bots
}

// guildBotCount is how many bots guild guildID has, for its member count.
func guildBotCount(guildID uint32) uint32 { return uint32(len(guildBotsIn(guildID))) }

// guildBotLookup is the bot of member id in whatever guild it is.
func guildBotLookup(id uint32) (guildBotData, bool) {
	if guildBotsConf == nil || !isGuildBotID(id) {
		return guildBotData{}, false
	}
	view := guildBots.view.Load()
	if view == nil {
		return guildBotData{}, false
	}
	for _, bot := range view.bots {
		if bot.id() == id {
			return bot, true
		}
	}
	return guildBotData{}, false
}

// guildBotsSeen records that the commander's client loaded its guild
// (SC_60000 with a guild sent): the ticks' pushes go to that client.
func guildBotsSeen(client *connection.Client) {
	if guildBotsConf != nil && client.CommanderID == guildBotsConf.CommanderID {
		guildBots.seen.Store(client)
	}
}

// guildBotHash is a number drawn from the bot's key and some salt, the same
// every time: what the bot's identity and fleets are made of.
func guildBotHash(key uint32, salt string) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%s", key, salt)
	return h.Sum64()
}

// botSpan is a stretch of time a bot is online, unix seconds [from, to).
type botSpan struct{ from, to int64 }

// sessions are a bot's online stretches on the server day starting at day:
// none on a skipped day, else 1 to 3 of 20 to 90 minutes between
// active_from_hour and active_to_hour, plus the time after it joined. The
// same every time for a bot and a day.
func (config *guildBotsConfig) sessions(bot *guildBotData, day time.Time) []botSpan {
	dayStart, dayEnd := day.Unix(), day.AddDate(0, 0, 1).Unix()
	r := rand.New(rand.NewPCG(guildBotHash(bot.key(), "day"), uint64(dayStart)))
	var spans []botSpan
	if r.IntN(100) >= config.SkipDayPercent {
		from := dayStart + int64(config.ActiveFromHour)*3600
		to := min(dayStart+int64(config.ActiveToHour)*3600, dayEnd)
		for range 1 + r.IntN(3) {
			length := int64(20+r.IntN(71)) * 60
			start := from + r.Int64N(max(to-from-length, 1))
			spans = append(spans, botSpan{start, min(start+length, dayEnd)})
		}
	}
	if join := int64(bot.JoinTime); join+guildBotJoinSession > dayStart && join < dayEnd {
		spans = append(spans, botSpan{max(join, dayStart), min(join+guildBotJoinSession, dayEnd)})
	}
	slices.SortFunc(spans, func(a, b botSpan) int { return int(a.from - b.from) })
	var merged []botSpan
	for _, span := range spans {
		if n := len(merged); n > 0 && span.from <= merged[n-1].to {
			merged[n-1].to = max(merged[n-1].to, span.to)
			continue
		}
		merged = append(merged, span)
	}
	return merged
}

// overlap is how long the spans cover of [from, to).
func overlap(spans []botSpan, from, to int64) int64 {
	total := int64(0)
	for _, span := range spans {
		if a, b := max(span.from, from), min(span.to, to); b > a {
			total += b - a
		}
	}
	return total
}

// presence tells whether the bot is online at now and when it was last seen
// (its last session's end, the time it joined before any).
func (config *guildBotsConfig) presence(bot *guildBotData, now time.Time) (bool, uint32) {
	t := now.Unix()
	day := startOfDay(now)
	for back := range 8 {
		d := day.AddDate(0, 0, -back)
		if d.AddDate(0, 0, 1).Unix() <= int64(bot.JoinTime) {
			break
		}
		spans := config.sessions(bot, d)
		for i := len(spans) - 1; i >= 0; i-- {
			span := spans[i]
			if span.from > t || span.to <= int64(bot.JoinTime) {
				continue
			}
			if t < span.to {
				return true, uint32(t)
			}
			return false, uint32(span.to)
		}
	}
	return false, bot.JoinTime
}

// display is the bot's DISPLAYINFO: its flagship.
func (bot *guildBotData) display() *protobuf.DISPLAYINFO {
	return &protobuf.DISPLAYINFO{
		Icon: proto.Uint32(bot.Icon), Skin: proto.Uint32(0),
		IconFrame: proto.Uint32(defaultAppearance), ChatFrame: proto.Uint32(defaultAppearance),
		MarryFlag: proto.Uint32(bot.Marry),
	}
}

// guildBotMemberInfo is the bot as GuildMember.New reads it (duty 0 one
// that left).
func guildBotMemberInfo(bot *guildBotData, now time.Time) *protobuf.MEMBER_INFO {
	online, seen := guildBotsConf.presence(bot, now)
	duty := bot.Duty
	if bot.LeftAt != 0 {
		duty, online = 0, false
	}
	var flag uint32
	if online {
		flag = 1
	}
	return &protobuf.MEMBER_INFO{
		Liveness:      proto.Uint32(bot.Liveness),
		Duty:          proto.Uint32(duty),
		Id:            proto.Uint32(bot.id()),
		Name:          proto.String(bot.Name),
		Lv:            proto.Uint32(bot.Level),
		Adv:           proto.String(bot.Manifesto),
		Online:        proto.Uint32(flag),
		PreOnlineTime: proto.Uint32(seen),
		Display:       bot.display(),
		JoinTime:      proto.Uint32(bot.JoinTime),
	}
}

// guildBotMembers are guild guildID's bots as MEMBER_INFO, for SC_60000.
func guildBotMembers(guildID uint32, now time.Time) []*protobuf.MEMBER_INFO {
	bots := guildBotsIn(guildID)
	infos := make([]*protobuf.MEMBER_INFO, 0, len(bots))
	for i := range bots {
		infos = append(infos, guildBotMemberInfo(&bots[i], now))
	}
	return infos
}

// playerInfoP60 is the bot as a chat message's sender.
func (bot *guildBotData) playerInfoP60() *protobuf.PLAYER_INFO_P60 {
	return &protobuf.PLAYER_INFO_P60{Id: proto.Uint32(bot.id()), Name: proto.String(bot.Name), Lv: proto.Uint32(bot.Level), Display: bot.display()}
}

// guildBotDetail is the bot's profile card (the members page's info
// button, a friend search by id): made-up counts, the same every time.
func guildBotDetail(bot *guildBotData, now time.Time) *protobuf.DETAIL_INFO {
	online, seen := guildBotsConf.presence(bot, now)
	var flag uint32
	if online {
		flag = 1
	}
	h := guildBotHash(bot.key(), "card")
	share := 0.55 + float64(h%40)/100 // 55% to 94% of the archive
	collection := uint32(math.Round(float64(guildBotsConf.groups) * share))
	battles := uint32(2000 + (h>>8)%18000)
	exercises := uint32(300 + (h>>20)%3000)
	return &protobuf.DETAIL_INFO{
		Id: proto.Uint32(bot.id()), Name: proto.String(bot.Name), Title: proto.Uint32(1), Lv: proto.Uint32(bot.Level),
		ShipCount: proto.Uint32(collection + uint32((h>>32)%250)), CollectionCount: proto.Uint32(collection),
		PvpAttackCount: proto.Uint32(exercises), PvpWinCount: proto.Uint32(exercises * uint32(55+(h>>40)%35) / 100),
		CollectAttackCount: proto.Uint32(uint32((h >> 44) % 60)),
		AttackCount:        proto.Uint32(battles), WinCount: proto.Uint32(battles * uint32(90+(h>>48)%10) / 100),
		Adv: proto.String(bot.Manifesto), Online: proto.Uint32(flag), PreOnlineTime: proto.Uint32(seen),
		Score: proto.Uint32(0), Display: bot.display(),
	}
}

// newGuildBot is the bot joining at slot (generation gen) now with duty: its
// name (the file's for the slot, else one of the pool no other bot has),
// level, flagship and manifesto drawn from its key.
func (config *guildBotsConfig) newGuildBot(state *guildBotsState, slot, gen, duty uint32, now time.Time) *guildBotData {
	bot := &guildBotData{Slot: slot, Gen: gen, Duty: duty, JoinTime: uint32(now.Unix())}
	h := guildBotHash(bot.key(), "who")
	taken := map[string]bool{}
	for _, other := range state.members() {
		taken[strings.ToLower(other.Name)] = true
	}
	start := int((uint64(slot-1) + uint64(gen)*7) % uint64(len(config.Names)))
	for i := range len(config.Names) {
		name := strings.TrimSpace(config.Names[(start+i)%len(config.Names)])
		if name != "" && !taken[strings.ToLower(name)] {
			bot.Name = name
			break
		}
	}
	if bot.Name == "" {
		bot.Name = fmt.Sprintf("Commander%d", slot+gen*100)
	}
	bot.Level = config.LevelMin + uint32(h%uint64(config.LevelMax-config.LevelMin+1))
	bot.Icon = config.ships[(h>>16)%uint64(len(config.ships))]
	if (h>>24)%10 < 3 {
		bot.Marry = 1
	}
	if len(config.Manifestos) > 0 {
		bot.Manifesto = config.Manifestos[(h>>32)%uint64(len(config.Manifestos))]
	}
	config.applyEntry(bot)
	return bot
}

// applyEntry gives a first-generation bot what the file sets for its slot.
func (config *guildBotsConfig) applyEntry(bot *guildBotData) bool {
	if bot.Gen != 0 || int(bot.Slot) > len(config.Bots) {
		return false
	}
	entry := config.Bots[bot.Slot-1]
	before := *bot
	if name := strings.TrimSpace(entry.Name); name != "" {
		bot.Name = name
	}
	if entry.Level != 0 {
		bot.Level = entry.Level
	}
	if entry.Flagship != 0 {
		bot.Icon = entry.Flagship
	}
	if entry.Manifesto != nil {
		bot.Manifesto = *entry.Manifesto
	}
	return before != *bot
}

// fleetShips are the ships of the bot's fleet k (1 to MISSION_MAX_FLEET_CNT)
// as a mission's dispatched ships: four of the flagship pool, at the bots'
// ship level, under ids of the bot's range.
func (bot *guildBotData) fleetShips(config *guildBotsConfig, k uint32) []db.GuildOperationShip {
	r := rand.New(rand.NewPCG(guildBotHash(bot.key(), "fleet"), uint64(k)))
	pool := slices.Clone(config.ships)
	r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	level := max(min(bot.Level, config.shipLevel), 1)
	ships := make([]db.GuildOperationShip, 0, guildMissionMaxShips)
	for i := range min(guildMissionMaxShips, len(pool)) {
		ships = append(ships, db.GuildOperationShip{
			ShipID:     guildBotShipBase + bot.key()*100 + k*10 + uint32(i),
			TemplateID: pool[i],
			Level:      level,
		})
	}
	return ships
}

// guildBotFleetOf is the bot fleet a dispatched ship id belongs to.
func guildBotFleetOf(bot *guildBotData, shipID uint32) uint32 {
	return (shipID - guildBotShipBase - bot.key()*100) / 10
}

// handleSearchPlayerOrGuildBot answers CS_50001 as handleSearchPlayer does,
// and with the bot's profile card for a bot's id (the members page's info
// button sends the member's id: without a card the page has nothing to
// show).
func (game *Game) handleSearchPlayerOrGuildBot(client *connection.Client, req *protobuf.CS_50001) error {
	if req.GetType() == searchByID && guildBotsConf != nil {
		if id, err := strconv.ParseUint(strings.TrimSpace(req.GetKeyword()), 10, 32); err == nil && isGuildBotID(uint32(id)) {
			if bot, ok := guildBotLookup(uint32(id)); ok {
				return client.Send(&protobuf.SC_50002{Result: result(nil), Player: guildBotDetail(&bot, serverNow())})
			}
		}
	}
	return game.handleSearchPlayer(client, req)
}

// guildBotChatList is the guild chat with the bots' messages, for
// handleGuildChatList: the latest count messages, oldest first, from the
// bots still in the guild and the commanders still members. ok false when
// the guild has no bots (the usual list then).
func (game *Game) guildBotChatList(ctx context.Context, queries *db.Queries, guildID, count uint32) ([]*protobuf.GUIDE_CHAT, bool, error) {
	if len(guildBotsIn(guildID)) == 0 {
		return nil, false, nil
	}
	rows, err := queries.ListGuildChatAnySender(ctx, guildID, int64(count))
	if err != nil {
		return nil, true, err
	}
	var chats []*protobuf.GUIDE_CHAT
	for _, row := range slices.Backward(rows) {
		if isGuildBotID(row.CommanderID) {
			bot, ok := guildBotLookup(row.CommanderID)
			if !ok {
				continue
			}
			chats = append(chats, &protobuf.GUIDE_CHAT{Player: bot.playerInfoP60(), Content: proto.String(row.Content), Time: proto.Uint32(row.Time)})
			continue
		}
		member, ok, err := guildMembership(ctx, queries, row.CommanderID)
		if err != nil {
			return nil, true, err
		}
		if !ok || member.GuildID != guildID {
			continue
		}
		commander, err := queries.GetCommander(ctx, row.CommanderID)
		if err != nil {
			return nil, true, err
		}
		chats = append(chats, game.guildChat(row, commander))
	}
	return chats, true, nil
}

// guildBotChange is a change of the commander's to a bot (duty, fire), in
// a transaction with the bots' state, one change of the bots at a time.
func (game *Game) guildBotChange(client *connection.Client, fn func(tx *Tx, self db.GuildMember, state *guildBotsState) error) error {
	guildBots.mu.Lock()
	defer guildBots.mu.Unlock()
	var state *guildBotsState
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		self, err := guildAdministratorTx(tx)
		if err != nil {
			return err
		}
		if state, err = loadGuildBotsState(tx.ctx, tx.Queries); err != nil {
			return err
		}
		if state.GuildID != self.GuildID {
			return errRefused
		}
		if err := fn(tx, self, state); err != nil {
			return err
		}
		return saveGuildBotsState(tx.ctx, tx.Queries, state)
	})
	if err == nil {
		setGuildBotsView(state)
	}
	return err
}

// guildBotSetDuty answers SetGuildDutyCommand (CS_60012) for a bot, as
// handleSetGuildDuty does a commander's (handled false for anyone else): an
// administrator sets the duty of a bot below it, not a recruit, to deputy
// (the commander only, within the level's assistant_commander), picked or
// ordinary. A bot never takes the commander's duty: the commander stays the
// guild's.
func (game *Game) guildBotSetDuty(client *connection.Client, req *protobuf.CS_60012) (bool, error) {
	if guildBotsConf == nil || !isGuildBotID(req.GetPlayerId()) {
		return false, nil
	}
	duty := req.GetDutyId()
	var members []uint32
	update := &protobuf.SC_60031{}
	err := game.guildBotChange(client, func(tx *Tx, self db.GuildMember, state *guildBotsState) error {
		bot := state.active(req.GetPlayerId())
		if bot == nil || bot.Duty <= self.Duty || bot.Duty == guildDutyRecruit || bot.Duty == duty {
			return errRefused
		}
		guild, err := tx.GetGuild(tx.ctx, self.GuildID)
		if err != nil {
			return err
		}
		switch duty {
		case guildDutyDeputy:
			if self.Duty != guildDutyCommander {
				return errRefused
			}
			deputies, err := countGuildDuty(tx.ctx, tx.Queries, guild.ID, guildDutyDeputy)
			if err != nil {
				return err
			}
			for _, other := range state.members() {
				if other.Duty == guildDutyDeputy {
					deputies++
				}
			}
			if deputies >= guildLevelAt(guild.Level).Deputies {
				return errRefused
			}
		case guildDutyPicked, guildDutyOrdinary:
		default:
			return errRefused
		}
		bot.Duty = duty
		line, err := tx.addGuildLog(guild.ID, guildLogSetDuty, bot.commander(), duty)
		if err != nil {
			return err
		}
		update.MemberList = append(update.MemberList, guildBotMemberInfo(bot, serverNow()))
		update.LogList = append(update.LogList, line)
		members, err = tx.ListGuildMemberIDs(tx.ctx, guild.ID)
		return err
	})
	if err != nil && !refused(err) {
		return true, err
	}
	if err == nil {
		logger.WithFields("GuildBots", logger.FieldValue("bot", req.GetPlayerId()), logger.FieldValue("duty", duty)).Info("duty set by the commander")
		game.tellGuild(client, members, 0, update)
	}
	return true, client.Send(&protobuf.SC_60013{Result: result(err)})
}

// guildBotFire answers GuildFireCommand (CS_60014) for a bot (handled false
// for anyone else): an administrator removes a bot below it, as
// handleFireGuildMember does a member. Its seat takes a new recruit after
// replace_fired_hours.
func (game *Game) guildBotFire(client *connection.Client, req *protobuf.CS_60014) (bool, error) {
	if guildBotsConf == nil || !isGuildBotID(req.GetPlayerId()) {
		return false, nil
	}
	var members []uint32
	var update *protobuf.SC_60031
	var line *protobuf.LOG_INFO
	err := game.guildBotChange(client, func(tx *Tx, self db.GuildMember, state *guildBotsState) error {
		bot := state.active(req.GetPlayerId())
		if bot == nil || bot.Duty <= self.Duty {
			return errRefused
		}
		var err error
		if update, line, err = guildBotLeave(tx, state, bot, guildLogFire, serverNow()); err != nil {
			return err
		}
		members, err = tx.ListGuildMemberIDs(tx.ctx, self.GuildID)
		return err
	})
	if err != nil && !refused(err) {
		return true, err
	}
	if err == nil {
		logger.WithFields("GuildBots", logger.FieldValue("bot", req.GetPlayerId())).Info("fired by the commander")
		game.tellGuild(client, members, client.CommanderID, update)
		// behind the answer, as handleFireGuildMember's: the client counts its
		// members again on it
		if err := client.PushAfterReply(&protobuf.SC_60031{LogList: []*protobuf.LOG_INFO{line}}); err != nil {
			return true, err
		}
	}
	return true, client.Send(&protobuf.SC_60015{Result: result(err)})
}

// guildBotLeave takes a bot out of its guild (quit or fire, guildLogQuit /
// guildLogFire) and out of the running operation (its fleets leave the
// missions, as a member's do): the members' update (duty 0 and the log
// line) and the line.
func guildBotLeave(tx *Tx, state *guildBotsState, bot *guildBotData, cmd uint32, now time.Time) (*protobuf.SC_60031, *protobuf.LOG_INFO, error) {
	op, open, err := openGuildOperation(tx.ctx, tx.Queries, state.GuildID, now)
	if err != nil {
		return nil, nil, err
	}
	if open {
		if err := op.withdraw(tx.ctx, tx.Queries, bot.id(), now); err != nil {
			return nil, nil, err
		}
	}
	line, err := tx.addGuildLog(state.GuildID, cmd, bot.commander(), 0)
	if err != nil {
		return nil, nil, err
	}
	bot.LeftAt, bot.Fired, bot.Online = now.Unix(), cmd == guildLogFire, false
	update := &protobuf.SC_60031{
		MemberList: []*protobuf.MEMBER_INFO{guildBotMemberInfo(bot, now)},
		LogList:    []*protobuf.LOG_INFO{line},
	}
	return update, line, nil
}

// localGuildBotChat answers the guild chat with the guild bots' messages
// too (handleGuildChatList's hook), false when the guild has no bots.
func (game *Game) localGuildBotChat(ctx context.Context, client *connection.Client, guildID, count uint32, reply *protobuf.SC_60101) (bool, error) {
	chats, ok, err := game.guildBotChatList(ctx, game.DB.Queries, guildID, count)
	if err != nil {
		return true, err
	}
	if !ok {
		return false, nil
	}
	reply.ChatList = chats
	return true, client.Send(reply)
}

// The layer comes in through the engine's extension points.
func init() {
	guildExtraMembersExt = guildBotCount
	guildExtraMemberInfoExt = guildBotMembers
	guildClientSeenExt = guildBotsSeen
	guildFoundedExt = (*Game).guildBotsFollow
	guildChatExt = (*Game).localGuildBotChat
	guildSetDutyExt = (*Game).guildBotSetDuty
	guildFireExt = (*Game).guildBotFire
	searchPlayerExt = (*Game).handleSearchPlayerOrGuildBot
}
