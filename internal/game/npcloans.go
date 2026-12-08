package game

// The event's lent ship (activity type 15, NPC_COLLECTION):
// r08's Musashi-chan (50832) and r12's Shizuku (6027).
//
// What the client fixes [cliente: view/newmain/sequence/
// mainrequestnpcshipsequence.lua; controller/command/activity/
// fetchnpcshipactivitycommand.lua; model/vo/ship.lua activityNpc,
// isActivityNpc, unlockActivityNpc; model/proxy/bayproxy.lua
// activityNPCShipIds, updateShip, getActivityNPCShipByActId;
// model/proxy/activityproxy.lua, NPC_COLLECTION ended; model/vo/drop.lua
// TransCase virtual_type 17, AddItemCase DROP_TYPE_OPERATION]:
//   - on the main screen, for each open type 15 activity with data1 0, the
//     client sends CS_11202 cmd 1 arg1 0; on result 0 it sets data1 1 and
//     data2 the ship whose activity_npc is the activity, and shows
//     award_list;
//   - the lent ship is the activity's config_id, with SHIPINFO.activity_npc
//     the activity in every SHIPINFO of it: one without it takes it off the
//     lent ships (updateShip). Lent, it can't go on commissions, to the
//     guild nor into the collection: addShip and updateShip skip
//     CollectionProxy.flushCollection for it, so its group is neither
//     recorded nor raised in the archives here (shipGroupBest), and what is
//     counted from them (the medals, the Fleet Technology points) leaves it
//     out;
//   - a virtual_type 17 item linked to the activity (65751 for 6027, 66022
//     for 50832): before the loan the client shows it as the ship; with the
//     ship lent, as DROP_TYPE_OPERATION 3 with data2, which unlocks it
//     (unlockActivityNpc(0)) and flushes it into the collection: the ship
//     becomes the commander's own;
//   - when the activity ends with data2 still lent, the client forces a
//     re-login: the server takes the ship away (strong hint).
// A ship drop of the same ship ([4, config_id]: r12's mission 23853, r08's
// PT page) is a second, ordinary copy here; turning the loan into the
// commander's own instead is a choice left to a layer.
//
// Kept: the activity's data1/data2 as the client sets them, and key-value
// list npcLoanList (item the ship, value 1 while lent). npcLoans keeps the
// lent ships in memory for shipInfo and the archives, loaded at login
// (rememberNpcLoans before the archives are raised, syncNpcLoans after) and
// before an edit, and kept as loans start and end.

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeNpcCollection = 15         // ACTIVITY_TYPE_NPC_COLLECTION
	npcLoanList               = 0xB0FF0015 // an activity's lent ship (key-value list, not sent)
	vitemTypeNpcGift          = 17         // item_virtual_data_statistics: the lent ship given for good
)

var errNpcLent = refusal{"the activity's ship is lent already", resultFailed}

// npcLoans are the lent ships: [commander, ship] -> activity.
var npcLoans sync.Map

// npcLoanOf is the activity a ship is lent by, 0 when it isn't lent.
func npcLoanOf(commanderID, shipID uint32) uint32 {
	if activity, ok := npcLoans.Load([2]uint32{commanderID, shipID}); ok {
		return activity.(uint32)
	}
	return 0
}

// npcGiftItems are the virtual_type 17 items: item -> its activity.
var npcGiftItems = sync.OnceValue(func() map[uint32]uint32 {
	items := map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeNpcGift && row.LinkID != 0 {
			items[id] = row.LinkID
		}
	}
	return items
})

// npcCollectionOperation is FetchNpcShipActivityCommand's CS_11202: the
// activity's ship, lent.
func (game *Game) npcCollectionOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := error(errActivityUnhandled)
	if req.GetCmd() == 1 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			drops, err := tx.lendNpcShip(config)
			reply.AwardList = drops
			return err
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// lendNpcShip lends the activity's ship once (data1 0).
func (tx *Tx) lendNpcShip(config activityConfig) ([]*protobuf.DROPINFO, error) {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	if state.Data1 > 0 {
		return nil, errNpcLent
	}
	// lent from the start: marked in npcLoans, and out of the archives
	ship, err := tx.addShip(config.ConfigID, config.ID)
	if err != nil {
		return nil, err
	}
	lent := false
	defer func() {
		if !lent { // the loan fails: no ship of that id is lent
			npcLoans.Delete([2]uint32{tx.commanderID, ship.GetId()})
		}
	}()
	tx.newShips = append(tx.newShips, ship)
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, npcLoanList, ship.GetId(), 1); err != nil {
		return nil, err
	}
	state.Data1, state.Data2 = 1, ship.GetId()
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	lent = true
	return configDrops([][]uint32{{dropTypeShip, config.ConfigID, 1}}), nil
}

