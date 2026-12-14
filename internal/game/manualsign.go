package game

// motor: the sign-in the commander does by hand (activity type 109,
// MANUAL_SIGN): 5082 (Black Friday 2023), 5654, 5705, 41376 and
// 51153.
//
// What the client fixes [client: model/vo/activityvos/manualsignactivity.lua;
// controller/command/activity/activitymanualsigncommand.lua,
// manualsigndonecommand.lua; model/proxy/activityproxy.lua (the sign-in it
// asks for by itself); activity_event_sign]:
//   - CS_11202 cmd 1 signs today: the day's index since the start joins
//     data1_list and data1 counts it, once a day;
//   - cmd 2 takes the prizes of the days signed and not taken yet, in order:
//     the n-th day signed gives drop_display[n] of the activity's row of
//     activity_event_sign (an empty entry gives nothing), up to its last. The
//     client lists them in arg_list, adds them to data2_list and counts them
//     in data2.

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeManualSign = 109        // ACTIVITY_TYPE_MANUAL_SIGN
	manualSignTaken        = 0xB0FF6D02 // data2_list: the prizes taken (a key-value list, the row has no such column)
)

var (
	errManualSigned = refusal{"signed in today already", resultFailed}
	errManualPrize  = refusal{"no sign-in prize to take", resultFailed}
)

// manualSignDrops are activity_event_sign's drop_display, by activity: a
// day's drop, nil for a day without one.
var manualSignDrops = sync.OnceValue(func() map[uint32][][]uint32 {
	rows, _ := gamedata.Table[struct {
		DropDisplay []json.RawMessage `json:"drop_display"`
	}]("activity_event_sign")
	out := map[uint32][][]uint32{}
	for id, row := range rows {
		days := make([][]uint32, len(row.DropDisplay))
		for i, raw := range row.DropDisplay {
			var drop []uint32
			if json.Unmarshal(raw, &drop) == nil && len(drop) == 3 {
				days[i] = drop
			}
		}
		out[id] = days
	}
	return out
})

// manualSignInfo is the page's data2_list.
func manualSignInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = slices.Sorted(slices.Values(keyValueKeys(lists[manualSignTaken])))
}

// manualSignOperation is the sign-in's CS_11202.
func (game *Game) manualSignOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		switch req.GetCmd() {
		case 1:
			today := uint32(max(activityDayIndex(config, now), 1))
			if slices.Contains(state.Data1List, today) {
				return errManualSigned
			}
			state.Data1++
			state.Data1List = append(state.Data1List, today)
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		case 2:
			all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
			if err != nil {
				return err
			}
			days := manualSignDrops()[config.ID]
			taken := len(all[config.ID][manualSignTaken])
			upTo := min(len(state.Data1List), len(days))
			if taken >= upTo {
				return errManualPrize
			}
			var drops []*protobuf.DROPINFO
			for day := taken + 1; day <= upTo; day++ {
				if drop := days[day-1]; drop != nil {
					drops = mergeDrop(drops, drop[0], drop[1], drop[2])
				}
				if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, manualSignTaken, uint32(day), 1); err != nil {
					return err
				}
			}
			drops = resolveMysteryDrops(drops) // motor: mysterydrops.go
			if err := tx.grantDrops(drops); err != nil {
				return err
			}
			state.Data2 = uint32(upTo)
			reply.AwardList = drops
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		}
		return errActivityUnhandled
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
