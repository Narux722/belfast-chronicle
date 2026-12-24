package game

// motor: the battles without a fleet that give a prize a day for seven days: The
// Warrior's Special Training (activity type 50, DODGEM: 30259) and One Small Promise
// (type 72, SUBMARINE_RUN: 30132).
//
// What the client fixes [client: view/activity/subpages/warspitetransformationpage.lua
// and redpocketshippage.lua; mod/battle/command/gate/battlegatedodgem.lua and
// battlegatesubmarine.lua; controller/command/activity/activityoperationcommand.lua
// (DODGEM, SUBMARINE_RUN)]:
//   - data1 is when the days start (one more prize for each that has come, seven at
//     most), data2 the prizes taken, data3 a second count only the first of these events
//     used, data4 whether the last prize was, data1_list[1] the best score, data2_list
//     what waits to be taken;
//   - the battle asks for nothing before it starts. Over, it sends CS_11202 cmd 1, arg1
//     its rank and arg2 its score; number is the new data2_list;
//   - with something in data2_list the page sends cmd 2: number is data2, data3 and
//     whether the day's prize was won, which the client shows on its own from
//     config_client;
//   - with seven taken and data4 0 it sends cmd 3: award_list is the last prize.
//
// The row keeps the best score and what waits to be taken in data1_list.
//
// The prizes are config_client's: {the day's, the last one} [wiki EN: One Small Promise,
// "After completing each stage for the first time, you will receive one U-556 Medal.
// After obtaining all 7 medals, you earn the limited equipment"].

import (
	"context"
	"encoding/json"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeDodgem       = 50 // ACTIVITY_TYPE_DODGEM
	activityTypeSubmarineRun = 72 // ACTIVITY_TYPE_SUBMARINE_RUN
	dodgemDays               = 7
)

var errDodgemPrize = refusal{"not the page's prize to take", resultFailed}

// dodgemPrizes are the day's prize and the last one: config_client is a list of the two,
// or an object with them under "1" and "2".
func dodgemPrizes(config activityConfig) (daily, last []uint32) {
	raw := activityClients()[config.ID]
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		var byKey map[string]json.RawMessage
		if json.Unmarshal(raw, &byKey) != nil {
			return nil, nil
		}
		list = []json.RawMessage{byKey["1"], byKey["2"]}
	}
	if len(list) >= 2 {
		_ = json.Unmarshal(list[0], &daily)
		_ = json.Unmarshal(list[1], &last)
	}
	return daily, last
}

// dodgemInfo is the pages' data: the day they start and the lists they read by place.
func dodgemInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO) {
	if !config.Time.Start.IsZero() {
		info.Data1 = proto.Uint32(uint32(config.Time.Start.Unix()))
	}
	kept := padded(state.Data1List, 2)
	info.Data1List, info.Data2List = kept[:1], []uint32{kept[1], 0}
}

func padded(list []uint32, length int) []uint32 {
	return append(append([]uint32{}, list...), make([]uint32, max(length-len(list), 0))...)
}

// dodgemOperation is the pages' CS_11202.
func (game *Game) dodgemOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1List = padded(state.Data1List, 2)
		best, waiting := &state.Data1List[0], &state.Data1List[1]
		come := uint32(min(activityDayIndex(config, time.Now()), dodgemDays))
		switch req.GetCmd() {
		case 1:
			*best = max(*best, req.GetArg2())
			if req.GetArg1() >= scoreS && state.Data2 < come {
				*waiting = 1
			}
			reply.Number = []uint32{*waiting, 0}
		case 2:
			won := uint32(0)
			if *waiting > 0 && state.Data2 < dodgemDays {
				state.Data2++
				won = 1
			}
			*waiting = 0
			reply.Number = []uint32{state.Data2, state.Data3, won}
		case 3:
			_, last := dodgemPrizes(config)
			if state.Data4 != 0 || state.Data2 < dodgemDays || len(last) < 3 {
				return errDodgemPrize
			}
			state.Data4 = 1
			reply.AwardList = configDrops([][]uint32{last})
			if err := tx.grantDrops(reply.AwardList); err != nil {
				return err
			}
		default:
			return errActivityUnhandled
		}
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
