package game

// The construction Wishing Well (activity type 55, BUILDSHIP_PRAY):
// r02's 30409, r12's 50618, r13's 30909.
//
// What the client fixes [cliente: controller/command/praypool/
// praypoolbuildcommand.lua; view/praypool/praypoolmediator.lua,
// praypoolselectshipview.lua; controller/command/activity/
// activityoperationcommand.lua (BUILDSHIP_PRAY handled as BUILDSHIP_1);
// activity_ship_create; ship_data_create_material 6-8; gametip
// pray_build_help]:
//   - CS_11202 cmd 1: arg1 a pool (activity_ship_create id: 1 Light, 2
//     Heavy, 3 Special), arg2 and arg3 two ships of its pickup_list, at
//     most one Ultra Rare (pray_build_UR_warning); the choice is kept in
//     data1 (the pool) and data1_list (the ships) and can't change until the
//     event ends (help 9);
//   - CS_11202 cmd 2: arg1 builds in the chosen pool's create_id (6 Special,
//     7 Light, 8 Heavy), arg2 0; the client takes the gold and cubes itself
//     and adds SC_11203.build to its queue (the buildId it checks costs with
//     isn't sent: the pool comes from data1);
//   - the pool is the permanent one's (rates and ships, help 2, 5, 6) with
//     the two chosen ships at ratio_display of their rarity (help 7: UR 1.2%,
//     SR 2%, Elite/Rare/Common 2.5%), taken out of their rarity's rate;
//     with an Ultra Rare chosen no other Ultra Rare comes out (help 4); the
//     builds count for the standard UR exchange like the permanent pools'
//     (help 11, exchange_count of 6-8).
// The page shows only for activity_const.ACTIVITY_PRAY_POOL, 51151 in
// 9.3.397, which isn't in activity_template: the client-tables layer points
// it at the rotation's type 55 (`client-tables`).

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeBuildPray = 55 // ACTIVITY_TYPE_BUILDSHIP_PRAY

var (
	errPrayChosen    = refusal{"the Wishing Well's ships are chosen already", resultFailed}
	errPrayBadChoice = refusal{"not a pool, two ships of its list, at most one Ultra Rare", resultFailed}
	errPrayNotChosen = refusal{"no Wishing Well chosen yet", resultFailed}
)

// activity_ship_create row
type prayPoolConfig struct {
	CreateID     uint32   `json:"create_id"`
	PickupNum    uint32   `json:"pickup_num"`
	PickupList   []uint32 `json:"pickup_list"`
	RatioDisplay []uint32 `json:"ratio_display"` // by rarity, Common first
}

var prayPools = sync.OnceValue(func() map[uint32]prayPoolConfig {
	rows, err := gamedata.Table[prayPoolConfig]("activity_ship_create")
	if err != nil {
		return map[uint32]prayPoolConfig{}
	}
	return rows
})

// prayMaterials are ship_data_create_material's rows (the Wishing Well's
// 6-8 aren't permanent pools, buildPools doesn't hold them).
var prayMaterials = sync.OnceValue(func() map[uint32]buildPool {
	rows, err := gamedata.Table[buildPool]("ship_data_create_material")
	if err != nil {
		return map[uint32]buildPool{}
	}
	return rows
})

// prayChoiceValid is praypoolselectshipview.lua's check: pickup_num
// different ships of the pool's pickup_list, at most one Ultra Rare.
func prayChoiceValid(pool prayPoolConfig, ships []uint32) bool {
	if len(ships) != int(pool.PickupNum) || len(ships) == 0 {
		return false
	}
	ur := 0
	for i, ship := range ships {
		if !slices.Contains(pool.PickupList, ship) || slices.Contains(ships[:i], ship) {
			return false
		}
		if shipTemplates[ship].Rarity == shipRarityUR {
			ur++
		}
	}
	return ur <= 1
}

// prayBuildPool is the chosen Wishing Well's pool: the permanent pool its
// create_id looks like (ship_icon), with the chosen ships featured at
// ratio_display and, with an Ultra Rare chosen, no other Ultra Rare.
func prayBuildPool(pool prayPoolConfig, ships []uint32) (buildPool, bool) {
	material, ok := prayMaterials()[pool.CreateID]
	if !ok {
		return buildPool{}, false
	}
	permanent, ok := buildPools[uint32(luaNumber(material.ShipIcon))] // ship_icon "1".."3"
	if !ok {
		return buildPool{}, false
	}
	candidates := map[uint32][]uint32{}
	for rarity, list := range permanent.candidates {
		candidates[rarity] = slices.Clone(list)
	}
	for _, ships := range permanent.featured {
		for _, ship := range ships {
			rarity := shipTemplates[ship.template].Rarity
			candidates[rarity] = append(candidates[rarity], ship.template)
		}
	}
	var featured []featuredShip
	for _, ship := range ships {
		rarity := shipTemplates[ship].Rarity
		if rarity < shipRarityGray || int(rarity-shipRarityGray) >= len(pool.RatioDisplay) {
			return buildPool{}, false
		}
		featured = append(featured, featuredShip{template: ship, rate: float64(pool.RatioDisplay[rarity-shipRarityGray]) / 100})
		if rarity == shipRarityUR {
			delete(candidates, shipRarityUR)
		}
	}
	tipRates, _ := readRateTip(material.RateTip)
	return newBuildPool(material, tipRates, candidates, featured), true
}

// prayOperation is the Wishing Well's CS_11202: cmd 1 chooses, cmd 2 builds.
func (game *Game) prayOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	clock := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := error(errActivityUnhandled)
	switch req.GetCmd() {
	case 1:
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.choosePray(config, req.GetArg1(), []uint32{req.GetArg2(), req.GetArg3()})
		})
	case 2:
		var started []db.Build
		err = game.tx(ctx, client, func(tx *Tx) (err error) {
			started, err = tx.prayBuild(config, req.GetArg1(), clock)
			return err
		})
		for _, build := range started {
			reply.Build = append(reply.Build, buildInfo(build))
		}
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// choosePray keeps the Wishing Well's pool and ships, once.
func (tx *Tx) choosePray(config activityConfig, poolID uint32, ships []uint32) error {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if _, chosen := prayPools()[state.Data1]; chosen {
		return errPrayChosen
	}
	pool, ok := prayPools()[poolID]
	if !ok || !prayChoiceValid(pool, ships) {
		return errPrayBadChoice
	}
	state.Data1, state.Data1List = poolID, ships
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// prayBuild starts count builds in the chosen Wishing Well, paid with gold
// and cubes; data1 stays the pool (the client adds count to its own copy).
func (tx *Tx) prayBuild(config activityConfig, count uint32, clock time.Time) ([]db.Build, error) {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	pool, chosen := prayPools()[state.Data1]
	if !chosen {
		return nil, errPrayNotChosen
	}
	build, ok := prayBuildPool(pool, state.Data1List)
	if !ok {
		return nil, errPrayNotChosen
	}
	return tx.startBuilds(pool.CreateID, build, count, buildCostMaterials, clock)
}
