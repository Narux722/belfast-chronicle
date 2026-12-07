package game

// motor: the card puzzle page (activity type 102, CARD_PUZZLE):
// 4887, "EM Countermeasures - Simulation Experiment" (2023-08-31).
//
// What the client fixes [cliente: view/activity/subpages/cardpuzzlepage.lua;
// controller/command/activity/activitycardpuzzlecombatcommand.lua;
// mod/battle/command/gate/battlegatecardpuzzle.lua;
// controller/command/activity/activityoperationcommand.lua (CARD_PUZZLE)]:
//   - config_data[1] lists the stages (puzzle_combat_template), fought on the
//     client alone; a stage won is told with CS_11202 cmd 1 (arg1 the stage)
//     and joins data2_list;
//   - config_data[2] lists the prizes {stages to win, drop}; CS_11202 cmd 2
//     (arg1 the stages asked for) takes one with that many stages won, once:
//     it joins data1_list.
//
// The drop (900262) is a table of the official server. The page itself says
// what it is: "Complete all the special stages to obtain the limited gear,
// Anti-EM Command" (equip 3980, the client's name for it).

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeCardPuzzle = 102        // ACTIVITY_TYPE_CARD_PUZZLE
	cardPuzzleWon          = 0xB0FF6602 // data2_list: order -> stage (a key-value list, the row has no such column)
)

// cardPuzzleDrops are the prizes' drops, by drop id: what the page's text
// says of each.
var cardPuzzleDrops = map[uint32][][]uint32{
	900262: {{dropTypeEquip, 3980, 1}},
}

var (
	errCardPuzzleStage = refusal{"not a stage of the card puzzle", resultFailed}
	errCardPuzzlePrize = refusal{"the card puzzle's prize isn't earned yet, or was taken", resultFailed}
)

// cardPuzzleRules is config_data: the stages and the prizes {stages, drop}.
type cardPuzzleRules struct {
	stages []uint32
	prizes [][]uint32
}

func cardPuzzleRulesOf(config activityConfig) cardPuzzleRules {
	var data []json.RawMessage
	rules := cardPuzzleRules{}
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 2 {
		return rules
	}
	_ = json.Unmarshal(data[0], &rules.stages)
	_ = json.Unmarshal(data[1], &rules.prizes)
	return rules
}

// cardPuzzleStagesWon are the stages won, in the order they were.
func cardPuzzleStagesWon(list []*protobuf.KEYVALUE_P11) []uint32 {
	sorted := slices.Clone(list)
	slices.SortFunc(sorted, func(a, b *protobuf.KEYVALUE_P11) int { return int(a.GetKey()) - int(b.GetKey()) })
	stages := make([]uint32, 0, len(sorted))
	for _, entry := range sorted {
		stages = append(stages, entry.GetValue())
	}
	return stages
}

// cardPuzzleInfo is the page's data2_list.
func cardPuzzleInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = cardPuzzleStagesWon(lists[cardPuzzleWon])
}

// cardPuzzleOperation is the page's CS_11202.
func (game *Game) cardPuzzleOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		rules := cardPuzzleRulesOf(config)
		won := cardPuzzleStagesWon(all[config.ID][cardPuzzleWon])
		switch req.GetCmd() {
		case 1:
			stage := req.GetArg1()
			if !slices.Contains(rules.stages, stage) {
				return errCardPuzzleStage
			}
			if slices.Contains(won, stage) {
				return nil // won again: the client keeps its list as it is
			}
			return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, cardPuzzleWon, uint32(len(won)+1), stage)
		case 2:
			wanted := req.GetArg1()
			for _, prize := range rules.prizes {
				if len(prize) < 2 || prize[0] != wanted {
					continue
				}
				if uint32(len(won)) < wanted || slices.Contains(state.Data1List, wanted) {
					return errCardPuzzlePrize
				}
				drops := configDrops(cardPuzzleDrops[prize[1]])
				if err := tx.grantDrops(drops); err != nil {
					return err
				}
				state.Data1List = append(state.Data1List, wanted)
				reply.AwardList = drops
				return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
			}
			return errCardPuzzlePrize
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
