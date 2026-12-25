//go:build !core

package gamedata

// The event rotation: a local replacement of the official event calendar for
// a single-player server. <data dir>/<region>/server/event_rotation.json lists
// rotations, each a set of past events (their activity_template ids, and rows
// of other tables such as their skins in shop_template). The active rotation's
// activities are open from the day it was activated until 2099, so they never
// end by themselves; `belfast events use <id>` switches rotation (restart the
// server, and log in again, to see it).
//
// With official_calendar false, the activities of the official calendar that
// are open now and aren't systems (a window longer than system_days, e.g. the
// type 89 and 990027+ ones lasting years) are closed, so only the rotation's
// events run. A rotation opens its activities whatever their official window
// ("stop" is mostly events that ended, Capsule Rerun ids included), except
// new commander windows and the activity_task_permanent ones (Mini-Event
// Gallery / War Archives, started per commander).
//
// The rotation only changes what the server reads (see overrides.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
)

// RotationFile is the rotation file, in the region's server dir.
const RotationFile = "event_rotation.json"

// rotationEnd is when a rotation's activities end: far enough to never
// matter, within the uint32 unix times the client gets.
var rotationEnd = [2][3]int{{2099, 12, 31}, {23, 59, 59}}

// rotationEndFor is the end of a rotation started at start: duration days
// later (the last second of the day before), or rotationEnd.
func rotationEndFor(start time.Time, duration int) [2][3]int {
	if duration <= 0 {
		return rotationEnd
	}
	end := start.AddDate(0, 0, duration).Add(-time.Second)
	return [2][3]int{{end.Year(), int(end.Month()), end.Day()}, {end.Hour(), end.Minute(), end.Second()}}
}

// Rotation file layout.
type RotationConfig struct {
	// Active is the running rotation's id, "" for the official calendar
	Active string `json:"active"`
	// ActivatedAt is the day (server time, YYYY-MM-DD) the active rotation
	// was switched to: its activities start that day
	ActivatedAt string `json:"activated_at"`
	// OfficialCalendar keeps the official calendar's open events running
	// next to the rotation's
	OfficialCalendar bool `json:"official_calendar"`
	// SystemDays: an official window longer than this is a system, never
	// closed (default 365)
	SystemDays int `json:"system_days,omitempty"`
	// DurationDays: the rotation's activities end that many days after
	// they start (local, 2026-11-30); 0 keeps 2099-12-31, which the game
	// showed as "11/29 - 12/31" (no year) and would count down in tens of
	// thousands of days on a pass or a dorm buff
	DurationDays int `json:"duration_days,omitempty"`
	// SystemTypes are activity types never closed whatever their window
	// (the island's seasons: 800, 5001-5004, about 90 days each)
	SystemTypes []uint32        `json:"system_types,omitempty"`
	Rotations   []RotationEntry `json:"rotations"`
	// AllMapEvents opens every event's maps at once; the game package reads
	// it
	AllMapEvents bool `json:"all_map_events,omitempty"`
	// Generation names this set of rotations: a rotation's saved state
	// (game/local_rotationswitch.go) belongs to its id within a generation, so
	// replacing the whole set never mixes the state of two "r10"
	Generation string `json:"generation,omitempty"`
	// Renumbers is the generation whose rotations are these under other numbers
	// (RotationEntry.Was): their saved state follows them
	// (game/local_rotationnumbers.go)
	Renumbers string `json:"renumbers,omitempty"`
	// Started is the day each rotation was first activated: `events use`
	// resumes a rotation on its own timeline (ActivatedAt is that day again),
	// so what counts days since the start goes on where it was
	Started map[string]string `json:"started,omitempty"`
	// ResumedAt is the day of the last `events use`: the activities end
	// DurationDays after it, whenever the rotation first started
	ResumedAt string `json:"resumed_at,omitempty"`
	// Restart asks to start a rotation over (`events use <id> --restart`):
	// the server sets its saved state apart once per token
	Restart struct {
		ID    string `json:"id,omitempty"`
		Token string `json:"token,omitempty"`
	} `json:"restart,omitempty"`
}

type RotationEntry struct {
	ID string `json:"id"`
	// Was is the number the rotation had in the generation RotationConfig.Renumbers,
	// its own if it keeps it; none for a rotation that wasn't in it
	Was    string          `json:"was,omitempty"`
	Name   string          `json:"name"`
	Events []RotationEvent `json:"events"`
	// Rules are table rules (as table_overrides.json's) applied while this
	// rotation is the active one: what lets its events run side by side
	Rules map[string][]Rule `json:"rules,omitempty"`
	// MainEvent names the event Campaign leads to when it isn't the default
	// one; the game package reads it
	MainEvent string `json:"main_event,omitempty"`
	// Replaced are the activities the rotation opened before with the ones that stand
	// in for them: the same page of another run of the event, open twice. What a
	// commander did in the old one goes to the new one (game/local_rotationreplaced.go)
	Replaced map[string]uint32 `json:"replaced,omitempty"`
	// Dropped are the ones it opened before and doesn't any more, with nothing in
	// their place: what a commander did there is kept apart in the settings
	Dropped []uint32 `json:"dropped,omitempty"`
	// Pending are notes of what the rotation still lacks, kept by whoever
	// writes the file; not read
	Pending json.RawMessage `json:"pendientes,omitempty"`
}

