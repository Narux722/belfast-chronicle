//go:build !core

package game

// Loading the layer's JSON files: each feature in its four states.
//
//   - on: the real JSON with "enabled": true;
//   - off: the real JSON with "enabled": false;
//   - absent: without the file;
//   - broken: a JSON with a syntax error.
//
// Off, absent and broken leave the feature off; broken, also, with its error
// (returned by the loader, which loadGameData records as "LocalConfig", or
// recorded by the loader itself).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ggmolly/belfast/internal/logger"
)

// withEnabled is the real JSON of server\<name> with "enabled" changed (the
// numbers stay as they are: json.Number).
func withEnabled(t *testing.T, name string, on bool) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "server", name))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m["enabled"] = on
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return text(string(out))
}

var brokenJson = text(`{"enabled": tru`)

// noticeFrom says whether a notice (WARN) of scope was recorded after seq.
func noticeFrom(seq uint64, scope string) bool {
	for _, e := range logger.Recent(seq) {
		if e.Level == logger.LOG_LEVEL_WARN && (scope == "" || e.Scope == scope) {
			return true
		}
	}
	return false
}

// lastLog is the number of the last recorded event.
func lastLog() uint64 {
	var seq uint64
	for _, e := range logger.Recent(0) {
		seq = e.Seq
	}
	return seq
}

// loaders are the layer's features read with a loader (loadGameData and
// loadConfigTables), with what says whether they are on and whether, broken,
// the loader returns the error (true) or records it itself and returns nil
// (false).
var loaders = []struct {
	file       string
	load       func() error
	isOn       func() bool
	returnsErr bool
}{
	{"fast_timers.json", loadFastTimers, func() bool { return len(fastTimers.rules) > 0 }, true},
	{"infinite_resources.json", loadInfiniteResources, func() bool { return infiniteResources.Enabled }, true},
	{"free_packs.json", loadFreePacks, func() bool { return freePacksOn }, true},
	{"auto_lock.json", loadAutoLock, func() bool { return autoLockOn }, true},
	{"blueprint_tasks.json", loadBlueprintTasks, func() bool { return blueprintEasy.on }, true},
	{"shop_refresh.json", loadShopRefresh, func() bool { return shopRefreshPeriods != nil }, true},
	// daily_tasks.json only turns on the layer (renew_when_all_claimed); the
	// daily reset and the event dailies are the engine's
	{"daily_tasks.json", loadDailyTasks, func() bool { return dailyTasks.localOn }, false},
	{"street_shop.json", loadStreetShop, func() bool { return streetPlus.on }, false},
	{"guild_shop.json", loadGuildShopPlus, func() bool { return guildShopPlus.on }, false},
	{"guild_bots.json", loadGuildBots, func() bool { return guildBotsConf != nil }, false},
	{"exercise_bots.json", loadExerciseBots, func() bool { return len(exerciseBots) > 0 }, true},
	{"ship_enhance.json", loadShipEnhance, func() bool { return shipEnhance.enabled }, true},
	{"skip_chapter_stories.json", loadSkipChapterStories, func() bool { return len(skipChapterStoryIDs) > 0 }, true},
	{worldBossPlusFile, loadWorldBossPlus, func() bool { return worldBossPlus.Enabled }, false},
	{researchRedesignFile, loadResearchPlus, func() bool { return researchRedesign.Enabled }, false},
	{handbookRedesignFile, loadHandbookPlus, func() bool { return handbookRedesign.Enabled }, false},
	{dailyRaidsPlusFile, loadDailyRaidsPlus, func() bool { return dailyRaidsPlus.Enabled }, false},
}

