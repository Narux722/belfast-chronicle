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
// "$ maps <n>" in the world chat (CS_11100, gm.go) picks the n-th event with
// maps of the active rotation (in event_rotation.json's order): the other
// events' type 12 activities aren't listed in SC_11200 (their main pages go
// with them, the rest of their pages stay), so every map button leads to
// that event. "$ maps 0" lists them all again (the client then picks one).
// The choice is pushed at once (a fresh SC_11200, which ActivityProxy takes
// whole) and kept in settings (local_rotation_map_event, "<rotation>:<n>"),
// for the rotation it was made in. Nothing changes for the server: every
// event stays open (their battles, PT and tasks).

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	mapEventCmd = "maps"
	// mapEventCmdAlias is the command's earlier name, still accepted
	mapEventCmdAlias = "mapas"
	mapEventSetting  = "local_rotation_map_event"
	// activityTypeEventMaps is ACTIVITY_TYPE_ZPROJECT, an event's maps
	activityTypeEventMaps = 12
)

type mapEvent struct {
	name       string
	maps       []uint32 // its type 12 activities
	activities []uint32 // all of them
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
			events = append(events, mapEvent{name: event.Name, maps: maps, activities: event.Activities})
		}
	}
	return rotation.ID, events
}

// mapEventChoice is the event picked (1-based) for the active rotation, 0
// for none.
func mapEventChoice(ctx context.Context, queries *db.Queries) (string, []mapEvent, int, error) {
	rotation, events := rotationMapEvents()
	if rotation == "" || len(events) < 2 {
		return rotation, events, 0, nil
	}
	raw, err := queries.GetLocalSetting(ctx, mapEventSetting)
	if err != nil || raw == nil {
		return rotation, events, 0, err
	}
	saved, index, found := strings.Cut(string(raw), ":")
	n, convErr := strconv.Atoi(index)
	if !found || saved != rotation || convErr != nil || n < 1 || n > len(events) {
		return rotation, events, 0, nil
	}
	return rotation, events, n, nil
}

// filterMapEvents drops from SC_11200's activities the type 12 activities
// of the events not picked.
func filterMapEvents(ctx context.Context, queries *db.Queries, configs []activityConfig) ([]activityConfig, error) {
	if allMapEvents() { // local: local_mapeventsall.go, every event's maps at once
		return configs, nil
	}
	_, events, choice, err := mapEventChoice(ctx, queries)
	if err != nil || choice == 0 {
		return configs, err
	}
	var hidden []uint32
	for i, event := range events {
		if i+1 != choice {
			hidden = append(hidden, event.maps...)
		}
	}
	return slices.DeleteFunc(configs, func(config activityConfig) bool {
		return slices.Contains(hidden, config.ID)
	}), nil
}

// mapEventsList is the events with maps as "1 name, 2 name...", for the logs.
func mapEventsList(events []mapEvent) string {
	var parts []string
	for i, event := range events {
		parts = append(parts, fmt.Sprintf("%d %s", i+1, event.name))
	}
	return strings.Join(parts, ", ")
}

// logMapEvents notes at startup the "$ maps" choices of the active rotation.
func logMapEvents() {
	rotation, events := rotationMapEvents()
	if len(events) < 2 {
		return
	}
	if allMapEvents() { // local: local_mapeventsall.go
		logger.WithFields("MapEvents").Info(fmt.Sprintf("rotation %s has %d events with maps, all listed at once (all_map_events): each event page leads to its maps, Campaign's entrance to the main event %q (%s)", rotation, len(events), rotationMainEvent(), mapEventsList(events)))
		return
	}
	logger.WithFields("MapEvents").Info(fmt.Sprintf("rotation %s has %d events with maps; the client opens one: \"$ maps <n>\" in the world chat picks it (%s; 0: all listed)", rotation, len(events), mapEventsList(events)))
}

// mapEventCommand answers "$ maps <n>"; handled is false for any other
// command.
func (game *Game) mapEventCommand(client *connection.Client, req *protobuf.CS_11100) (handled bool, err error) {
	if req.GetCmd() != mapEventCmd && req.GetCmd() != mapEventCmdAlias {
		return false, nil
	}
	ctx := context.Background()
	rotation, events := rotationMapEvents()
	n, convErr := strconv.Atoi(strings.TrimSpace(req.GetArg1()))
	fields := logger.WithFields("MapEvents", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("arg", req.GetArg1()))
	if rotation == "" || len(events) < 2 || convErr != nil || n < 0 || n > len(events) {
		msg := fmt.Sprintf("CMD:%s Result:use $ maps <n>: %s (0 all)", mapEventCmd, mapEventsList(events))
		fields.Warn("refused: " + msg)
		return true, client.Send(&protobuf.SC_11101{Result: result(errRefused), Msg: proto.String(msg)})
	}
	if err := game.DB.SetLocalSetting(ctx, mapEventSetting, []byte(fmt.Sprintf("%s:%d", rotation, n))); err != nil {
		return true, err
	}
	commander, err := game.DB.GetCommander(ctx, client.CommanderID)
	if err != nil {
		return true, err
	}
	list, err := game.activityList(ctx, commander)
	if err != nil {
		return true, err
	}
	what := "all events with maps listed"
	if n > 0 {
		what = fmt.Sprintf("maps of %s (%v)", events[n-1].name, events[n-1].maps)
	}
	fields.Info(fmt.Sprintf("rotation %s: %s, %d activities pushed", rotation, what, len(list.GetActivityList())))
	if err := client.Send(&protobuf.SC_11101{Result: result(nil), Msg: proto.String(fmt.Sprintf("CMD:%s Result:ok %s", mapEventCmd, what))}); err != nil {
		return true, err
	}
	return true, client.Send(list)
}

// The layer comes in through the engine's extension points.
func init() {
	mapEventsExt = filterMapEvents
}