type RotationEvent struct {
	Name          string `json:"name"`
	OfficialStart string `json:"official_start,omitempty"`
	// Activities are activity_template ids opened with the rotation
	Activities []uint32 `json:"activities"`
	// Tables are other tables' rows opened ("time": "always") with it,
	// e.g. {"shop_template": [...]}
	Tables map[string][]uint32 `json:"tables,omitempty"`
}

// RotationPath is the rotation file's path for the current region.
func RotationPath() string {
	return ServerFilePath(RotationFile)
}

// RotationTable is a table as it is with rotation active: the client's with its own
// rules (RotationEntry.Rules), whichever is the active one.
func RotationTable[T any](rotation RotationEntry, name string) (map[uint32]T, error) {
	raw, err := tableWithRuns(name)
	if err != nil {
		return nil, err
	}
	if list := rotation.Rules[name]; len(list) > 0 {
		if raw, _, _, err = applyRules(name, raw, list); err != nil {
			return nil, err
		}
	}
	return rows[T](raw)
}

// ReadRotation reads the rotation file; ok is false when there is none.
func ReadRotation() (config RotationConfig, raw map[string]json.RawMessage, ok bool, err error) {
	data, err := os.ReadFile(RotationPath())
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil, false, nil
	}
	if err != nil {
		return config, nil, false, err
	}
	if err := DecodeStrict(data, &config); err != nil {
		return config, nil, false, err
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return config, nil, false, err
	}
	return config, raw, true, nil
}

// Find is the rotation with id.
func (config RotationConfig) Find(id string) (RotationEntry, bool) {
	for _, rotation := range config.Rotations {
		if rotation.ID == id {
			return rotation, true
		}
	}
	return RotationEntry{}, false
}

// timerJSON is an activity_template ["timer", start, end] window.
func timerJSON(start time.Time, end [2][3]int) json.RawMessage {
	window := []any{"timer",
		[2][3]int{{start.Year(), int(start.Month()), start.Day()}, {0, 0, 0}},
		end,
	}
	raw, _ := json.Marshal(window)
	return raw
}

