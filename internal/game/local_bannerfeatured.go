//go:build !core

package game

// A limited banner without a rate_tip of its own (local, 2026-11-29).
// buildevents.go draws a limited pool's
// featured ships from the banner's config_client.rate_tip, else from the
// pool's own (ship_data_create_material), which names the ships of the
// pool's latest banner only: r10's Snowrealm banner (50467, pool 10, no
// rate_tip) drew Azuchi, I-14, Victorious META and Hasty, another event's.
// The client shows that same text in the help window (BuildShipHelpWindow:
// config_client's rate_tip, else the pool's): its own table, nothing the
// server can change.
//
// Here such a banner keeps the pool's rarity rates and features its own
// limited UR instead (ship_data_create_exchange keyed by the banner's
// activity: the UR its 200-build exchange gives, Sovetsky Soyuz for 50467)
// at the pool's whole UR rate; its other new ships aren't in any table. A
// banner whose pool rate_tip names its UR (the pool's latest, its own text)
// or that has no limited UR is left as it was.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// bannerURs are ship_data_create_exchange's limited URs by banner activity.
var bannerURs = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		Ships []uint32 `json:"exchange_ship_id"`
	}]("ship_data_create_exchange")
	urs := map[uint32]uint32{}
	if err != nil {
		return urs
	}
	for id, row := range rows {
		if len(row.Ships) > 0 {
			urs[id] = row.Ships[0]
		}
	}
	return urs
})

// ownBannerFeatured is the featured list (config_data's [[template, rate in
// 1/10000]] form featuredShips reads) for a banner drawing from its pool's
// rate_tip: its limited UR at the pool's UR rate. ok false: leave it as it
// is. named is the template a rate_tip line names (rateTipTemplate).
func ownBannerFeatured(activity uint32, tipRates map[uint32]float64, lines []rateTipShip, named func(rateTipShip) (uint32, bool)) (json.RawMessage, bool) {
	if _, running := activeRotation(); !running {
		return nil, false // the client's own calendar: as the engine has it
	}
	ur, ok := bannerURs()[activity]
	if !ok {
		return nil, false
	}
	if _, known := shipTemplates[ur]; !known {
		return nil, false
	}
	rate := tipRates[shipRarityUR]
	if rate <= 0 {
		return nil, false
	}
	if slices.ContainsFunc(lines, func(line rateTipShip) bool {
		template, ok := named(line)
		return ok && shipGroup(template) == shipGroup(ur)
	}) {
		return nil, false
	}
	bannerOwnFeatured.Lock()
	bannerOwnFeatured.activities[activity] = true
	bannerOwnFeatured.Unlock()
	return json.RawMessage(fmt.Sprintf("[[%d, %d]]", ur, uint32(rate*100+0.5))), true
}

// bannerOwnFeatured are the banners featuring their own UR: the game is told
// their rate_tip even with the construction rates as the game's (clientRows),
// since the featured ship is the server's.
var bannerOwnFeatured = struct {
	sync.Mutex
	activities map[uint32]bool
}{activities: map[uint32]bool{}}

// featuresOwnUR tells whether banner activity features its own UR.
func featuresOwnUR(activity uint32) bool {
	bannerOwnFeatured.Lock()
	defer bannerOwnFeatured.Unlock()
	return bannerOwnFeatured.activities[activity]
}

// The layer comes in through the engine's extension points.
func init() {
	bannerFeaturedExt = ownBannerFeatured
}
