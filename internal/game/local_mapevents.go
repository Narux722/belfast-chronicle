//go:build !core

package game

// The event whose maps the client opens (local, 2026-11-29).
// With a rotation of several events with
// maps (activity type 12, ACTIVITY_TYPE_ZPROJECT), the client reaches one
// event's maps only: Campaign's event entrance (ActivityProxy
// getEnterReadyActivity), the event pages' fight button (BATTLE_OPERA:
// ChapterProxy getMapsByActivities takes the first type 12 activity by its
// config_client order) and the main screen buttons (activity_link_button,
// the client's own table, tied to its own events) all lead to one of them.
// Only the server decides which type 12 activities the client has.
//
// "$ mapas <n>" in the world chat (CS_11100, gm.go) picks the n-th event with
// maps of the active rotation (in event_rotation.json's order): the other
// events' type 12 activities aren't listed in SC_11200 (their main pages go
// with them, the rest of their pages stay), so every map button leads to
// that event. "$ mapas 0" lists them all again (the client then picks one).
// The choice is pushed at once (a fresh SC_11200, which ActivityProxy takes
// whole) and kept in settings (local_rotation_map_event, "<rotation>:<n>"),
// for the rotation it was made in. Nothing changes for the server: every
// event stays open (their battles, PT and tasks).

import (
	"fmt"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const (
	mapEventCmd     = "mapas"
	mapEventSetting = "local_rotation_map_event"
	// activityTypeEventMaps is ACTIVITY_TYPE_ZPROJECT, an event's maps
	activityTypeEventMaps = 12
)

type mapEvent struct {
	name string
	maps []uint32 // its type 12 activities
}

// rotationMapEvents are the active rotation's id and its events with maps,
// in order; "" without an active rotation.
func rotationMapEvents() (string, []mapEvent) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return "", nil
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return "", nil
	}
	var events []mapEvent
	for _, event := range rotation.Events {
		var maps []uint32
		for _, id := range event.Activities {
			if activityConfigs[id].Type == activityTypeEventMaps {
				maps = append(maps, id)
			}
		}
		if len(maps) > 0 {
			events = append(events, mapEvent{name: event.Name, maps: maps})
		}
	}
	return rotation.ID, events
}

// mapEventsList is the events with maps as "1 name, 2 name...", for the logs.
func mapEventsList(events []mapEvent) string {
	var parts []string
	for i, event := range events {
		parts = append(parts, fmt.Sprintf("%d %s", i+1, event.name))
	}
	return strings.Join(parts, ", ")
}

// logMapEvents notes at startup the "$ mapas" choices of the active rotation.
func logMapEvents() {
	rotation, events := rotationMapEvents()
	if len(events) < 2 {
		return
	}
	if allMapEvents() { // local: local_mapeventsall.go
		logger.WithFields("MapEvents").Info(fmt.Sprintf("rotation %s has %d events with maps, all listed at once (all_map_events): each event page leads to its maps, Campaign's entrance to the main event %q (%s)", rotation, len(events), rotationMainEvent(), mapEventsList(events)))
		return
	}
	logger.WithFields("MapEvents").Info(fmt.Sprintf("rotation %s has %d events with maps; the client opens one: \"$ mapas <n>\" in the world chat picks it (%s; 0: all listed)", rotation, len(events), mapEventsList(events)))
}

