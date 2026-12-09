//go:build !core

package game

// Rules the active rotation puts in the tables so its events work (layer,
// gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// withOwnRotation runs the rest of the test in another process with a
// rotation added to the file and active since today; false in the one that
// launched it.
func withOwnRotation(t *testing.T, rotation map[string]any) bool {
	t.Helper()
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	list, _ := config["rotations"].([]any)
	config["rotations"] = append(list, rotation)
	config["active"] = rotation["id"]
	config["activated_at"] = todayOfTheServer()
	fresh, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))})
}

// The maps of a deleted run name in the client the activity of their last
// rerun (Aquilifer's Ballade 2022: on_activity 5597, from 2024, which the
// rotation does not open): with the rotation active they point to their
// event's open map activity (the first part), and those of an event the
// client has whole stay as they are. The rotation's own rules ("rules") are
// applied with it.
func TestLocal_Rotation_MapsOfRunDeletedAndOwnRules(t *testing.T) {
	rotation := map[string]any{
		"id":   "zz-maps",
		"name": "test of the maps of a deleted run",
		"events": []any{
			map[string]any{"name": "Aquilifer's Ballade", "activities": []any{4471, 4472}},
			map[string]any{"name": "Dreamwaker's Butterfly", "activities": []any{4451, 4452}},
		},
		"rules": map[string]any{
			"mini_game_hub": []any{map[string]any{"ids": []any{50}, "set": map[string]any{"act_id": 4471}}},
		},
	}
	if !withOwnRotation(t, rotation) {
		return
	}
	maps, err := gamedata.Table[struct {
		OnActivity uint32 `json:"on_activity"`
	}]("expedition_data_by_map")
	if err != nil {
		t.Fatal(err)
	}
	for _, chapterMap := range []uint32{1660001, 1660002, 1660011, 1660025, 1660026} {
		if got := maps[chapterMap].OnActivity; got != 4471 {
			t.Errorf("map %d: on_activity %d, expected 4471 (its event's open map activity)", chapterMap, got)
		}
	}
	// Dreamwaker's Butterfly's already name an open activity: they do not change
	if got := maps[1410002].OnActivity; got != 4451 {
		t.Errorf("map 1410002: on_activity %d, expected 4451 (as in the client)", got)
	}
	if got := miniGameHub[50].ActID; got != 4471 {
		t.Errorf("the rotation's own rule: hub 50 act_id %d, expected 4471", got)
	}
	if _, open := openActivity(4472, time.Now()); !open {
		t.Error("4472 is not open with the rotation that names it")
	}
}

// The chapters an open map activity lists that the client ties to another
// run's activity (closed with the rotation): they stay tied to the open
// one; the game refuses the sortie if the tied activity does not run.
func TestLocal_Rotation_ChaptersOfOtherRun(t *testing.T) {
	rotation := map[string]any{
		"id":   "zz-chapters",
		"name": "test of chapters tied to another run",
		"events": []any{
			map[string]any{"name": "Anthem of Remembrance", "activities": []any{4940}},
			map[string]any{"name": "Dreamwaker's Butterfly", "activities": []any{4451, 4452}},
		},
	}
	if !withOwnRotation(t, rotation) {
		return
	}
	chapters, err := gamedata.Table[struct {
		ActID uint32 `json:"act_id"`
	}]("chapter_template")
	if err != nil {
		t.Fatal(err)
	}
	for _, chapter := range []uint32{1730001, 1730002, 1730003} {
		if got := chapters[chapter].ActID; got != 4940 {
			t.Errorf("chapter %d: act_id %d, expected 4940 (the open map activity that lists it)", chapter, got)
		}
	}
	// Dreamwaker's Butterfly's are already tied to an open one: they do not change
	if got := chapters[1410001].ActID; got != 4451 && got != 4452 {
		t.Errorf("chapter 1410001: act_id %d, expected the client's (4451 or 4452)", got)
	}
}

// Two limited constructions of the same pool in one rotation: the one with
// the higher id stays in the pool and the other opens in a pool of its own
// (a copy of its pool's row), with its config_id and its event's tickets
// pointing to it; none stays closed.
func TestLocal_Rotation_OwnPoolByBanner(t *testing.T) {
	rotation := map[string]any{
		"id":   "zz-pools",
		"name": "test of two banners of the same pool",
		"events": []any{
			map[string]any{"name": "Parallel Superimposition", "activities": []any{5758, 5747}},
			map[string]any{"name": "Revelations of Dust", "activities": []any{5853, 5858}},
		},
	}
	if !withOwnRotation(t, rotation) {
		return
	}
	now := time.Now()
	for _, id := range []uint32{5758, 5853} {
		if _, open := openActivity(id, now); !open {
			t.Errorf("construction %d was left closed", id)
		}
	}
	if got := activityConfigs[5853].ConfigID; got != 10 {
		t.Errorf("5853 (the higher id): pool %d, expected 10", got)
	}
	if got := activityConfigs[5758].ConfigID; got != 1001 {
		t.Errorf("5758: pool %d, expected its own 1001", got)
	}
	pools, err := gamedata.Table[struct {
		Type uint32 `json:"type"`
		Icon string `json:"icon"`
	}]("ship_data_create_material")
	if err != nil {
		t.Fatal(err)
	}
	if pools[1001] != pools[10] || pools[1001].Type == 0 {
		t.Errorf("pool 1001 is not a copy of 10: %+v and %+v", pools[1001], pools[10])
	}
	var paid []uint32
	if err := json.Unmarshal(activityConfigs[5747].ConfigData, &paid); err != nil || len(paid) != 1 || paid[0] != 1001 {
		t.Errorf("tickets 5747 pay %v, expected [1001]", paid)
	}
	if err := json.Unmarshal(activityConfigs[5858].ConfigData, &paid); err != nil || len(paid) != 1 || paid[0] != 10 {
		t.Errorf("tickets 5858 (of the banner that stays in the pool) pay %v, expected [10]", paid)
	}
}

// Commission merits (activity type 11, engine): with one open, a one-hour
// commission gives 12 of its shop's coin (one every 5 minutes, gametip
// commission_event_tip); with none open, nothing.
func TestEngine_MeritsOfCommissions(t *testing.T) {
	rotation := map[string]any{
		"id":     "zz-meritos",
		"name":   "test of commission merits",
		"events": []any{map[string]any{"name": "Black Friday 2023", "activities": []any{5078, 5079}}},
	}
	if !withOwnRotation(t, rotation) {
		return
	}
	coin, ok := commissionMeritShops()[5078]
	if !ok || coin[1] == 0 {
		t.Fatalf("activity 5078 has no shop coin: %v", commissionMeritShops())
	}
	drops := commissionMerits(3600, time.Now())
	if len(drops) != 1 || drops[0].GetType() != coin[0] || drops[0].GetId() != coin[1] || drops[0].GetNumber() != 12 {
		t.Errorf("a one-hour commission gave %v; expected 12 of %v", drops, coin)
	}
	if drops := commissionMerits(299, time.Now()); len(drops) != 0 {
		t.Errorf("a commission of less than 5 minutes gave %v", drops)
	}
	if drops := commissionMerits(3600, time.Now().AddDate(3, 0, 0)); len(drops) != 0 {
		t.Errorf("with the activity over it gave %v", drops)
	}
}