func TestCharacterization_Config_Loaders(t *testing.T) {
	for _, c := range loaders {
		t.Run(c.file, func(t *testing.T) {
			// with the real file, whatever its "enabled" says
			var real struct {
				Enabled *bool `json:"enabled"`
			}
			raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "server", c.file))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &real); err != nil {
				t.Fatal(err)
			}
			if want := real.Enabled != nil && *real.Enabled; c.isOn() != want {
				t.Errorf("with the real file: on %v, its enabled says %v", c.isOn(), want)
			}
			cases := []struct {
				name     string
				contents *string
				on       bool
			}{
				{"on", withEnabled(t, c.file, true), true},
				{"off", withEnabled(t, c.file, false), false},
				{"absent", absent, false},
				{"broken", brokenJson, false},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					seq := lastLog()
					err := withConfig(t, c.file, tc.contents, c.load)
					if got := c.isOn(); got != tc.on {
						t.Errorf("on %v, expected %v", got, tc.on)
					}
					switch {
					case tc.name == "broken" && c.returnsErr && err == nil:
						t.Error("broken: the loader did not return the error")
					case tc.name == "broken" && !c.returnsErr && (err != nil || !noticeFrom(seq, "")):
						t.Errorf("broken: nil and a notice in the log were expected (err %v)", err)
					case tc.name != "broken" && err != nil:
						t.Errorf("error %v", err)
					}
				})
			}
		})
	}
}

// readOnce are the layer's features that read their JSON the first time
// they are used (sync.OnceValue), with what says whether they are on.
var readOnce = []struct {
	file string
	isOn func() bool
}{
	{"shop_scheme.json", func() bool { return shopScheme() != nil }},
	{"chapter_stars.json", func() bool { return allStarsOnWin() }},
	// The other option of the same file
	{"chapter_stars.json", func() bool { return deployedShipsCountSubmarines() }},
	{"map_boxes.json", func() bool { return mapBoxes() != nil }},
	{"map_strikes.json", func() bool { return mapStrikes().Enabled }},
	{"map_ships.json", func() bool { return mapShips() != nil }},
	{"chapter_handover.json", func() bool { return handoverAtMostClient() }},
	{"npc_loans.json", func() bool { return npcLoansLayer() != nil }},
	{"monopoly.json", func() bool { return monopolyLayer() != nil }},
	{"puzzle_connect.json", func() bool { return puzzleConnectLayer() != nil }},
	{"town.json", func() bool { return townLayer() != nil }},
	{"mall.json", func() bool { return mallLayer() }},
	// quests.json only turns on the layer's part (manual_autocomplete); the live
	// counters and the computed progress are the engine's, always on
	{"quests.json", func() bool { return questSettings().manualAuto }},
	{"event_pt.json", func() bool { return !reflect.ValueOf(eventPTSettings()).IsZero() }},
	{"guild_boss.json", func() bool { return !reflect.ValueOf(guildBossSettings()).IsZero() }},
	{"npc_trust.json", func() bool { return !reflect.ValueOf(npcTrustSettings()).IsZero() }},
	{"drop_rates.json", func() bool { return dropRates().on }},
	{"exp_rates.json", func() bool { return expRates() != expRatesConfig{multiplier: 1, skillBookMult: 1} }},
	{"random_daily_tasks.json", func() bool { return !reflect.ValueOf(randomDailySettings()).IsZero() }},
	{"build_rates.json", func() bool { return buildRateTargets() != nil }},
	{"extra_packs.json", func() bool { c, err := extraPacks(); return err == nil && c.Enabled }},
	{"world_loot.json", func() bool { return !reflect.ValueOf(worldLootPlus()).IsZero() }},
}

func TestCharacterization_Config_ReadOnce(t *testing.T) {
	for _, state := range []string{"on", "off", "absent", "broken"} {
		t.Run(state, func(t *testing.T) {
			files := map[string]*string{}
			for _, c := range readOnce {
				switch state {
				case "on":
					files[c.file] = withEnabled(t, c.file, true)
				case "off":
					files[c.file] = withEnabled(t, c.file, false)
				case "absent":
					files[c.file] = absent
				case "broken":
					files[c.file] = brokenJson
				}
			}
			if !inProcessApart(t, files) {
				return
			}
			for _, c := range readOnce {
				if got := c.isOn(); got != (state == "on") {
					t.Errorf("%s %s: on %v", c.file, state, got)
				}
			}
		})
	}
}
