package game

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// Event construction: the pools of ship_data_create_material past the 3
// permanent ones (type 2 rows, "Limited Build", "Campaign Pool", the
// Wishing Well), which builds can be started in while an activity_template
// row naming them runs. No capture has an event build: this is read from
// the config tables and the client (each rule with its source).
//
//   - Limited builds, activity type 1 (activityTypeBuildShip, "Build event")
//     and the new commander build, type 85 (activityTypeNewUserBuild, pool 11
//     "Campaign Pool"): config_id is the pool, config_client.id says the same
//     when there is one. The client builds in it with CS_11202 cmd 1 on the
//     activity (activitybuild.go) [cliente: BuildShipMediator ACT_ON_BUILD,
//     ActivityOperationCommand]; CS_12002 is the permanent pools' build: the
//     9.3.397 client never names a limited pool in it (a pool of an activity
//     builds with ACT_ON_BUILD) [cliente: view/ship/buildship/
//     buildshippoolspage.lua], so taking the running activity of the pool
//     there, as upstream did, can't be reached from it. Its costs, build points
//     (exchange_count) and work list (SC_12024, BUILDINFO.build_id the pool)
//     are the permanent pools' own.
//   - What the pool's help window shows is config_client.rate_tip, else the
//     pool's own rate_tip (which only has the ships of the pool's latest
//     banner: the old activities whose config_client is empty show those).
//     The draws follow that text: its rarity rates, and its ship lines
//     (rate-up and limited ships, "<color=#ffde38>Bennington</color>: 2.0%
//     (up!)") as featured ships drawn at their own rate, which is a part of
//     their rarity's (SR 7% holding Bennington 2% + Vicksburg 2% + Collett
//     0.5%). The ships are named in the region's language, so they are
//     looked up by ship_data_statistics name (buildShipNames). A Capsule
//     Rerun's build (1000007...) also lists them in config_data as
//     [template, rate in 1/10000], read first (a UR's 10000 being its
//     rarity's whole rate).
//   - Besides its featured ships, a limited pool yields every ship of the
//     three permanent pools but their Ultra Rares (none of the limited
//     pools' rate_tip has a UR rate without a limited UR, and those with one
//     give it all to that UR), or only the Light pool's for a pool with the
//     Light pool's icon (pool 9, "Limited Build – Light", at the Light
//     pool's costs and rates). Sin fuente exacta: the wiki EN (Building §
//     Limited, débil) says "based on one of the 3 pools above" without
//     which; kept as it was.
//   - A rate-up in a permanent pool, type 26 (activityTypeBuildRateUp,
//     config_client.id 1-3, config_data a server drop table belfast doesn't
//     have): while it runs the pool's draws have its rate_tip's ships as
//     featured ships. The pool keeps its own rarity rates (several of those
//     rate_tips are from before the pools had URs), its rate_tip without
//     ships changes nothing: what the game shows (the rate_tip, medio).
//   - Build tickets, type 80 (activityTypeBuildFree): config_data are the
//     pools they pay for, config_client the ticket (an
//     item_virtual_data_statistics row of virtual_type 22, whose link_id is
//     the activity). CS_12002 costtype 1 pays one ticket per build instead
//     of the gold and Wisdom Cubes. The tickets are the activity's data1,
//     which a virtual_type 22 drop adds to and the client spends from
//     [cliente: model/vo/drop.lua, virtual_type 22]; a ticket build gives
//     the pool's build points as a paid one (sin fuente; kept as it was).
//
// Running is decided by openActivity (the activity_template window), then
// by the activities the commander runs at their own time
// (commanderActivities: a Capsule Rerun's, the new commander ones), which
// SC_11200 lists alike. When several activities of a pool run, the highest
// id is taken.
//
// Not done: the limited UR and new commander exchanges
// (ship_data_create_exchange rows keyed by activity id: 200 builds for the
// UR up to 4 times, 40 builds for Enterprise), whose build count and
// packet aren't known; the Wishing Well (type 55, config_data [1, 2, 3],
// pools 6-8), whose rate-up picks belfast doesn't know how the client
// sends: its pools are never built in.

