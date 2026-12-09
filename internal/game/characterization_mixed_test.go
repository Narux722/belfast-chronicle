//go:build !core

package game

// The mixed files: what stays in the engine and what goes to the layer, on
// and off. They are split, and "enabled" no longer turns off the engine's
// part.

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// --- chapterstars.go: stars of types 3 to 6 (engine) and all_stars_on_win (layer)

func TestCharacterization_Mixed_Stars(t *testing.T) {
	// a chapter with a star of type 1 or 2 (the game counts them)
	var id uint32
	var rules [3][2]uint32
	var ids []uint32
	for k := range chapterStarRules() {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	for _, k := range ids {
		r := chapterStarRules()[k]
		if chapterTemplates[k] == nil {
			continue
		}
		for _, rule := range r {
			if rule[0] == 1 || rule[0] == 2 {
				id, rules = k, r
			}
		}
		if id != 0 {
			break
		}
	}
	if id == 0 {
		t.Fatal("no chapter with a star of type 1 or 2")
	}
	t.Logf("chapter %d: stars %v", id, rules)
	stars := func(t *testing.T) [3]uint32 {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		// no enemies on the map, one ship, no fleet (type 5 met)
		session := &chapterSession{template: chapterTemplates[id], info: &protobuf.CURRENTCHAPTERINFO{InitShipCount: proto.Uint32(1)}}
		progress := &db.ChapterProgress{CommanderID: c.ID, ChapterID: id}
		if _, err := recordChapterStars(context.Background(), game.DB.Queries, c.ID, session, progress); err != nil {
			t.Fatal(err)
		}
		return [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}
	}
	t.Run("all_stars_on_win", func(t *testing.T) {
		withValue(t, &allStarsOnWin, true)
		got := stars(t)
		for i, rule := range rules {
			if rule[0] != 0 && got[i] != starNeed(rule[0], rule[1]) {
				t.Errorf("star %d (type %d): %d, expected %d", i+1, rule[0], got[i], starNeed(rule[0], rule[1]))
			}
		}
	})
	t.Run("without_all_stars", func(t *testing.T) {
		withValue(t, &allStarsOnWin, false)
		got := stars(t)
		for i, rule := range rules {
			want := uint32(0)
			if rule[0] >= starAllEnemies && rule[0] <= starFullCombo && (rule[0] != starMaxShips || rule[1] >= 1) {
				want = starNeed(rule[0], rule[1])
			}
			if got[i] != want {
				t.Errorf("star %d (type %d): %d, expected %d", i+1, rule[0], got[i], want)
			}
		}
	})
}

// --- questprogress.go: live counters and computed progress (engine),
// manual_autocomplete (layer)

func TestCharacterization_Mixed_Missions(t *testing.T) {
	var manual []uint32
	for id, c := range taskConfigs {
		if c.Type == taskTypeManual && manualUncounted[c.SubType] {
			manual = append(manual, id)
		}
	}
	if len(manual) == 0 {
		// the engine counts the 45 steps (manualsteps.go); the layer counts none as
		// done
		for id, c := range taskConfigs {
			if c.Type == taskTypeManual && localManualDone(c) {
				t.Errorf("the layer counts step %d (sub_type %d) as done", id, c.SubType)
			}
		}
		return
	}
	slices.Sort(manual)
	step := taskConfigs[manual[0]]
	theProgress := func(t *testing.T) (uint32, bool) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		p, ok, err := newQuestState(context.Background(), game.DB.Queries, c.ID).progress(step)
		if err != nil {
			t.Fatal(err)
		}
		return p, ok
	}
	t.Run("real_config", func(t *testing.T) {
		s := questSettings()
		if !s.liveCounters || !s.derived || !s.manualAuto {
			t.Fatalf("quests.json real: %+v", s)
		}
		if p, ok := theProgress(t); !ok || p != step.TargetNum {
			t.Errorf("Manual step %d: %d %v, expected done (%d)", manual[0], p, ok, step.TargetNum)
		}
		if len(questEvents(TaskEvent{SubType: 1, Count: 1})) != 1 {
			t.Error("live counters off")
		}
	})
	t.Run("without_manual_autocomplete", func(t *testing.T) {
		withValue(t, &questSettings, questsConfig{liveCounters: true, derived: true})
		if p, ok := theProgress(t); ok && p == step.TargetNum {
			t.Errorf("Manual step %d done without manual_autocomplete", manual[0])
		}
	})
	t.Run("off", func(t *testing.T) {
		withValue(t, &questSettings, questsConfig{})
		if _, ok := theProgress(t); ok {
			t.Error("progress computed with the feature off")
		}
		// The live counters are the engine's, they are not turned off with quests.json
		if len(questEvents(TaskEvent{SubType: 1, Count: 1})) != 1 {
			t.Error("the live counters were turned off with the feature")
		}
	})
}

