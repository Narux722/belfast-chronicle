//go:build !core

package game

// The "to the event's maps" and "to the event shop" buttons (layer,
// local_mapeventsall.go clientEventLinks, 2026-12-04).

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_LinksOfEvent_R05: with r05 active and all the maps at once, each
// activity of an event carries in local_event its event's maps and shop: the
// shop by its pages' PT (Heart-Linking Harmony, 5317 with 5308's PT 407,
// even if its group has other pages), the only one of the group (Rising of
// the Ship Heroes, 5245) and map 0 in an event without maps (Spring Festive
// Fiasco: its PT pages are earned in the campaign).
func TestLocal_LinksOfEvent_R05(t *testing.T) {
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
	rotation["active"] = "r05"
	rotation["activated_at"] = todayOfTheServer()
	rotation["all_map_events"] = true
	delete(rotation, "resumed_at")
	fresh, err := json.Marshal(rotation)
	if err != nil {
		t.Fatal(err)
	}
	if !inProcessApart(t, map[string]*string{"event_rotation.json": text(string(fresh))}) {
		return
	}
	rows := ClientDerived(time.Now())["activity_template"]
	for activity, wants := range map[string]map[string]uint32{
		"5308":  {"map": 5301, "shop": 5317, "build": 5307}, // IdolV3PtPage
		"5310":  {"map": 5301, "shop": 5317},   // Heart-Linking Harmony's plaza
		"5247":  {"map": 0, "shop": 5245},      // MonopolyPtPage (Rising of the Ship Heroes)
		"5185":  {"map": 0, "shop": 0},         // Spring Blossoms in the Sky
		"50321": {"map": 50326, "shop": 50330}, // Light-Chasing's avatar frame
		"50463": {"map": 50461, "shop": 50464, "build": 50467}, // Snowrealm's PT page
	} {
		got, ok := rows[activity]["local_event"].(map[string]uint32)
		if !ok {
			t.Errorf("%s: without local_event (%v)", activity, rows[activity])
			continue
		}
		if got["map"] != wants["map"] || got["shop"] != wants["shop"] || wants["build"] != 0 && got["build"] != wants["build"] {
			t.Errorf("%s: local_event %v, expected %v", activity, got, wants)
		}
	}
	// the shop tabs without a title of their own take their event's name, not
	// the label of a group without one
	for shop, want := range map[string]any{"5317": "Heart-Linking Harmony", "50464": "Snowrealm Peregrination", "5245": nil} {
		if got := rows[shop]["local_shop_title"]; got != want {
			t.Errorf("shop %s: tab title %v, expected %v", shop, got, want)
		}
	}
}
