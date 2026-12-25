package game

// Oracles and engine tests of the event maps.

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ggmolly/belfast/internal/gamedata"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// rowsByID re-indexes a client table by each row's id field (arm64's come as
// a list).
func rowsByID(table map[string]any) map[uint32]map[string]any {
	rows := map[uint32]map[string]any{}
	for _, v := range table {
		if row, ok := v.(map[string]any); ok {
			if id, ok := row["id"].(float64); ok {
				rows[uint32(id)] = row
			}
		}
	}
	return rows
}

func fieldNumber(row map[string]any, field string) uint32 {
	if v, ok := row[field].(float64); ok {
		return uint32(v)
	}
	return 0
}

// TestOracle_Events_BonusOfDay: chapterDailyBonus must give the same as
// Chapter:GetRestDailyBonus and GetDailyBonusRate (model/vo/chapter.lua),
// computed with the client's table: the largest bonus_time of the boss's
// expeditions minus today's wins (never negative; 0 in War Archives), and
// the largest bonus_rate, which with 0 the game shows as x5
// (GetDailyBonusIconName).
func TestOracle_Events_BonusOfDay(t *testing.T) {
	expeditions := rowsByID(tableClient(t, "expedition_activity_template"))
	sent, err := gamedata.Table[struct {
		Time uint32 `json:"bonus_time"`
	}]("expedition_activity_template") // with what the server's tables tell the client
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]uint32, 0, len(chapterTemplates))
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	withBonus, cases := 0, 0
	var different []string
	for _, id := range ids {
		template := chapterTemplates[id]
		if slices.ContainsFunc(template.bosses, func(boss uint32) bool {
			row, ok := expeditions[boss]
			return ok && sent[boss].Time != fieldNumber(row, "bonus_time")
		}) {
			continue // a rule on the table changed it, for the game too
		}
		times, theRate := uint32(0), uint32(0)
		for _, boss := range template.bosses {
			if row, ok := expeditions[boss]; ok {
				times, theRate = max(times, fieldNumber(row, "bonus_time")), max(theRate, fieldNumber(row, "bonus_rate"))
			}
		}
		if isRemasterChapter(id) {
			times = 0
		}
		if times > 0 {
			withBonus++
		}
		if theRate == 0 {
			theRate = 5
		}
		for _, today := range []uint32{0, 1, 2} {
			cases++
			rest := uint32(0)
			if times > today {
				rest = times - today
			}
			r, rate := chapterDailyBonus(template, today)
			if r != rest || (rest > 0 && rate != theRate) {
				different = append(different, fmt.Sprintf("chapter %d, %d wins today: engine %d x%d, client %d x%d", id, today, r, rate, rest, theRate))
			}
		}
	}
	if withBonus == 0 {
		t.Fatal("no chapter with a bonus in the client's table")
	}
	for i, d := range different {
		if i == 10 {
			t.Errorf("... and %d more", len(different)-10)
			break
		}
		t.Error(d)
	}
	t.Logf("%d chapters with a bonus, %d cases", withBonus, cases)
}

// TestEngine_Events_BonusOfOlderMaps: the maps whose activity names no PT that the
// client still has pay the bonus on what their boss gives. The game shows theirs.
func TestEngine_Events_BonusOfOlderMaps(t *testing.T) {
	const activity, boss = 990100, 990101
	activityConfigs[activity] = activityConfig{ID: activity, Time: gamedata.Window{Always: true}}
	tables := eventPTTables()
	tables[boss] = [][]uint32{{activity + 1, 700, 9}, {activity, 121, 20}}
	eventDailyBonuses()[boss] = eventDailyBonus{times: 1}
	t.Cleanup(func() { delete(activityConfigs, activity); delete(tables, boss); delete(eventDailyBonuses(), boss) })
	template := &chapterTemplate{id: 990102, mapID: 990103, bosses: []uint32{boss}}
	rest, rate := chapterDailyBonus(template, 0)
	got := applyDailyBonus([]*protobuf.DROPINFO{dropInfo(dropTypeResource, 121, 20), dropInfo(dropTypeResource, 700, 9)}, template, rate, time.Now())
	if rest != 1 || got[0].GetNumber() != 100 || got[1].GetNumber() != 9 {
		t.Errorf("%d wins with the bonus x%d: the map's PT %d (want 100), another's %d (want 9)", rest, rate, got[0].GetNumber(), got[1].GetNumber())
	}
	// of two that are open, the one of the activity of maps, wherever it comes in the row
	activityConfigs[activity] = activityConfig{ID: activity, Type: activityTypeEventMaps, Time: gamedata.Window{Always: true}}
	activityConfigs[activity+1] = activityConfig{ID: activity + 1, Time: gamedata.Window{Always: true}}
	t.Cleanup(func() { delete(activityConfigs, activity+1) })
	if _, id := bossPTDrop(template, time.Now()); id != 121 {
		t.Errorf("a boss that pays two: the maps' PT is %d, want 121", id)
	}
}

