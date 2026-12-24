//go:build !core

package game

// Deleted events (layer, gamedata/local_deletedevents.go, 2026-12-02): the
// rows of the runs client 9.3.397 deleted, recovered from AzurLaneData's EN
// history (data/EN/server/deleted_events.json).

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

// TestLocal_EventsDeleted_RotationOpens: with deleted_events.json on,
// activity 4482 (the main page of 2022-08-11, deleted from the client) exists
// with its tasks (17834) and Violet Tempest's chapters (1460001), and a
// rotation that names it opens it like the client's. Its official window
// ended in 2022: without the rotation it stays closed.
func TestLocal_EventsDeleted_RotationOpens(t *testing.T) {
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rotation map[string]any
	if err := json.Unmarshal(raw, &rotation); err != nil {
		t.Fatal(err)
	}
	list, _ := rotation["rotations"].([]any)
	rotation["rotations"] = append(list, map[string]any{
		"id":   "zz-deleted",
		"name": "test of deleted events",
		"events": []any{map[string]any{
			"name":       "Rows of 2022-08-11",
			"activities": []any{4482, 4483, 4484},
		}},
	})
	rotation["active"] = "zz-deleted"
	rotation["activated_at"] = todayOfTheServer()
	fresh, err := json.Marshal(rotation)
	if err != nil {
		t.Fatal(err)
	}
	if !inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))}) {
		return
	}
	if _, open := openActivity(4482, time.Now()); !open {
		t.Fatal("4482 is not open with the rotation that names it")
	}
	if _, ok := taskConfigs[17834]; !ok {
		t.Error("task 17834 of the deleted activity 4482 is missing")
	}
	if _, ok := chapterTemplates[1460001]; !ok {
		t.Error("chapter 1460001 (Violet Tempest) is missing")
	}
}

// TestLocal_EventsDeleted_Off: with "enabled": false the tables stay as the
// client's (activity 4482 does not exist).
func TestLocal_EventsDeleted_Off(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"deleted_events.json": text(`{"enabled": false, "tables": {"activity_template": {"4482": {"id": 4482}}}}`)}) {
		return
	}
	if _, ok := activityConfigs[4482]; ok {
		t.Error("with enabled false activity 4482 must not exist")
	}
	if _, ok := taskConfigs[17834]; ok {
		t.Error("with enabled false task 17834 must not exist")
	}
}

// TestLocal_EventsDeleted_SkirmishFleets: the four fights of Approaching Storm's
// skirmish are the only stages of the tables that lend their fleet: Enterprise,
// and two or three light cruisers ahead.
func TestLocal_EventsDeleted_SkirmishFleets(t *testing.T) {
	lent := map[uint32][]uint32{}
	for id, template := range chapterTemplates {
		for _, ship := range template.squad {
			lent[id] = append(lent[id], ship.ID)
		}
	}
	want := map[uint32][]uint32{
		1250031: {900184, 900185, 900186}, 1250032: {900184, 900185, 900186},
		1250033: {900184, 900186, 900187, 900188}, 1250034: {900184, 900185, 900187, 900188},
	}
	if !reflect.DeepEqual(lent, want) {
		t.Errorf("the stages that lend a fleet: %v, not %v", lent, want)
	}
}
