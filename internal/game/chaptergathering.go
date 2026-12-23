package game

// The gathering sites of The Alchemist and the Archipelago of Secrets, TH1 to
// TH5: where the materials of its synthesis come from (atelier.go).
//
// As the boss of one of these maps comes out a site appears, and the fleet
// that moves onto it takes its materials [the official notes, CN 2022-11-24:
// "as the BOSS appears the gathering site does too, move onto it to collect";
// "the rare materials need the matching tool, made in the Atelier, and the
// tool also raises what the common ones give"; W EN: "Material gathering
// points spawn alongside the boss"]. The automatic search goes for it before
// the boss (box_auto_pick).
//
// The events of each map (chapterevents.go) are a status, the one the client
// names after the tool (50 to 54: Silent Sickle, Golden Axe...), and two
// sites, each on a cell of its own: one appears [W CN, on each map's page: one
// cell, "after 6 battles"]. What there is at it are the materials of the
// stage's awards, one of each rank: 2 to 4 of the first, 1 to 3 of the second
// and 1 of the third, with the tool [W EN, W CN: the same amounts].
//
// Inferred: that the second site is the one of a commander with the tool (the
// wiki's cells are the first's on two maps and the second's on three), and
// how the amounts split between having it or not.

import (
	"context"
	"math/rand/v2"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The moments of map_events.json that are these maps'.
const (
	springTool = "tool" // as the map opens for a commander with that tool
	springSite = "site" // as the boss comes out: the first without the tool, the last with it
)

// eventBox is a box a "box" effect puts on the map.
type eventBox struct {
	id uint32
	at [2]uint32
}

// giveTools gives a sortie the status of the tool its map asks for, if the
// commander has made it.
func (session *chapterSession) giveTools(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	var asks []*stageEvent
	for _, event := range session.template.events {
		if event.spring.when == springTool {
			asks = append(asks, event)
		}
	}
	if len(asks) == 0 {
		return nil
	}
	items, err := queries.ListAtelierItems(ctx, commanderID)
	if err != nil {
		return err
	}
	for _, event := range asks {
		if slices.ContainsFunc(items, func(item db.ListAtelierItemsRow) bool { return item.ItemID == event.spring.tool && item.Count > 0 }) {
			session.springEvent(event)
		}
	}
	return nil
}

// hasTool is whether the sortie has the tool of its map.
func (session *chapterSession) hasTool() bool {
	return slices.ContainsFunc(session.template.events, func(event *stageEvent) bool {
		return event.spring.when == springTool && session.sprung(event)
	})
}

// openSite puts the map's gathering site on it, once.
func (session *chapterSession) openSite() {
	var sites []*stageEvent
	for _, event := range session.template.events {
		if event.spring.when != springSite {
			continue
		}
		if session.sprung(event) {
			return
		}
		sites = append(sites, event)
	}
	if len(sites) == 0 {
		return
	}
	if session.hasTool() {
		session.springEvent(sites[len(sites)-1])
	} else {
		session.springEvent(sites[0])
	}
}

// gatheringDrops are the materials of a gathering site, nil for another box.
func (session *chapterSession) gatheringDrops(box uint32) []*protobuf.DROPINFO {
	if !slices.ContainsFunc(session.template.events, func(event *stageEvent) bool {
		return event.spring.when == springSite && slices.ContainsFunc(event.boxes, func(other eventBox) bool { return other.id == box })
	}) {
		return nil
	}
	least := []uint32{2, 1, 0}
	if session.hasTool() {
		least = []uint32{3, 2, 1}
	}
	var drops []*protobuf.DROPINFO
	for rank, material := range session.template.materials {
		if rank >= len(least) || least[rank] == 0 {
			break
		}
		count := least[rank]
		if rank < 2 {
			count += rand.Uint32N(2)
		}
		drops = append(drops, dropInfo(dropTypeRyza, material, count))
	}
	return drops
}