// --- dailyreset.go: daily reset (engine) and renew_when_all_claimed
// (layer)

func TestCharacterization_Mixed_DailyOnClaimAll(t *testing.T) {
	prepare := func(t *testing.T, all bool) (*Game, db.Commander) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		ctx := context.Background()
		for _, id := range dailyTasks.ids {
			game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
		}
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, dailyTasks.ids, uint32(dayShop.Unix())); err != nil {
			t.Fatal(err)
		}
		for i, id := range dailyTasks.ids {
			if !all && i == 0 {
				continue
			}
			if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(dayShop.Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatal(err)
			}
		}
		return game, c
	}
	renew := func(t *testing.T, game *Game, c db.Commander) []int {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.renewDailiesAfterClaim(client); err != nil {
			t.Fatal(err)
		}
		return idsSent(t, client)
	}
	t.Run("real_config_off", func(t *testing.T) {
		if dailyTasks.whenAllClaimed {
			t.Skip("renew_when_all_claimed on in the real config")
		}
		game, c := prepare(t, true)
		if ids := renew(t, game, c); len(ids) != 0 {
			t.Fatalf("sent %v", ids)
		}
	})
	t.Run("on", func(t *testing.T) {
		if err := withConfig(t, "daily_tasks.json", withFields(t, "daily_tasks.json", map[string]any{"enabled": true, "renew_when_all_claimed": true}), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		game, c := prepare(t, true)
		ids := renew(t, game, c)
		if len(ids) != 2 || ids[0] != 20004 || ids[1] != 20003 {
			t.Fatalf("sent %v, expected SC_20004 and SC_20003", ids)
		}
		for _, id := range dailyTasks.ids {
			task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: c.ID, TaskID: id})
			if err != nil || task.SubmitTime != 0 {
				t.Errorf("%d was not renewed: %+v %v", id, task, err)
			}
		}
		// with one unclaimed, nothing
		game, c = prepare(t, false)
		if ids := renew(t, game, c); len(ids) != 0 {
			t.Fatalf("with one unclaimed it sent %v", ids)
		}
	})
}

// --- eventpt.go: the maps' PT (formula) and multiplier / table_multiplier
// (layer)

