package game

// motor: the Purification Virtual Space of Virtual Connection Synchronicity (activity
// type 53, BLACKWHITE: 30125), five boards of black and white tiles.
//
// What the client fixes [client: view/activity/banaiactivity/blackwhitegridlayer.lua;
// controller/command/activity/blackwhitegridopcommand.lua; activity_event_blackwhite]:
// config_data is the boards; a board is open with its stage cleared with three stars and
// the one before it done, which the page looks at on its own. CS_11202 cmd 1 is a board
// done, arg1 which and arg2 its score: the client adds it to data1_list, with its score
// at the same place of data2_list, and shows award_list.
//
// The prizes are the wiki's [wiki EN: Virtual Connection Synchronicity § Purification
// Virtual Space]: only the first time, 2 T3 General Parts and 200 coins for each of the
// first three, the Easel and "Port Memories" No. 21 for the fourth, nothing for the fifth.

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeBlackWhite = 53         // ACTIVITY_TYPE_BLACKWHITE
	blackWhiteScores       = 0xB0FF5301 // data2_list: board -> its last score (a key-value list, the row has no such column)
)

var blackWhitePrizes = map[uint32][][]uint32{
	1: {{dropTypeItem, 17003, 2}, {dropTypeResource, 1, 200}},
	2: {{dropTypeItem, 17003, 2}, {dropTypeResource, 1, 200}},
	3: {{dropTypeItem, 17003, 2}, {dropTypeResource, 1, 200}},
	4: {{dropTypeFurniture, 43101, 1}, {dropTypeVItem, 70020, 1}},
}

var errBlackWhiteBoard = refusal{"not a board of the activity", resultFailed}

// blackWhiteInfo is the scores of the boards done, at the place of each.
func blackWhiteInfo(state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = make([]uint32, len(state.Data1List))
	for _, score := range lists[blackWhiteScores] {
		if at := slices.Index(state.Data1List, score.GetKey()); at >= 0 {
			info.Data2List[at] = score.GetValue()
		}
	}
}

// blackWhiteOperation is a board done.
func (game *Game) blackWhiteOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		var boards []uint32
		_ = json.Unmarshal(config.ConfigData, &boards)
		board := req.GetArg1()
		place := slices.Index(boards, board)
		if place < 0 {
			return errBlackWhiteBoard
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if place > 0 && !slices.Contains(state.Data1List, boards[place-1]) {
			return errBlackWhiteBoard
		}
		if !slices.Contains(state.Data1List, board) {
			state.Data1List = append(state.Data1List, board)
			reply.AwardList = configDrops(blackWhitePrizes[board])
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, blackWhiteScores, board, req.GetArg2()); err != nil {
			return err
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		return tx.grantDrops(reply.AwardList)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
