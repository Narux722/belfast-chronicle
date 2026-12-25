//go:build !core

package game

// The bots through what moves the server's time or its events: "$ day", a new
// season, days with the server off, another rotation; and with everything off.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// clockAt sets the server's clock to UTC-1 moved shift seconds on, until the
// end of the test.
func clockAt(t *testing.T) func(shift int64) {
	t.Helper()
	zone := gamedata.Zone()
	previousBase, hadBase := region.BaseOffset()
	t.Cleanup(func() {
		region.SetZone(zone)
		if hadBase {
			region.SetBaseOffset(previousBase)
		} else {
			region.ClearBaseOffset()
		}
	})
	region.SetBaseOffset(-60)
	return func(shift int64) { region.SetZone(region.ShiftedZone(region.ClockName(-60), -60, shift)) }
}

// TestLocal_ExerciseLadder_NextDayGoesOn: the standings after "$ day" are
// those the same season has a day later, not another season's.
func TestLocal_ExerciseLadder_NextDayGoesOn(t *testing.T) {
	setClock := clockAt(t)
	setClock(0)
	census := testCensus(120)
	at := seasonStart().Add(5*24*time.Hour + 7*time.Hour)
	later := ladderRows(newLadder(census, exerciseLadderConfig{}), at.Add(24*time.Hour))
	l := newLadder(census, exerciseLadderConfig{})
	before := map[uint32]int64{}
	for _, row := range ladderRows(l, at) {
		before[row.ID] = row.Score
	}
	setClock(86400)
	after := ladderRows(l, at)
	for _, row := range after {
		if row.Score < before[row.ID] {
			t.Errorf("bot %d went from %d to %d", row.ID, before[row.ID], row.Score)
		}
	}
	if !slices.Equal(after, later) {
		t.Error("the standings after $ day are not those of a day later")
	}
}

// TestLocal_ExerciseLadder_SeasonsDiffer: two seasons in a row are not the
// same one played again.
func TestLocal_ExerciseLadder_SeasonsDiffer(t *testing.T) {
	l := newLadder(testCensus(120), exerciseLadderConfig{})
	at := seasonStart().Add(6 * 24 * time.Hour)
	if slices.Equal(ladderRows(l, at), ladderRows(l, at.Add(exerciseSeasonLength))) {
		t.Error("the next season has the same standings")
	}
}

// TestLocal_ExerciseUnusedAttempts_NextDay: after "$ day" the commander's
// season and the attempts that ran out in it go on together.
func TestLocal_ExerciseUnusedAttempts_NextDay(t *testing.T) {
	ctx := context.Background()
	clockAt(t)(0)
	on, clock := `{"enabled": true}`, `{"enabled": true, "utc_offset_minutes": -60, "display_utc_offset_minutes": -180}`
	withConfig(t, gmDayFile, &on, nil)
	withConfig(t, serverClockFileName, &clock, nil)
	old := exerciseUnusedAttempts
	exerciseUnusedAttempts = 2
	t.Cleanup(func() { exerciseUnusedAttempts = old })

	game := newGame(t)
	now := time.Now()
	cid := newTestCommander(t, game.DB, now).ID
	fight := func() db.CommanderExercise {
		t.Helper()
		var state db.CommanderExercise
		if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
			var err error
			if state, err = loadExercise(ctx, queries, cid, time.Now()); err != nil {
				return err
			}
			gain, err := localExerciseDuel(newTx(ctx, queries, cid), state, true, 10, time.Now())
			if err != nil {
				return err
			}
			state.Score += gain
			return saveExercise(ctx, queries, state)
		}); err != nil {
			t.Fatal(err)
		}
		return state
	}
	unused := func() exerciseUnused {
		t.Helper()
		raw, err := game.DB.GetLocalSetting(ctx, exerciseUnusedKey)
		if err != nil {
			t.Fatal(err)
		}
		var all map[uint32]exerciseUnused
		if err := json.Unmarshal(raw, &all); err != nil {
			t.Fatal(err)
		}
		return all[cid]
	}
	before := fight()
	if unused().Season != before.Season {
		t.Fatalf("the attempts are counted for season %d, not %d", unused().Season, before.Season)
	}
	lastDay := periodStart(now, exerciseSeasonLength).Add(exerciseSeasonLength).Sub(now) <= 24*time.Hour
	client := fakeClient(cid)
	if handled, err := game.gmDayCommand(client, &protobuf.CS_11100{Cmd: proto.String(gmDayCmd)}); !handled || err != nil {
		t.Fatalf("$ day: handled %v, %v", handled, err)
	}
	if answer := firstOne[*protobuf.SC_11101](t, client, 11101); answer.GetResult() != 0 {
		t.Fatalf("$ day answered %d: %s", answer.GetResult(), answer.GetMsg())
	}
	state := fight()
	if state.Season == before.Season {
		t.Fatal("$ day didn't move the season's start")
	}
	if lastDay {
		if state.Score > before.Score {
			t.Errorf("a new season begins at %d", state.Score)
		}
		return
	}
	if state.Score < before.Score+10 {
		t.Errorf("after $ day the score went from %d to %d", before.Score, state.Score)
	}
	if got := unused(); got.Season != state.Season {
		t.Errorf("after $ day the attempts are of season %d, the commander of %d", got.Season, state.Season)
	}
}