// rotationRules compiles the active rotation into override rules.
func rotationRules() (map[string][]Rule, error) {
	config, _, ok, err := ReadRotation()
	if err != nil || !ok {
		return nil, err
	}
	if config.Active == "" {
		logOverride("Rotation", "no active rotation: official calendar", logger.LOG_LEVEL_INFO)
		return nil, nil
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return nil, fmt.Errorf("active rotation %q is not in the file", config.Active)
	}
	now := time.Now().In(Zone())
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, Zone())
	if config.ActivatedAt != "" {
		day, err := time.ParseInLocation(time.DateOnly, config.ActivatedAt, Zone())
		if err != nil {
			return nil, fmt.Errorf("activated_at %q: %w", config.ActivatedAt, err)
		}
		if day.After(start) {
			// the day it was chosen with a clock that was ahead: its events
			// would not have begun
			logOverride("Rotation", fmt.Sprintf("rotation %s starts on %s, later than today: it counts from today", config.Active, config.ActivatedAt), logger.LOG_LEVEL_WARN)
		} else {
			start = day
		}
	}
	// a resumed rotation ends DurationDays after it was resumed
	endFrom := start
	if config.ResumedAt != "" {
		if day, err := time.ParseInLocation(time.DateOnly, config.ResumedAt, Zone()); err == nil && day.After(start) {
			endFrom = day
		}
	}
	// the windows start earlier, the end stays (local_eventunlock.go): every
	// event is on its last day from the first one
	activated := start
	if days := eventUnlockDays(); days > 0 {
		start = start.AddDate(0, 0, -days)
		logOverride("EventUnlock", fmt.Sprintf("the rotation's windows start %d days before %s (%s): what the events unlock day by day is all there", days, activated.Format(time.DateOnly), start.Format(time.DateOnly)), logger.LOG_LEVEL_INFO)
	}
	systemDays := config.SystemDays
	if systemDays <= 0 {
		systemDays = 365
	}

	// the official windows, to keep "stop" / "always" / new commander rows
	// as they are and to find what the official calendar has open
	// (rawFile, not file: this runs while the overrides are being read)
	raw, err := rawFile("activity_template")
	if err != nil {
		return nil, err
	}
	// with the overlay's rows (the client version's own events, which the
	// data dir lacks): else they were never closed and their limited
	// constructions doubled a pool
	if overlay := overlayRule("activity_template"); overlay != nil {
		if raw, _, _, err = applyRules("activity_template", raw, []Rule{*overlay}); err != nil {
			return nil, err
		}
	}
	// and the rows of the deleted event runs (local_deletedevents.go): a
	// rotation opens them like the client's own
	if deleted := deletedEventsRule("activity_template"); deleted != nil {
		if raw, _, _, err = applyRules("activity_template", raw, []Rule{*deleted}); err != nil {
			return nil, err
		}
	}
	official, err := decodeWindows(raw)
	if err != nil {
		return nil, err
	}
	// the Mini-Event Gallery's and War Archives' activities (time "stop"
	// too) are started per commander (game/permanent.go): never forced open.
	// Every other "stop" row is an event that ended, opened like a timer.
	permanent := map[uint32]bool{}
	if rawPermanent, err := rawFile("activity_task_permanent"); err == nil {
		if ids, err := rows[struct{}](rawPermanent); err == nil {
			for id := range ids {
				permanent[id] = true
			}
		}
	}

	rules := map[string][]Rule{}
	opened := map[uint32]bool{}
	var openIDs, skipped []uint32
	// several rate-up notices of one permanent pool: the latest stays open,
	// with the ships of all of them (local_rateups.go)
	fields, err := rows[map[string]json.RawMessage](raw)
	if err != nil {
		return nil, err
	}
	rateUpOf, rateUpRules := mergedRateUps(rotation, official, fields, func(id uint32) bool {
		row, ok := official[id]
		return ok && row.Time.NewUser == nil && !permanent[id]
	})
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			row, ok := official[id]
			if !ok || row.Time.NewUser != nil || permanent[id] {
				// unknown, new commander or per-commander: left alone
				skipped = append(skipped, id)
				continue
			}
			if _, merged := rateUpOf[id]; merged {
				continue
			}
			if !opened[id] {
				opened[id] = true
				openIDs = append(openIDs, id)
			}
		}
		for table, ids := range event.Tables {
			if len(ids) > 0 {
				rules[table] = append(rules[table], Rule{
					Comment: "rotation " + rotation.ID + ": " + event.Name,
					IDs:     ids,
					Set:     map[string]json.RawMessage{"time": json.RawMessage(`"always"`)},
				})
			}
		}
	}
	// two limited constructions of one pool can't share the build screen (the
	// client indexes its tabs by pool): each gets a pool of its own instead
	// of one being left closed (events run side by side, none is
	// cut for another)
	poolRules, moved, err := ownPools(config.Rotations, rotation, raw)
	if err != nil {
		return nil, err
	}
	for table, list := range poolRules {
		rules[table] = append(rules[table], list...)
	}
	if len(moved) > 0 {
		logOverride("Rotation", fmt.Sprintf("limited constructions sharing a pool, each on a pool of its own: %v", moved), logger.LOG_LEVEL_INFO)
	}
	if len(rateUpOf) > 0 {
		rules["activity_template"] = append(rules["activity_template"], rateUpRules...)
		logOverride("Rotation", fmt.Sprintf("rate-up notices sharing a permanent pool, the latest left open with the ships of all: %v", rateUpOf), logger.LOG_LEVEL_INFO)
	}
	if len(openIDs) > 0 {
		rules["activity_template"] = append(rules["activity_template"], Rule{
			Comment: "rotation " + rotation.ID,
			IDs:     openIDs,
			Set:     map[string]json.RawMessage{"time": timerJSON(start, rotationEndFor(endFrom, config.DurationDays))},
		})
	}
	// the date an open page keeps in its own settings, and the skin it looks at to
	// know whether its shop is open (local_rotationdates.go)
	if skins := pageSkins(openIDs, fields); len(skins) > 0 {
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": the skins of its event pages",
			IDs:     skins,
			Set:     map[string]json.RawMessage{"time": voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays))},
		})
	}
	// and the outfits that came out in its time (local_rotationlimited.go)
	outfits, err := shopOutfits()
	if err != nil {
		return nil, err
	}
	if limited, end := limitedOutfits(config, rotation, outfits, outfitReleases()), rotationEndFor(endFrom, config.DurationDays); len(limited) > 0 && !windowOver(end, now) {
		rules["shop_template"] = append(rules["shop_template"], Rule{
			Comment: "rotation " + rotation.ID + ": the outfits of its time",
			IDs:     limited,
			Set:     map[string]json.RawMessage{"time": voteWindowJSON(start, end)},
		})
		if slices.ContainsFunc(limited, func(id uint32) bool { return outfits[id].Genre == genreRentalOutfit }) {
			entrance, err := rentalEntrance(rotation.ID, voteWindowJSON(start, end))
			if err != nil {
				return nil, err
			}
			rules["activity_banner"] = append(rules["activity_banner"], entrance...)
		}
		logOverride("Rotation", fmt.Sprintf("rotation %s: %d outfits of its time in its window", rotation.ID, len(limited)), logger.LOG_LEVEL_INFO)
	}
	// the outfits for rent and the voucher they cost (local_rotationrentals.go)
	rent, err := rentalRules(config, rotation, openIDs, fields, outfits, voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays)), now)
	if err != nil {
		return nil, err
	}
	for table, list := range rent {
		if len(list) > 0 {
			rules[table] = append(rules[table], list...)
		}
	}
	// how long the Handover Permits of the open pages last (local_rotationpermits.go)
	permits, err := permitRules(rotation.ID, openIDs)
	if err != nil {
		return nil, err
	}
	if len(permits) > 0 {
		rules["item_virtual_data_statistics"] = append(rules["item_virtual_data_statistics"], permits...)
	}
	// what its pages ask for in tables with dates of their own (local_rotationborrowed.go)
	borrowed := voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays))
	raids, err := raidRules(rotation.ID, openIDs, fields, borrowed)
	if err != nil {
		return nil, err
	}
	if len(raids) > 0 {
		rules["expedition_daily_template"] = append(rules["expedition_daily_template"], raids...)
	}
	island, err := islandTaskRules(rotation.ID, openIDs, fields, borrowed)
	if err != nil {
		return nil, err
	}
	if len(island) > 0 {
		rules["island_task"] = append(rules["island_task"], island...)
	}
	rules["activity_template"] = append(rules["activity_template"], pageDates(rotation.ID, openIDs, fields, rotationEndFor(endFrom, config.DurationDays))...)
	// the open vote activities' stages vote and show in the rotation's window:
	// their activity_vote rows keep their own official dates (VoteGroup:GetStage
	// reads time_vote and time_show). The pages show the ones of the poll itself, which
	// a modified game reads from local_time_vote
	if stages := voteStages(openIDs, official); len(stages) > 0 {
		window := voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays))
		polls := voteDates()
		for _, stage := range stages {
			set := map[string]json.RawMessage{"time_vote": window, "time_show": window}
			if own := polls[stage]; own != nil {
				set["local_time_vote"] = own
			}
			rules["activity_vote"] = append(rules["activity_vote"], Rule{
				Comment: "rotation " + rotation.ID + ": vote stages",
				IDs:     []uint32{stage},
				Set:     set,
			})
		}
	}
	// the open boss stage pages' stages (activity_single_enemy) fight in the
	// rotation's window: BossSingleEnemyData:InTime reads their own official
	// dates (From Zero to Hero, 5260)
	if stages := bossStages(openIDs, official); len(stages) > 0 {
		rules["activity_single_enemy"] = append(rules["activity_single_enemy"], Rule{
			Comment: "rotation " + rotation.ID + ": boss stages of the open pages",
			IDs:     stages,
			Set:     map[string]json.RawMessage{"time": voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays))},
		})
	}
	// the open boss battle pages fight in the rotation's window: the client
	// lets a battle start only in activity_event_worldboss time
	// (ActivityBossActivity:checkBattleTimeInBossAct; Spring Festive Fiasco,
	// 5178 in r11: 2024-01-30 to 02-21)
	if bosses := worldBossConfigs(openIDs, official); len(bosses) > 0 {
		rules["activity_event_worldboss"] = append(rules["activity_event_worldboss"], Rule{
			Comment: "rotation " + rotation.ID + ": battle time of the open boss battles",
			IDs:     bosses,
			Set:     map[string]json.RawMessage{"time": voteWindowJSON(start, rotationEndFor(endFrom, config.DurationDays))},
		})
	}
	// the open PT pages' buffs and idol training last until the rotation ends:
	// their activity_event_pt buff_time is the official run's date
	// (ActivityPtData:isInBuffTime)
	if pages := ptBuffPages(openIDs, official); len(pages) > 0 {
		raw, _ := json.Marshal(rotationEndFor(endFrom, config.DurationDays))
		rules["activity_event_pt"] = append(rules["activity_event_pt"], Rule{
			Comment: "rotation " + rotation.ID + ": buff time of the open PT pages",
			IDs:     pages,
			Set:     map[string]json.RawMessage{"buff_time": raw},
		})
	}
	// a mini-game hub runs while its act_id activity does
	// (MiniGameHubData:CheckInTime, the server's tickets too); a hub shared by
	// two events points at the last one (hub 50, Sail Boat: 5626 of r12), so
	// with the other's mini-game activity open (5047, r09) the hub points at
	// it
	if hubs, err := rotationHubs(openIDs, official); err == nil {
		for hub, activity := range hubs {
			raw, _ := json.Marshal(activity)
			rules["mini_game_hub"] = append(rules["mini_game_hub"], Rule{
				Comment: "rotation " + rotation.ID + ": mini-game hub of an open activity",
				IDs:     []uint32{hub},
				Set:     map[string]json.RawMessage{"act_id": raw},
			})
		}
	}
	// an event map opens while its on_activity runs (Map:isUnlock; the server's
	// PT too, eventpt.go), and the client's rows name the event's last run: the
	// maps of a deleted run (Aquilifer's Ballade 2022, on_activity 5597 of its
	// 2024 rerun) point at the open maps activity of their event
	// the chapters an open maps activity lists that the client binds to another
	// run's activity, closed here
	bound, _ := rotationChapters(opened, official)
	for chapter, activity := range bound {
		raw, _ := json.Marshal(activity)
		rules["chapter_template"] = append(rules["chapter_template"], Rule{
			Comment: "rotation " + rotation.ID + ": chapter of an open maps activity",
			IDs:     []uint32{chapter},
			Set:     map[string]json.RawMessage{"act_id": raw},
		})
	}
	if maps, err := rotationMaps(rotation.Events, opened, official, bound); err == nil {
		for mapID, activity := range maps {
			raw, _ := json.Marshal(activity)
			rules["expedition_data_by_map"] = append(rules["expedition_data_by_map"], Rule{
				Comment: "rotation " + rotation.ID + ": map of an open event",
				IDs:     []uint32{mapID},
				Set:     map[string]json.RawMessage{"on_activity": raw},
			})
		}
	}
	// what the rotation itself asks of the tables (event_rotation.json "rules":
	// a pool of its own for a banner, the activity a screen looks up by a fixed
	// id; a tool writes them)
	for table, list := range rotation.Rules {
		for _, rule := range list {
			if rule.Comment == "" {
				rule.Comment = "rotation " + rotation.ID
			}
			rules[table] = append(rules[table], rule)
		}
	}
	var closed []uint32
	if !config.OfficialCalendar {
		for id, row := range official {
			if opened[id] || row.Time.Always || row.Time.NewUser != nil || !row.Time.Open(now) {
				continue
			}
			if row.Time.End.Sub(row.Time.Start) > time.Duration(systemDays)*24*time.Hour || slices.Contains(config.SystemTypes, row.Type) {
				continue // a system, not an event
			}
			closed = append(closed, id)
		}
		if len(closed) > 0 {
			// an empty window: never open
			past := time.Date(2000, 1, 1, 0, 0, 0, 0, Zone())
			rules["activity_template"] = append(rules["activity_template"], Rule{
				Comment: "official calendar closed by the rotation",
				IDs:     closed,
				Set:     map[string]json.RawMessage{"time": timerJSON(past, [2][3]int{{2000, 1, 1}, {0, 0, 0}})},
			})
		}
	}
	logOverride("Rotation", fmt.Sprintf("rotation %s (%s) since %s: %d activities open, %d official ones closed, %d skipped (unknown or not dated)",
		rotation.ID, rotation.Name, activated.Format(time.DateOnly), len(openIDs), len(closed), len(skipped)), logger.LOG_LEVEL_INFO)
	// the War Archives of the rotation's time (local_archiveepoch.go)
	if archives := archiveEpochRules(config, rotation); len(archives) > 0 {
		rules["re_map_template"] = append(rules["re_map_template"], archives...)
	}
	return rules, nil
}

