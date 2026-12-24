package game

// The event's hot spring (activity type 91, HOTSPRING), like
// 6030, a pool where ships rest.
//
// What the client fixes [client: model/vo/activityvos/springactivity.lua;
// view/activity/tongxinspringmediator.lua; controller/command/activity/
// activityoperationcommand.lua (HOTSPRING); model/vo/drop.lua (virtual_type
// 24); model/proxy/bayproxy.lua (recoverAllShipEnergy)]:
//   - data1 is the places opened on top of the first ones, data2 the
//     coins, data1_list the ship of each place (0 empty); config_data[1] is
//     [the coin's icon item, a place's cost, places that can be opened,
//     morale per tick, the first places (none when it isn't there, the resort of
//     2022)]; config_data[2] is [what opening a place gives, the server's drop],
//     a resource (the resort's: 290, the Onsen Souvenir Voucher of its shop
//     4606), or zeros;
//   - CS_11202 cmd 1 opens a place (AddSlotCount: data1 + 1, the place
//     empty, data2 - its cost; the page asks only with coins enough and
//     places left), cmd 2 sets places (kvargs1 {key place, value ship or
//     0}; the dock picker leaves out the event's lent ships);
//   - a drop of a virtual_type 24 item adds its count to the data2 of its
//     link_id activity when that is an open hot spring (Onsen Notes 59486
//     for 4981, Hot Springs Pass 65749 for 6030, Onsen Resort Coins 59370 for
//     4604);
//   - one voucher a place: the resort has nine places to open and nine things in
//     its shop, at a voucher each ("Every purchased slot also gave a voucher for
//     the Souvenir Shop" [wiki EN: Vacation Resort, Open-Air Onsen]; "Onsen
//     Souvenir Voucher will be available when the Onsen is expanded", notice of
//     2022-12-22);
//   - the ships in the pool recover config_data[1][4] more morale per tick
//     and up to the backyard's bound: the client's recovery; the server
//     keeps no morale tick of its own.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeHotSpring  = 91 // ACTIVITY_TYPE_HOTSPRING
	vitemTypeHotSpringCoin = 24
)

var (
	errHotSpringFull     = refusal{"no place left to open", resultFailed}
	errHotSpringBadPlace = refusal{"not a place of the pool, a ship of the commander's, or a ship in two places", resultFailed}
)

// hotSpringRules is config_data[1]: [icon item, a place's cost, places to
// open, morale per tick, first places]; and the resource opening one gives,
// config_data[2]'s, 0 when none.
type hotSpringRules struct {
	cost, openable, first, gives uint32
}

func hotSpringRulesOf(config activityConfig) hotSpringRules {
	var data [][]uint32
	_ = json.Unmarshal(config.ConfigData, &data)
	if len(data) == 0 || len(data[0]) < 4 {
		return hotSpringRules{}
	}
	rules := hotSpringRules{cost: data[0][1], openable: data[0][2], first: argAt(data[0], 4)}
	if len(data) > 1 {
		rules.gives = argAt(data[1], 0)
	}
	return rules
}

// hotSpringCoins are the virtual_type 24 items, by the activity they count
// for (link_id).
var hotSpringCoins = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	coins := map[uint32]uint32{}
	if err != nil {
		return coins
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeHotSpringCoin && row.LinkID != 0 {
			coins[id] = row.LinkID
		}
	}
	return coins
})

// addHotSpringCoins adds a coin drop to its open hot spring's data2, or
// keeps it as a virtual item as before when the pool isn't open.
func (tx *Tx) addHotSpringCoins(item, count uint32, now time.Time) error {
	config, open := openActivity(hotSpringCoins()[item], now)
	if !open || config.Type != activityTypeHotSpring {
		return tx.AddVirtualItem(item, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	state.Data2 += count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// hotSpringInfo is the pool as the client reads it: a place whose ship the
// commander no longer has is empty.
func hotSpringInfo(ctx context.Context, q *db.Queries, commanderID uint32, info *protobuf.ACTIVITYINFO) error {
	places := slices.Clone(info.GetData1List())
	for i, ship := range places {
		if ship == 0 {
			continue
		}
		if _, err := q.GetShip(ctx, db.GetShipParams{ID: ship, CommanderID: commanderID}); errors.Is(err, sql.ErrNoRows) {
			places[i] = 0
		} else if err != nil {
			return err
		}
	}
	info.Data1List = places
	return nil
}

// hotSpringOperation is the pool's CS_11202.
func (game *Game) hotSpringOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	var awards []*protobuf.DROPINFO
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		rules := hotSpringRulesOf(config)
		switch req.GetCmd() {
		case 1: // SpringActivity.OPERATION_UNLOCK
			if state.Data1 >= rules.openable {
				return errHotSpringFull
			}
			if state.Data2 < rules.cost {
				return ErrNotEnough
			}
			state.Data1++
			state.Data2 -= rules.cost
			if rules.gives != 0 {
				awards = configDrops([][]uint32{{dropTypeResource, rules.gives, 1}})
			}
		case 2: // SpringActivity.OPERATION_SETSHIP
			if state.Data1List, err = tx.setHotSpringShips(state, rules, req.GetKvargs1()); err != nil {
				return err
			}
		default:
			return errActivityUnhandled
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		return tx.grantDrops(awards)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil), AwardList: awards})
}

// setHotSpringShips puts each ship of places in its place (0 empties it):
// places of the pool, ships the commander has, not lent, none in two
// places once set. A ship no longer the commander's leaves its place.
func (tx *Tx) setHotSpringShips(state db.CommanderActivity, rules hotSpringRules, places []*protobuf.KVDATA) (db.IDList, error) {
	count := rules.first + state.Data1
	ships := make(db.IDList, count)
	copy(ships, state.Data1List)
	for _, place := range places {
		at, ship := place.GetKey(), place.GetValue()
		if at < 1 || at > count {
			return nil, errHotSpringBadPlace
		}
		if ship != 0 {
			if _, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: ship, CommanderID: tx.commanderID}); errors.Is(err, sql.ErrNoRows) {
				return nil, errHotSpringBadPlace
			} else if err != nil {
				return nil, err
			}
			if npcLoanOf(tx.commanderID, ship) != 0 {
				return nil, errHotSpringBadPlace
			}
		}
		ships[at-1] = ship
	}
	seen := map[uint32]bool{}
	for i, ship := range ships {
		if ship == 0 {
			continue
		}
		if seen[ship] {
			return nil, errHotSpringBadPlace
		}
		seen[ship] = true
		if _, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: ship, CommanderID: tx.commanderID}); errors.Is(err, sql.ErrNoRows) {
			ships[i] = 0
		} else if err != nil {
			return nil, err
		}
	}
	return ships, nil
}