// activity_template types that name a construction pool
const (
	activityTypeBuildShip    = 1  // limited build: config_id is its pool
	activityTypeBuildRateUp  = 26 // rate-up in a permanent pool: config_client.id
	activityTypeBuildFree    = 80 // build tickets: config_data are its pools
	activityTypeNewUserBuild = 85 // new commander build: config_id is its pool
)

// costtype of CS_12002
const (
	buildCostMaterials = 0 // use_gold and number_1 use_item
	buildCostTicket    = 1 // a build ticket (activityTypeBuildFree)
)

// vitemTypeBuildTicket is the item_virtual_data_statistics virtual_type of
// the build tickets.
const vitemTypeBuildTicket = 22

// shipIconLight is ship_data_create_material ship_icon of the Light pool.
const shipIconLight = `"2"`

// buildActivityConfig is an activity_template row as the build activities
// read it: config_client is "" or an object for types 1, 26 and 85, the
// ticket ([item] or {"1": item}) for type 80.
type buildActivityConfig struct {
	Type         uint32          `json:"type"`
	ConfigID     uint32          `json:"config_id"`
	ConfigData   json.RawMessage `json:"config_data"`
	ConfigClient json.RawMessage `json:"config_client"`
}

// item_virtual_data_statistics row, the fields of the build tickets
type buildVitemConfig struct {
	VirtualType uint32 `json:"virtual_type"`
	LinkID      uint32 `json:"link_id"`
}

// buildBanner is a pool as a build activity runs it.
type buildBanner struct {
	activity uint32
	pool     buildPool
}

var (
	// buildBanners are the build activities' pools by
	// ship_data_create_material id, the highest activity id first: the
	// limited ones (types 1 and 85) and the permanent pools' rate-ups (26)
	buildBanners map[uint32][]buildBanner
	// freeBuilds are the build ticket activities (type 80) of each pool,
	// the highest id first
	freeBuilds map[uint32][]uint32
	// buildTickets are the build ticket virtual items, by the activity
	// whose data1 counts them
	buildTickets map[uint32]uint32
)

// runningBuildActivity is the first of ids running for the commander at
// now: at its activity_template time (openActivity), else at the
// commander's own (commanderActivities); 0 when none runs.
func runningBuildActivity(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32, now time.Time) (uint32, error) {
	for _, id := range ids {
		if _, open := openActivity(id, now); open {
			return id, nil
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	own, err := commanderActivities(ctx, queries, commanderID, now)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, running := own[id]; running {
			return id, nil
		}
	}
	return 0, nil
}

// buildPoolAt is the pool CS_12002 id builds in for the commander at now:
// the running build activity's banner of that pool, else the permanent pool
// (no event pool builds without its activity).
func buildPoolAt(ctx context.Context, queries *db.Queries, commanderID, id uint32, now time.Time) (buildPool, bool, error) {
	banners := buildBanners[id]
	ids := make([]uint32, len(banners))
	for i, banner := range banners {
		ids[i] = banner.activity
	}
	running, err := runningBuildActivity(ctx, queries, commanderID, ids, now)
	if err != nil {
		return buildPool{}, false, err
	}
	for _, banner := range banners {
		if banner.activity == running && running != 0 {
			return banner.pool, true, nil
		}
	}
	pool, ok := buildPools[id]
	return pool, ok, nil
}

// spendBuildTickets pays count builds in pool id with build tickets: the
// data1 of the running ticket activity of the pool [cliente:
// model/vo/drop.lua, virtual_type 22].
func (tx *Tx) spendBuildTickets(id, count uint32, now time.Time) error {
	running, err := runningBuildActivity(tx.ctx, tx.Queries, tx.commanderID, freeBuilds[id], now)
	if err != nil {
		return err
	}
	config, ok := activityConfigs[running]
	if running == 0 || !ok {
		return errRefused
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if state.Data1 < count {
		return errRefused
	}
	state.Data1 -= count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}