// activityTypeVote is ACTIVITY_TYPE_VOTE: its config_id is an activity_vote
// stage.
const activityTypeVote = 19

// voteStages are the activity_vote stages of the open vote activities.
func voteStages(open []uint32, official map[uint32]activityRow) []uint32 {
	var stages []uint32
	for _, id := range open {
		if row := official[id]; row.Type == activityTypeVote && row.ConfigID != 0 && !slices.Contains(stages, row.ConfigID) {
			stages = append(stages, row.ConfigID)
		}
	}
	return stages
}

// voteDates are the official voting dates of each poll's round (activity_vote time_vote),
// for the rounds that have them.
func voteDates() map[uint32]json.RawMessage {
	raw, err := tableWithRuns("activity_vote")
	if err != nil {
		return nil
	}
	polls, err := rows[struct {
		Time json.RawMessage `json:"time_vote"`
	}](raw)
	if err != nil {
		return nil
	}
	dates := map[uint32]json.RawMessage{}
	for id, poll := range polls {
		var window [2][2][3]int // {{year, month, day}, {hour, minute, second}}, from and to
		if json.Unmarshal(poll.Time, &window) == nil && window[0][0][0] != 0 {
			dates[id] = poll.Time
		}
	}
	return dates
}

// activityTypeBossSingle is ACTIVITY_TYPE_BOSSSINGLE: config_data its
// activity_single_enemy stages.
const activityTypeBossSingle = 111