// TestEngine_Events_BonusOfDay: on the day's first win against the boss of
// an open event map, only the map's PT (the one the bonus icon shows) is
// multiplied; with today's wins used up, nothing. And today's wins go back
// to 0 on logging in another day, as the game does in its DayCall
// (ChapterProxy timeCall).
func TestEngine_Events_BonusOfDay(t *testing.T) {
	now := time.Now()
	var template *chapterTemplate
	var kind, pt, rate uint32
	ids := make([]uint32, 0, len(chapterTemplates))
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		k, p := eventMapPTDrop(chapterTemplates[id], now)
		if _, r := chapterDailyBonus(chapterTemplates[id], 0); p != 0 && r > 0 {
			template, kind, pt, rate = chapterTemplates[id], k, p, r
			break
		}
	}
	if template == nil {
		t.Skip("no open event map with a bonus in the test data (the active rotation)")
	}
	t.Logf("chapter %d: PT (%d, %d) x%d", template.id, kind, pt, rate)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	drops := []*protobuf.DROPINFO{dropInfo(kind, pt, 30), dropInfo(dropTypeItem, 20001, 2)}
	got, err := game.eventDailyBonusDrops(ctx, c.ID, template, true, now, drops)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].GetNumber() != 30*rate || got[1].GetNumber() != 2 {
		t.Errorf("chapter %d, first of the day: PT %d and other %d; expected PT %d (x%d) and the other unchanged", template.id, got[0].GetNumber(), got[1].GetNumber(), 30*rate, rate)
	}
	if drops[0].GetNumber() != 30 {
		t.Error("changed the original list")
	}
	if got, _ := game.eventDailyBonusDrops(ctx, c.ID, template, false, now, drops); got[0].GetNumber() != 30 {
		t.Errorf("a common fleet has no bonus: PT %d", got[0].GetNumber())
	}
	// today's bonus spent
	progress := db.ChapterProgress{CommanderID: c.ID, ChapterID: template.id, TodayDefeatCount: 9, DefeatCount: 9}
	if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams(progress)); err != nil {
		t.Fatal(err)
	}
	if got, _ := game.eventDailyBonusDrops(ctx, c.ID, template, true, now, drops); got[0].GetNumber() != 30 {
		t.Errorf("with today's bonus spent: PT %d", got[0].GetNumber())
	}
	// on logging in the same day it does not go back to 0; on another day, it does
	commander, err := game.DB.GetCommander(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	commander.LastOnline = now.Unix()
	if err := game.engineOnLogin(ctx, commander, now); err != nil {
		t.Fatal(err)
	}
	if p, _ := chapterProgress(ctx, game.DB.Queries, c.ID, template.id); p.TodayDefeatCount != 9 {
		t.Errorf("same day: %d wins today, expected 9", p.TodayDefeatCount)
	}
	commander.LastOnline = startOfDay(now).Add(-time.Hour).Unix()
	if err := game.engineOnLogin(ctx, commander, now); err != nil {
		t.Fatal(err)
	}
	if p, _ := chapterProgress(ctx, game.DB.Queries, c.ID, template.id); p.TodayDefeatCount != 0 || p.DefeatCount != 9 {
		t.Errorf("another day: %d wins today (expected 0) and %d in all (9)", p.TodayDefeatCount, p.DefeatCount)
	}
}

