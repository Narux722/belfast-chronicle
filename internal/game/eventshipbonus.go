package game

// What the fleet that beats a boss adds to the event PT it gives:
//   - twice the points of a companion page, with its ship afloat (the pages of
//     companion_trust.json with event_pt; the others', companionTrustDrops):
//     "If Hestia is afloat in a fleet that defeats the Boss of a stage that grants
//     Trust, you will gain twice as much Trust" (EN notice of 2025-10-09);
//   - an event's own ships: "finishing the boss node with Algérie, Littorio, Le
//     Téméraire and L'Opiniâtre will grant additional PT" (EN notice of
//     2023-04-13). One afloat is enough, more add nothing, and the day's first
//     win, five times the PT, doesn't raise it (CN notices of 2023-04-13 and
//     2025-11-06). Which ships and how much, by boss: ship_bonus in
//     event_pt_drops.json, each with its source.
//
// The client shows neither before the battle: its table has the PT alone.

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// eventShipBonus is the PT an event's ships add, by boss, in the format of the
// PT itself (pt_drop_display).
type eventShipBonus struct {
	ShipGroups []uint32              `json:"ship_groups"`
	Drops      map[uint32][][]uint32 `json:"drops"`
}

// eventShipBonuses are the ones of server/event_pt_drops.json.
var eventShipBonuses = sync.OnceValue(func() []eventShipBonus {
	raw, err := gamedata.ServerFile(eventPTDropsFile)
	if err != nil || raw == nil {
		return nil // eventPTDropsWithoutClient tells
	}
	var file struct {
		Events []struct {
			ShipBonus *eventShipBonus `json:"ship_bonus"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("EventPT").Warn(eventPTDropsFile + ": " + err.Error())
		return nil
	}
	var bonuses []eventShipBonus
	for _, event := range file.Events {
		if event.ShipBonus != nil {
			bonuses = append(bonuses, *event.ShipBonus)
		}
	}
	return bonuses
})

// fleetEventPT is the event PT of a won battle, paid, with what the fleet adds.
func fleetEventPT(paid []*protobuf.DROPINFO, expedition uint32, boss bool, fleet companionFleet, now time.Time) []*protobuf.DROPINFO {
	if !boss {
		return paid
	}
	paid = fleetTrust(paid, fleet, now)
	for _, bonus := range eventShipBonuses() {
		entries := bonus.Drops[expedition]
		if len(entries) == 0 || !shipAfloat(fleet.stats, fleet.byID, func(group uint32) bool { return slices.Contains(bonus.ShipGroups, group) }) {
			continue
		}
		for _, entry := range entries {
			if drop := eventPTEntryDrop(entry, 1, now); drop != nil {
				paid = mergeDrop(paid, drop.GetType(), drop.GetId(), drop.GetNumber())
			}
		}
	}
	return paid
}

// fleetTrust is a copy of paid with the points of the event_pt pages open twice
// when the fleet has their ship afloat.
func fleetTrust(paid []*protobuf.DROPINFO, fleet companionFleet, now time.Time) []*protobuf.DROPINFO {
	drops := make([]*protobuf.DROPINFO, len(paid))
	for i, drop := range paid {
		drops[i] = proto.CloneOf(drop)
	}
	for _, page := range companionPages() {
		if _, open := openActivity(page.Activity, now); !open || !page.EventPT {
			continue
		}
		points := page.points(1)
		if points == nil || !fleet.doubles(page) {
			continue
		}
		for _, drop := range drops {
			if drop.GetType() == points.GetType() && drop.GetId() == points.GetId() {
				drop.Number = proto.Uint32(2 * drop.GetNumber())
			}
		}
	}
	return drops
}