func TestCharacterization_Mixed_PTByMap(t *testing.T) {
	// with the Light-Chasing Sea of Stars rotation (maps 5301) active since
	// before the test's day, whatever its number
	if !withRotationOf(t, 5301, "2026-11-29") {
		return
	}
	now := dayShop
	var ids []uint32
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var template *chapterTemplate
	var resource, tier uint32
	for _, id := range ids {
		if r, n := chapterPT(chapterTemplates[id], now); r != 0 {
			template, resource, tier = chapterTemplates[id], r, n
			break
		}
	}
	if template == nil {
		t.Fatal("no open event map with PT on " + now.Format("2006-01-02"))
	}
	t.Logf("chapter %d: PT %d, position %d", template.id, resource, tier)
	real := eventPTSettings()
	amount := func(drops []*protobuf.DROPINFO) uint32 {
		for _, d := range drops {
			if d.GetType() == dropTypeResource && d.GetId() == resource {
				return d.GetNumber()
			}
		}
		return 0
	}
	t.Run("current_formula", func(t *testing.T) {
		// the formula is the layer's (event_pt.json, an option): the engine pays the
		// client's table per expedition (see TestEngine_Events_PTWithoutClient,
		// TestOracle_Events_BonusOfDay)
		if !real.on {
			t.Fatal("the real event_pt.json is off")
		}
		common := uint32(real.base * float64(tier) * real.multiplier)
		boss := uint32(real.base * float64(tier) * real.multiplier * real.bossMultiplier)
		if got := amount(eventPTBattleDrops(template, 0, false, now)); got != common {
			t.Errorf("common: %d, expected %d", got, common)
		}
		if got := amount(eventPTBattleDrops(template, 0, true, now)); got != boss {
			t.Errorf("boss: %d, expected %d", got, boss)
		}
	})
	t.Run("without_multiplier", func(t *testing.T) {
		c := real
		c.multiplier = 1
		withValue(t, &eventPTSettings, c)
		if got, want := amount(eventPTBattleDrops(template, 0, false, now)), uint32(real.base*float64(tier)); got != want {
			t.Errorf("x1: %d, expected %d", got, want)
		}
	})
	t.Run("official_table_by_expedition", func(t *testing.T) {
		// an expedition with official per-enemy rewards of an open activity
		var exps []uint32
		for e := range eventPTTables() {
			exps = append(exps, e)
		}
		slices.Sort(exps)
		for _, e := range exps {
			drops := eventPTTableDrops(e, real.tableMultiplier, now)
			if len(drops) == 0 {
				continue
			}
			one := eventPTTableDrops(e, 1, now)
			for i, d := range drops {
				if want := uint32(float64(one[i].GetNumber())*real.tableMultiplier + 0.5); d.GetNumber() != want {
					t.Errorf("expedition %d: %d, expected %d", e, d.GetNumber(), want)
				}
			}
			t.Logf("expedition %d: %d official rewards x%g", e, len(drops), real.tableMultiplier)
			return
		}
		t.Log("no expedition with official rewards open today")
	})
	t.Run("off", func(t *testing.T) {
		c := real
		c.on = false
		withValue(t, &eventPTSettings, c)
		if drops := eventPTBattleDrops(template, 0, true, now); drops != nil {
			t.Fatalf("off: %v", drops)
		}
	})
}

// --- guildbossplus.go: notice to the game (engine) and attempts and joins (layer)

func TestCharacterization_Mixed_BossGuild(t *testing.T) {
	t.Run("real_config", func(t *testing.T) {
		s := guildBossSettings()
		if s.attempts == 0 {
			t.Fatal("real guild_boss.json without daily_attempts")
		}
		if guildBossDailyLimit() != max(s.attempts, guildBossDailyCount) {
			t.Errorf("daily limit %d", guildBossDailyLimit())
		}
		if !s.unlimitedJoins && s.monthlyJoins > 0 && guildJoinsCap() != s.monthlyJoins {
			t.Errorf("joins per month %d", guildJoinsCap())
		}
		if s.clientLimit && (guildClientJoinsCap() != s.monthlyJoins || guildBossReportedCount(2) != 2) {
			t.Errorf("with client_limit: cap %d, count %d", guildClientJoinsCap(), guildBossReportedCount(2))
		}
		t.Logf("%d attempts, %d joins per month, client_limit %v", s.attempts, guildJoinsCap(), s.clientLimit)
	})
	t.Run("without_client_limit", func(t *testing.T) {
		withValue(t, &guildBossSettings, guildBossConfig{attempts: 10, monthlyJoins: 15})
		if guildClientJoinsCap() != 0 {
			t.Error("the game must not know the cap")
		}
		if guildBossReportedCount(2) != 0 || guildBossReportedCount(guildBossDailyLimit()) != guildBossDailyLimit() {
			t.Errorf("count: %d with 2, %d at the limit", guildBossReportedCount(2), guildBossReportedCount(guildBossDailyLimit()))
		}
	})
	t.Run("unlimited_joins", func(t *testing.T) {
		withValue(t, &guildBossSettings, guildBossConfig{attempts: 10, unlimitedJoins: true, clientLimit: true})
		if guildJoinsCap() != math.MaxUint32 || guildReportedJoins(5) != 0 || guildClientJoinsCap() != 0 {
			t.Errorf("cap %d, reported %d, the game's cap %d", guildJoinsCap(), guildReportedJoins(5), guildClientJoinsCap())
		}
	})
	t.Run("off", func(t *testing.T) {
		withValue(t, &guildBossSettings, guildBossConfig{})
		if guildBossDailyLimit() != guildBossDailyCount || guildJoinsCap() != guildJoinsPerMonth || guildClientJoinsCap() != 0 {
			t.Errorf("limit %d, joins %d, the game's cap %d", guildBossDailyLimit(), guildJoinsCap(), guildClientJoinsCap())
		}
		for _, n := range []uint32{0, 1, 5} {
			if guildBossReportedCount(n) != n || guildReportedJoins(n) != n {
				t.Errorf("counts changed with %d", n)
			}
		}
	})
}