// TestLocal_BossesOfBots_AfterDaysOff: with the server off for days the list
// is full again at the first look, of bosses still alive, and the day's
// assists are back.
func TestLocal_BossesOfBots_AfterDaysOff(t *testing.T) {
	census := shippedCensus(t)
	now := serverNow()
	if currentWorldBoss(now) == 0 {
		t.Skip("no META Showdown season")
	}
	withCensusBosses(t, 3, 2)
	seatedGuildBots(t, census)
	worldBossPlus.BotBosses.HPLossPercentPerHour = 4
	state := &botBossState{}
	state.refresh(now)
	state.Assists = 3
	later := now.Add(5 * 24 * time.Hour)
	for range 5 { // one boss comes back every refresh_minutes
		state.refresh(later)
		later = later.Add(31 * time.Minute)
	}
	if len(state.Bosses) != 5 && currentWorldBoss(later) != 0 {
		t.Errorf("after days off there are %d bosses, not 5", len(state.Bosses))
	}
	if state.Assists != 0 {
		t.Errorf("%d of the day's assists are spent after days off", state.Assists)
	}
	for _, boss := range state.Bosses {
		if boss.HP == 0 || boss.Last <= later.Add(-31*time.Minute).Unix() {
			t.Errorf("boss %d is gone and still listed", boss.ID)
		}
	}
}

// TestLocal_Bots_AnotherRotation: what is kept of the bots is nobody's event:
// another rotation leaves it as it was, and so does coming back.
func TestLocal_Bots_AnotherRotation(t *testing.T) {
	ctx, store := context.Background(), newBase(t)
	kept := map[string]string{
		exerciseUnusedKey:      `{"1":{"season":1797000000,"at":1797000000,"stock":5,"pool":4}}`,
		guildBotsSettingKey:    `{"guild_id":100001}`,
		guildBotRecommendedKey: `{"guild_id":100001,"ships":[{"member_id":1100000001,"ship_id":2000000011}]}`,
		worldBossBotBossesKey:  `{"1":{"day":1797000000}}`,
	}
	for key, value := range kept {
		if err := store.SetLocalSetting(ctx, key, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	for _, active := range []string{"rA", "rB", "rA", ""} {
		change(t, store, rotationOfTest(active))
		for key, value := range kept {
			if got, err := store.GetLocalSetting(ctx, key); err != nil || string(got) != value {
				t.Errorf("in rotation %q, %s is %s (%v)", active, key, got, err)
			}
		}
	}
}

// TestLocal_Bots_AllOff: the package brings the bots on, and with their files
// turned off they add nothing anywhere.
func TestLocal_Bots_AllOff(t *testing.T) {
	census := shippedCensus(t)
	seatedGuildBots(t, census) // members left from when they were on
	exerciseLadder.Store(newLadder(census, exerciseLadderConfig{}))
	for _, file := range []struct {
		name string
		load func() error
	}{{"exercise_bots.json", loadExerciseBots}, {"guild_bots.json", loadGuildBots}, {"world_boss.json", loadWorldBossPlus}, {"bot_guilds.json", loadBotGuilds}} {
		raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", file.name))
		if err != nil {
			t.Fatal(err)
		}
		const on, off = `"enabled": true`, `"enabled": false`
		if !strings.Contains(string(raw), on) {
			t.Errorf("%s comes turned off", file.name)
		}
		contents := strings.Replace(string(raw), on, off, 1)
		withConfig(t, file.name, &contents, file.load)
		if err := file.load(); err != nil {
			t.Fatal(err)
		}
	}
	const guild = 100001
	if rows, err := exerciseStandingsExt([]db.ListExerciseStandingsRow{{ID: 1, Score: 10}}, nil); err != nil || len(rows) != 1 {
		t.Errorf("%d in the exercise standings (%v)", len(rows), err)
	}
	if err := newBase(t).InTx(context.Background(), func(queries *db.Queries) error {
		gain, err := exerciseDuelExt(newTx(context.Background(), queries, 1), db.CommanderExercise{CommanderID: 1, Season: seasonStart().Unix()}, true, 10, seasonStart().Add(40*time.Hour))
		if gain != 10 {
			t.Errorf("a win worth 10 adds %d", gain)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := guildExtraMembersExt(guild); n != 0 {
		t.Errorf("%d bot members", n)
	}
	if lent := guildAssaultFleetsExt(guild); len(lent) != 0 {
		t.Errorf("%d bots lend ships", len(lent))
	}
	if list := guildListExt(nil, 30); len(list) != 0 {
		t.Errorf("%d bot guilds on the join page", len(list))
	}
	if found := guildSearchExt(0, "a"); len(found) != 0 {
		t.Errorf("%d bot guilds found", len(found))
	}
	if botBossesOn() {
		t.Error("the bosses of bots are on")
	}
}