// bossStages are the stages of the open boss stage pages.
func bossStages(open []uint32, official map[uint32]activityRow) []uint32 {
	var stages []uint32
	for _, id := range open {
		if row := official[id]; row.Type == activityTypeBossSingle {
			for _, stage := range IDs(row.ConfigData) {
				if !slices.Contains(stages, stage) {
					stages = append(stages, stage)
				}
			}
		}
	}
	slices.Sort(stages)
	return stages
}

// worldBossConfigs are the activity_event_worldboss rows of the open boss
// battle pages (ACTIVITY_TYPE_BOSS_BATTLE_MARK_2 52, config_id the row) whose
// time is a date, or "stop", as the client's tables leave it once the official
// run is over.
func worldBossConfigs(open []uint32, official map[uint32]activityRow) []uint32 {
	raw, err := layeredFile("activity_event_worldboss")
	if err != nil {
		return nil
	}
	bosses, err := rows[struct {
		Time json.RawMessage `json:"time"`
	}](raw)
	if err != nil {
		return nil
	}
	var ids []uint32
	for _, id := range open {
		row := official[id]
		if row.Type != 52 {
			continue
		}
		boss, ok := bosses[row.ConfigID]
		var when [2][2][3]int
		if !ok || slices.Contains(ids, row.ConfigID) {
			continue
		}
		if string(boss.Time) == `"stop"` || json.Unmarshal(boss.Time, &when) == nil {
			ids = append(ids, row.ConfigID)
		}
	}
	slices.Sort(ids)
	return ids
}