// --- npctrust.go: the trust pages' PT from bosses

func TestCharacterization_Mixed_TrustNPC(t *testing.T) {
	now := dayShop
	real := npcTrustSettings()
	var ids []uint32
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var template *chapterTemplate
	var drops []*protobuf.DROPINFO
	for _, id := range ids {
		if d := npcTrustDropsFor(real, chapterTemplates[id], 0, true, nil, nil, now); len(d) > 0 {
			template, drops = chapterTemplates[id], d
			break
		}
	}
	t.Run("real_config", func(t *testing.T) {
		if template == nil {
			t.Skip("no trust page open on " + now.Format("2006-01-02"))
		}
		t.Logf("chapter %d: %v", template.id, drops)
		if npcTrustDropsFor(real, template, 0, false, nil, nil, now) != nil {
			t.Error("without a boss it pays")
		}
		// with the group's ship afloat, double
		for _, page := range real.Pages {
			if !page.DoubleIfAfloat || page.ShipGroup == 0 {
				continue
			}
			// only an open page pays (the test does not depend on the active rotation)
			if _, open := openActivity(page.Activity, now); !open {
				continue
			}
			ship := db.Ship{ID: 1, TemplateID: page.ShipGroup*10 + 1}
			stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(1), HpRest: proto.Uint32(100)}}
			double := npcTrustDropsFor(real, template, 0, true, stats, map[uint32]db.Ship{1: ship}, now)
			total := func(ds []*protobuf.DROPINFO) uint32 {
				n := uint32(0)
				for _, d := range ds {
					n += d.GetNumber()
				}
				return n
			}
			if total(double) <= total(drops) {
				t.Errorf("with ship %d afloat: %v, without it %v", page.ShipGroup, double, drops)
			}
			break
		}
	})
	t.Run("off", func(t *testing.T) {
		for _, id := range ids {
			if d := npcTrustDropsFor(npcTrustFile{}, chapterTemplates[id], 0, true, nil, nil, now); d != nil {
				t.Fatalf("off: chapter %d pays %v", id, d)
			}
		}
	})
}

// --- gamedata\overrides.go: the 9.3.397 overlay (engine) with and without
// the rules of table_overrides.json (layer)

func overlayRows(t *testing.T, table string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", "overlay", table+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if rows, ok := m["rows"]; ok {
		m = nil
		if err := json.Unmarshal(rows, &m); err != nil {
			t.Fatal(err)
		}
	}
	for k := range m {
		if len(k) > 0 && k[0] == '_' {
			delete(m, k)
		}
	}
	return m
}

func TestCharacterization_Mixed_Overlay(t *testing.T) {
	check := func(t *testing.T) {
		t.Helper()
		rows := overlayRows(t, "ship_data_template")
		if len(rows) == 0 {
			t.Fatal("ship_data_template's overlay empty")
		}
		engine := tableEngine(t, "ship_data_template")
		keys := make([]string, 0, len(rows))
		for k := range rows {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var v any
			if err := json.Unmarshal(rows[k], &v); err != nil {
				t.Fatal(err)
			}
			if !normalEqual(engine[k], normalizeTest(v)) {
				t.Errorf("overlay row %s different in the engine", k)
			}
		}
		t.Logf("%d overlay rows in ship_data_template", len(keys))
	}
	t.Run("with_rules", check)
	t.Run("without_rules", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"table_overrides.json": absent}) {
			return
		}
		check(t)
	})
}