// rememberNpcLoans puts the commander's lent ships in npcLoans from what is
// kept, for what works on the ships of a commander who may not have logged
// in since the server started (the archives raised from every ship, an
// edit). syncNpcLoans, at login, is what takes the ships of ended events
// away.
func rememberNpcLoans(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	lists, err := activityKeyValues(ctx, queries, commanderID)
	if err != nil {
		return err
	}
	for activity, keyed := range lists {
		for _, entry := range keyed[npcLoanList] {
			if entry.GetValue() == 1 {
				npcLoans.Store([2]uint32{commanderID, entry.GetKey()}, activity)
			}
		}
	}
	return nil
}

// npcLoan is the ship an activity lends the commander now, 0 when none.
func (tx *Tx) npcLoan(activity uint32) (uint32, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return 0, err
	}
	for _, entry := range lists[activity][npcLoanList] {
		if entry.GetValue() == 1 {
			return entry.GetKey(), nil
		}
	}
	return 0, nil
}

// npcLoanOfShip is the activity and ship lending the commander a ship of
// that template now, 0s when none.
func (tx *Tx) npcLoanOfShip(templateID uint32) (uint32, uint32, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return 0, 0, err
	}
	for activity, keyed := range lists {
		if activityConfigs[activity].ConfigID != templateID {
			continue
		}
		for _, entry := range keyed[npcLoanList] {
			if entry.GetValue() == 1 {
				return activity, entry.GetKey(), nil
			}
		}
	}
	return 0, 0, nil
}

// endNpcLoan makes a lent ship the commander's own (the client unlocks it
// itself: DROP_TYPE_OPERATION, or the SC_12010 the caller pushes). Its group
// enters the archives then, with what the ship reached while lent, as the
// client's flushCollection right after the unlock does: a new entry pushes
// the archive count medal's SC_17002, as a new ship's does (AddShip).
func (tx *Tx) endNpcLoan(activity, shipID uint32) error {
	npcLoans.Delete([2]uint32{tx.commanderID, shipID})
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, activity, npcLoanList, shipID, 0); err != nil {
		return err
	}
	ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: shipID, CommanderID: tx.commanderID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	push, err := recordShipGroup(tx.ctx, tx.Queries, ship)
	if err != nil {
		return err
	}
	if push != nil {
		tx.push(push)
		tx.techPointsChanged()
		return nil
	}
	raised, err := raiseShipGroup(tx.ctx, tx.Queries, ship)
	if raised {
		tx.techPointsChanged()
	}
	return err
}

// grantNpcGift is a virtual_type 17 item: the lent ship becomes the
// commander's own, or, before any loan, the ship itself.
func (tx *Tx) grantNpcGift(activity uint32) error {
	shipID, err := tx.npcLoan(activity)
	if err != nil || shipID != 0 {
		if err == nil {
			err = tx.endNpcLoan(activity, shipID)
		}
		return err
	}
	config, ok := activityConfigs[activity]
	if !ok {
		return nil
	}
	ship, err := tx.AddShip(config.ConfigID)
	if err != nil {
		return err
	}
	tx.newShips = append(tx.newShips, ship)
	return nil
}

// syncNpcLoans runs at login: the loans of running activities go to
// npcLoans, the ships of ended ones are taken away (from the fleets too).
func (game *Game) syncNpcLoans(ctx context.Context, commanderID uint32, now time.Time) error {
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		tx := newTx(ctx, queries, commanderID)
		lists, err := activityKeyValues(ctx, queries, commanderID)
		if err != nil {
			return err
		}
		var own map[uint32]uint32
		for activity, keyed := range lists {
			for _, entry := range keyed[npcLoanList] {
				if entry.GetValue() != 1 {
					continue
				}
				shipID := entry.GetKey()
				open := false
				if _, open = openActivity(activity, now); !open {
					if own == nil {
						if own, err = commanderActivities(ctx, queries, commanderID, now); err != nil {
							return err
						}
					}
					_, open = own[activity]
				}
				if open {
					npcLoans.Store([2]uint32{commanderID, shipID}, activity)
					continue
				}
				if err := tx.removeShip(shipID); err != nil {
					refusal, known := AdminRefusal(err)
					if !known {
						return err
					}
					if !refusal.Missing {
						// in a sortie or the secretary: it stays lent, taken
						// at a later login
						logger.WithFields("NpcLoan", logger.FieldValue("commander", commanderID), logger.FieldValue("ship", shipID)).Warn("ended loan kept for now: " + err.Error())
						npcLoans.Store([2]uint32{commanderID, shipID}, activity)
						continue
					}
				}
				npcLoans.Delete([2]uint32{commanderID, shipID})
				if err := queries.SetActivityKeyValue(ctx, commanderID, activity, npcLoanList, shipID, 0); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