// ptBuffPages are the activity_event_pt rows of the open PT pages with buffs
// (ACTIVITY_TYPE_PT_BUFF 74, _MARK2 174) whose buff_time is a date.
func ptBuffPages(open []uint32, official map[uint32]activityRow) []uint32 {
	raw, err := layeredFile("activity_event_pt")
	if err != nil {
		return nil
	}
	pts, err := rows[struct {
		BuffTime json.RawMessage `json:"buff_time"`
	}](raw)
	if err != nil {
		return nil
	}
	var pages []uint32
	for _, id := range open {
		row := official[id]
		if row.Type != 74 && row.Type != 174 {
			continue
		}
		pt, ok := pts[row.ConfigID]
		var when [2][3]int
		if ok && json.Unmarshal(pt.BuffTime, &when) == nil && !slices.Contains(pages, row.ConfigID) {
			pages = append(pages, row.ConfigID)
		}
	}
	slices.Sort(pages)
	return pages
}

// activityTypeEventMaps is ActivityConst.ACTIVITY_TYPE_ZPROJECT: an event's
// maps.
const activityTypeEventMaps = 12

// layeredFile is a table as the data dir has it plus the overlay's and the
// deleted runs' rows: what the rotation rules are worked out from (this runs
// while the overrides are being read, so file() can't be used).
func layeredFile(name string) ([]byte, error) {
	raw, err := rawFile(name)
	if err != nil {
		return nil, err
	}
	for _, rule := range []*Rule{overlayRule(name), deletedEventsRule(name)} {
		if rule != nil {
			if raw, _, _, err = applyRules(name, raw, []Rule{*rule}); err != nil {
				return nil, err
			}
		}
	}
	return raw, nil
}

// rotationMaps are the maps whose on_activity is closed while an open maps
// activity owns chapters on them: map -> the lowest open maps activity of the
// rotation event those chapters belong to (the first part's, the one the
// client's rows of a running event name for every map of it). The activity has
// to list the chapter (config_data): the client's chapters of Tempesta and
// Islas de Libertad (2025) name the 2026 Tempesta's activity, which doesn't
// list them, and its map selector showed the maps of both.
func rotationMaps(events []RotationEvent, opened map[uint32]bool, official map[uint32]activityRow, bound map[uint32]uint32) (map[uint32]uint32, error) {
	rawChapters, err := layeredFile("chapter_template")
	if err != nil {
		return nil, err
	}
	chapters, err := rows[struct {
		Map   uint32 `json:"map"`
		ActID uint32 `json:"act_id"`
	}](rawChapters)
	if err != nil {
		return nil, err
	}
	rawMaps, err := layeredFile("expedition_data_by_map")
	if err != nil {
		return nil, err
	}
	maps, err := rows[struct {
		OnActivity uint32 `json:"on_activity"`
	}](rawMaps)
	if err != nil {
		return nil, err
	}
	listed := map[[2]uint32]bool{} // activity, chapter
	// each open maps activity's event: its lowest open maps activity
	owner := map[uint32]uint32{}
	for _, event := range events {
		first := uint32(0)
		for _, id := range event.Activities {
			if opened[id] && official[id].Type == activityTypeEventMaps && (first == 0 || id < first) {
				first = id
			}
		}
		for _, id := range event.Activities {
			if opened[id] && official[id].Type == activityTypeEventMaps {
				owner[id] = first
				for _, chapter := range IDs(official[id].ConfigData) {
					listed[[2]uint32{id, chapter}] = true
				}
			}
		}
	}
	out := map[uint32]uint32{}
	for id, chapter := range chapters {
		// a chapter bound to an open maps activity by the rotation (rotationChapters)
		if act, rebound := bound[id]; rebound {
			chapter.ActID = act
		}
		activity, ok := owner[chapter.ActID]
		row, known := maps[chapter.Map]
		if !ok || !known || opened[row.OnActivity] || !listed[[2]uint32{chapter.ActID, id}] {
			continue
		}
		if prev, taken := out[chapter.Map]; !taken || activity < prev {
			out[chapter.Map] = activity
		}
	}
	return out, nil
}

// rotationChapters are the chapters an open maps activity lists (its
// config_data) whose act_id is another activity, closed with the rotation
// active: chapter -> the open activity that lists it. The client keeps one set
// of chapters for every run of an event, bound to its last run (Anthem of
// Remembrance: 4940 lists 1730001-3, bound to the rerun's 50213; Tempesta and
// Islas de Libertad: 50181 and 51601), and refuses a sortie on a chapter
// whose bound activity isn't running [client: view/level/levelstageview.lua,
// ChapterConst.ReasonActivityOutTime; model/vo/chapterleveldata.lua inActTime].
func rotationChapters(opened map[uint32]bool, official map[uint32]activityRow) (map[uint32]uint32, error) {
	rawChapters, err := layeredFile("chapter_template")
	if err != nil {
		return nil, err
	}
	chapters, err := rows[struct {
		ActID uint32 `json:"act_id"`
	}](rawChapters)
	if err != nil {
		return nil, err
	}
	rawActivities, err := layeredFile("activity_template")
	if err != nil {
		return nil, err
	}
	lists, err := rows[struct {
		ConfigData json.RawMessage `json:"config_data"`
	}](rawActivities)
	if err != nil {
		return nil, err
	}
	out := map[uint32]uint32{}
	for id := range opened {
		if official[id].Type != activityTypeEventMaps {
			continue
		}
		for _, chapter := range IDs(lists[id].ConfigData) {
			row, known := chapters[chapter]
			if !known || row.ActID == 0 || opened[row.ActID] {
				continue
			}
			if prev, taken := out[chapter]; !taken || id < prev {
				out[chapter] = id
			}
		}
	}
	return out, nil
}