// TestEngine_Events_PTWithoutClient: the rotations' events whose expeditions
// have no pt_drop_display in the client (2024's fireworks, among others,
// which the client pruned) give the PT of server/event_pt_drops.json, by
// activity: only the activities the client's row does not pay (the client's
// table wins in the ones it has with an amount).
func TestEngine_Events_PTWithoutClient(t *testing.T) {
	file := eventPTDropsWithoutClient()
	if len(file) < 42+66 {
		t.Fatalf("%d bosses in %s, at least 42 from the rotations' events and 66 from 2024's fireworks (the campaign coins share those expeditions)", len(file), eventPTDropsFile)
	}
	client := rowsByID(tableClient(t, "expedition_activity_template"))
	activities := func(id uint32) map[uint32]bool {
		acts := map[uint32]bool{}
		var logins []any
		switch list := client[id]["pt_drop_display"].(type) {
		case []any:
			logins = list
		case map[string]any:
			for _, v := range list {
				logins = append(logins, v)
			}
		}
		for _, e := range logins {
			switch e := e.(type) {
			case []any:
				if len(e) > 2 { // without an amount the client only shows its icon
					if a, ok := e[0].(float64); ok {
						acts[uint32(a)] = true
					}
				}
			case map[string]any:
				if a, ok := e["1"].(float64); ok && e["3"] != nil {
					acts[uint32(a)] = true
				}
			}
		}
		return acts
	}
	for id, logins := range file {
		ofTheClient := activities(id)
		for _, login := range logins {
			if ofTheClient[login[0]] {
				t.Errorf("expedition %d: the client already has activity %d, the file is not needed", id, login[0])
			}
			if !slices.ContainsFunc(eventPTTables()[id], func(e []uint32) bool { return slices.Equal(e, login) }) {
				t.Errorf("expedition %d: the engine pays %v, %v from the file is missing", id, eventPTTables()[id], login)
			}
		}
	}
	// 3-1's boss has Shinano's trust in the client [51021, 707, 7] and also pays
	// the 70 Festive Shooting Stars of 2024
	if got := fmt.Sprint(eventPTTables()[301000]); !strings.Contains(got, "[51021 707 7]") || !strings.Contains(got, "[5185 391 70]") {
		t.Errorf("3-1: the engine pays %s, expected [51021 707 7] and [5185 391 70]", got)
	}
	if now := time.Now(); func() bool { _, open := openActivity(5185, now); return open }() {
		// the battle pays them, also the Joint Operation (Easy 20); field by field:
		// a protobuf message's text puts in random spaces
		has := func(drops []*protobuf.DROPINFO, id, n uint32) bool {
			return slices.ContainsFunc(drops, func(d *protobuf.DROPINFO) bool {
				return d.GetType() == dropTypeResource && d.GetId() == id && (n == 0 || d.GetNumber() == n)
			})
		}
		if drops := eventPTTableDrops(301000, 1, now); !has(drops, 391, 70) {
			t.Errorf("3-1 with page 5185 open: %v, the 70 of resource 391 are missing", drops)
		}
		if drops := eventPTBattleDrops(nil, 1789001, false, now); !has(drops, 391, 0) {
			t.Errorf("Joint Operation Easy: %v, the stars are missing", drops)
		}
	} else {
		t.Log("page 5185 is closed in the test data: no fireworks case")
	}
	// The test data's rotation: Heart-Linking Harmony SP3 gives 90 of
	// resource 407 while its page 5308 is open
	if _, open := openActivity(5308, time.Now()); open {
		drops := eventPTTableDrops(1802013, 1, time.Now())
		if len(drops) != 1 || drops[0].GetId() != 407 || drops[0].GetNumber() != 90 {
			t.Errorf("Harmony SP3: %v, expected 90 of resource 407", drops)
		}
	} else {
		t.Log("page 5308 is closed in the test data: nothing to compare")
	}
}

// TestEngine_Events_PTFollowsARotation: each drop of event_pt_drops.json is
// paid by an activity of some rotation, and only while it runs. The rotations
// are the layer's: which ones its active one opens, TestLocal_Events_PTOfTheActiveRotation.
// The activities that wait for their screen, out of the rotation meanwhile, are in
// its "pendientes".
func TestEngine_Events_PTFollowsARotation(t *testing.T) {
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("no event_rotation.json")
	}
	var rot struct {
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
			Waiting []struct {
				Activities []uint32 `json:"activities"`
			} `json:"pendientes"`
			Replaced map[string]uint32 `json:"replaced"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &rot); err != nil {
		t.Fatal(err)
	}
	ofRotation := map[uint32][]string{}
	waiting := map[uint32]bool{}
	for _, r := range rot.Rotations {
		for _, ev := range r.Waiting {
			for _, a := range ev.Activities {
				waiting[a] = true
			}
		}
		for id := range r.Replaced { // another run of an event that is there
			n, err := strconv.ParseUint(id, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			waiting[uint32(n)] = true
		}
		for _, ev := range r.Events {
			for _, a := range ev.Activities {
				ofRotation[a] = append(ofRotation[a], r.ID)
			}
		}
	}
	views := map[uint32]bool{}
	for expedition, logins := range eventPTDropsWithoutClient() {
		for _, e := range logins {
			a := e[0]
			if views[a] {
				continue
			}
			views[a] = true
			if len(ofRotation[a]) == 0 {
				if !waiting[a] {
					t.Errorf("activity %d of event_pt_drops.json is in no rotation", a)
				}
				continue
			}
			t.Run(strconv.FormatUint(uint64(a), 10), func(t *testing.T) {
				pays := func() bool {
					return slices.ContainsFunc(eventPTTableDrops(expedition, 1, time.Now()), func(drop *protobuf.DROPINFO) bool { return drop.GetId() == e[1] })
				}
				closeTestActivity(t, a)
				if pays() {
					t.Error("pays while closed")
				}
				openTestActivity(t, a, activityConfigs[a].Type)
				if !pays() {
					t.Error("doesn't pay while open")
				}
			})
		}
	}
}
