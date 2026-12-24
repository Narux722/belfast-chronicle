package game

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// Two checks of a sortie (CS_13101) the engine didn't make:
//   - an event map's stage only while its event runs. TrackingCommand
//     doesn't send a sortie to a stage whose map is an event one (Map:
//     isActivity: expedition_data_by_map type EVENT, ACTIVITY_EASY,
//     ACTIVITY_HARD or ACT_EXTRA), not a War Archives one (isRemaster), and
//     not inActTime: its act_id is 0, or the activity is one the server
//     lists and it hasn't ended; it says "battle_levelScene_close" instead
//     [client: controller/command/stage/trackingcommand.lua; model/vo/
//     map.lua isActivity; chapterleveldata.lua inActTime; chapter.lua
//     GetBindActID]. No chapter_template_loop row changes act_id. Which
//     result the official server gives one is not known: 1 (refused).
//   - no ship of the sortie's fleets on a commission: the official server
//     answers 3010, which the client shows as levelScene_tracking_error_3001,
//     "A ship is currently under commission. Unable to attack."
//     [client: trackingcommand.lua sendProto].

// expedition_data_by_map types of the event maps (Map.EVENT, ACTIVITY_EASY,
// ACTIVITY_HARD, ACT_EXTRA)
var eventMapTypes = []uint32{3, 4, 5, 8}

// resultShipOnCommission is the sortie's result with a ship on a commission.
const resultShipOnCommission = 3010

var errShipOnCommission error = refusal{"a ship of the fleet is on a commission", resultShipOnCommission}

// chapterActIDs are chapter_template's act_id by chapter (0 none).
var chapterActIDs = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		ActID uint32 `json:"act_id"`
	}]("chapter_template")
	ids := map[uint32]uint32{}
	if err != nil {
		logger.WithFields("Chapter").Warn("chapter act_id: " + err.Error())
		return ids
	}
	for id, row := range rows {
		ids[id] = row.ActID
	}
	return ids
})

// eventStageClosed tells whether template is an event map's stage whose
// event isn't running at now (the client's isActivity, not isRemaster, not
// inActTime).
func eventStageClosed(template *chapterTemplate, now time.Time) bool {
	if !slices.Contains(eventMapTypes, chapterQuotaRules()[template.id].mapType) || isRemasterChapter(template.id) {
		return false
	}
	act := chapterActIDs()[template.id]
	if act == 0 {
		return false
	}
	_, open := openActivity(act, now)
	return !open
}

// sortieShipsOnCommission is errShipOnCommission when a ship of fleets is on a
// commission, nil otherwise.
func sortieShipsOnCommission(ctx context.Context, queries *db.Queries, commanderID uint32, fleets sortieFleets) error {
	if fleets.lent { // motor: none of them is the commander's (npcsquads.go)
		return nil
	}
	commissions, err := queries.ListCommissionShips(ctx, commanderID)
	if err != nil || len(commissions) == 0 {
		return err
	}
	busy := map[uint32]bool{}
	for _, ship := range commissions {
		busy[ship.ShipID] = true
	}
	for _, kind := range [][]sortieFleet{fleets.main, fleets.submarine, fleets.support} {
		for _, fleet := range kind {
			if slices.ContainsFunc(fleet.team.GetShipList(), func(id uint32) bool { return busy[id] }) {
				return errShipOnCommission
			}
		}
	}
	return nil
}