// activityTypeMiniGame is ActivityConst.ACTIVITY_TYPE_MINIGAME: config_id its
// mini_game_hub.
const activityTypeMiniGame = 57

// rotationHubs are the hubs of the open mini-game activities whose act_id is
// another, closed activity: hub -> the open activity.
func rotationHubs(open []uint32, official map[uint32]activityRow) (map[uint32]uint32, error) {
	raw, err := rawFile("mini_game_hub")
	if err != nil {
		return nil, err
	}
	hubs, err := rows[struct {
		ActID uint32 `json:"act_id"`
	}](raw)
	if err != nil {
		return nil, err
	}
	isOpen := map[uint32]bool{}
	for _, id := range open {
		isOpen[id] = true
	}
	out := map[uint32]uint32{}
	for _, id := range open {
		row := official[id]
		hub, ok := hubs[row.ConfigID]
		if row.Type != activityTypeMiniGame || !ok || hub.ActID == id || isOpen[hub.ActID] {
			continue
		}
		if prev, taken := out[row.ConfigID]; !taken || id > prev {
			out[row.ConfigID] = id
		}
	}
	return out, nil
}

// voteWindowJSON is an activity_vote time_vote / time_show window: [start,
// end] without a label (the vote screens index both ends).
func voteWindowJSON(start time.Time, end [2][3]int) json.RawMessage {
	raw, _ := json.Marshal([2][2][3]int{{{start.Year(), int(start.Month()), start.Day()}, {0, 0, 0}}, end})
	return raw
}

// activityRow is what the rotation reads of an activity_template row.
type activityRow struct {
	Time     Window `json:"time"`
	Type     uint32 `json:"type"`
	ConfigID uint32 `json:"config_id"`
	// the boss stages of a type 111 page (bossStages)
	ConfigData json.RawMessage `json:"config_data"`
}

// decodeWindows reads every activity_template row's window, type and
// config_id from the raw table (either layout).
func decodeWindows(raw []byte) (map[uint32]activityRow, error) {
	return rows[activityRow](raw)
}

// activityTypeLimitedBuild is ActivityConst.ACTIVITY_TYPE_BUILDSHIP_1: a
// limited construction, config_id its ship_data_create_material pool.
const activityTypeLimitedBuild = 1

// ownPoolID is the pool of its own of the nth (from 1) extra limited
// construction on pool: a copy of the pool's row. Far from the game's pool
// ids (1 to 17 in 9.3.397).
func ownPoolID(pool uint32, nth int) uint32 {
	return pool*100 + uint32(nth)
}

// limitedPools are the rotation's limited constructions and the pool their
// row names (config_id).
func limitedPools(rotation RotationEntry, rowsByID map[uint32]map[string]json.RawMessage) map[uint32]uint32 {
	pools := map[uint32]uint32{}
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			var kind, pool uint32
			json.Unmarshal(rowsByID[id]["type"], &kind)
			json.Unmarshal(rowsByID[id]["config_id"], &pool)
			if kind == activityTypeLimitedBuild && pool != 0 {
				pools[id] = pool
			}
		}
	}
	return pools
}

// sharedPools are, for a rotation, the limited constructions that share a
// pool with another of it: activity -> its own pool. Of those on one pool the
// highest id keeps the pool (the one the client's own rows were made for) and
// the others get ownPoolID in id order, so the assignment only depends on the
// rotation.
func sharedPools(rotation RotationEntry, rowsByID map[uint32]map[string]json.RawMessage) map[uint32]uint32 {
	byPool := map[uint32][]uint32{}
	for id, pool := range limitedPools(rotation, rowsByID) {
		byPool[pool] = append(byPool[pool], id)
	}
	out := map[uint32]uint32{}
	for pool, ids := range byPool {
		if len(ids) < 2 {
			continue
		}
		slices.Sort(ids)
		for nth, id := range ids[:len(ids)-1] {
			out[id] = ownPoolID(pool, nth+1)
		}
	}
	return out
}

// overriddenField is what the last enabled rule of table_overrides.json (with
// the profile's) picking the activity by id sets the field to, nil when none
// does (read from the files: this runs while tableRules is being built).
func overriddenField(id uint32, field string) json.RawMessage {
	files, _ := configRuleFiles(false)
	var out json.RawMessage
	for _, rule := range files["activity_template"] {
		if rule.Disabled || !slices.Contains(rule.IDs, id) {
			continue
		}
		if value, ok := rule.Set[field]; ok {
			out = value
		}
	}
	return out
}

// ownPools are the rules that give the active rotation's limited
// constructions sharing a pool a pool of their own:
//   - ship_data_create_material gets a copy of the pool's row under the new
//     id, for every rotation of the file at once: a build started in one
//     rotation stays in the work list (BUILDINFO.build_id) after moving to
//     another, and the client reads its pool row there;
//   - the activity's config_id and config_client.id name the new pool (the
//     client pairs a pool's tab with its activity by them:
//     BuildShipProxy:GetPools, ActivityProxy:getBuildActivityCfgByID). A
//     construction that keeps its pool gets the id when its row lacks it: the
//     help window reads the banner's rate_tip only through it, and without it
//     listed the pool's, another banner's ships;
//   - the build tickets (type 80) of the same event pay for the new pool
//     (config_data is the pools they pay for).
//
// moved is activity -> pool for the active rotation.
func ownPools(all []RotationEntry, active RotationEntry, rawActivities []byte) (map[string][]Rule, map[uint32]uint32, error) {
	activities, err := rows[map[string]json.RawMessage](rawActivities)
	if err != nil {
		return nil, nil, err
	}
	rules := map[string][]Rule{}
	// the pool rows of every rotation
	clones := map[uint32]uint32{} // new pool -> the pool it copies
	for _, rotation := range all {
		for id, pool := range sharedPools(rotation, activities) {
			var from uint32
			json.Unmarshal(activities[id]["config_id"], &from)
			clones[pool] = from
		}
	}
	if len(clones) > 0 {
		rawPools, err := layeredFile("ship_data_create_material")
		if err != nil {
			return nil, nil, err
		}
		pools, err := rows[map[string]json.RawMessage](rawPools)
		if err != nil {
			return nil, nil, err
		}
		add := map[string]json.RawMessage{}
		for pool, from := range clones {
			row, ok := pools[from]
			if !ok {
				continue
			}
			copied := maps.Clone(row)
			copied["id"], _ = json.Marshal(pool)
			raw, _ := json.Marshal(copied)
			add[fmt.Sprint(pool)] = raw
		}
		rules["ship_data_create_material"] = append(rules["ship_data_create_material"], Rule{
			Comment: "rotations: a pool of its own for each limited construction sharing one",
			Add:     add,
		})
	}
	moved := sharedPools(active, activities)
	for id, pool := range limitedPools(active, activities) {
		row := activities[id]
		own, isMoved := moved[id]
		if isMoved {
			pool = own
		}
		rawPool, _ := json.Marshal(pool)
		set := map[string]json.RawMessage{}
		if isMoved {
			set["config_id"] = rawPool
		}
		var client map[string]json.RawMessage
		rawClient := row["config_client"]
		// the config_client the row ends with: a rule of table_overrides.json
		// may set it before this one (the "historical rate_tip" ones give
		// {id: 4, ...} to 4918, 5401, 5692, 50012, 50350 and 6041), and its id
		// must name the new pool too
		if over := overriddenField(id, "config_client"); over != nil {
			rawClient = over
		}
		if json.Unmarshal(rawClient, &client) == nil && client != nil {
			if _, named := client["id"]; isMoved || !named {
				client["id"] = rawPool
				set["config_client"], _ = json.Marshal(client)
			}
		}
		if len(set) == 0 {
			continue
		}
		rules["activity_template"] = append(rules["activity_template"], Rule{
			Comment: "rotation " + active.ID + ": its pool, a banner's own",
			IDs:     []uint32{id},
			Set:     set,
		})
	}
	// the tickets of each event that has a moved construction
	for _, event := range active.Events {
		swap := map[uint32]uint32{}
		for _, id := range event.Activities {
			if pool, ok := moved[id]; ok {
				var from uint32
				json.Unmarshal(activities[id]["config_id"], &from)
				swap[from] = pool
			}
		}
		if len(swap) == 0 {
			continue
		}
		for _, id := range event.Activities {
			row, ok := activities[id]
			if !ok {
				continue
			}
			var kind uint32
			var paid []uint32
			json.Unmarshal(row["type"], &kind)
			rawPaid := row["config_data"]
			if over := overriddenField(id, "config_data"); over != nil {
				rawPaid = over
			}
			if kind != activityTypeBuildTickets || json.Unmarshal(rawPaid, &paid) != nil {
				continue
			}
			changed := false
			for i, pool := range paid {
				if to, ok := swap[pool]; ok {
					paid[i], changed = to, true
				}
			}
			if changed {
				raw, _ := json.Marshal(paid)
				rules["activity_template"] = append(rules["activity_template"], Rule{
					Comment: "rotation " + active.ID + ": tickets of a construction on a pool of its own",
					IDs:     []uint32{id},
					Set:     map[string]json.RawMessage{"config_data": raw},
				})
			}
		}
	}
	return rules, moved, nil
}

// activityTypeBuildTickets is ActivityConst.ACTIVITY_TYPE_BUILD_FREE: free
// builds in the pools of its config_data.
const activityTypeBuildTickets = 80
