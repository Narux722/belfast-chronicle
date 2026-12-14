package game

// motor: the Ninjutsu Dojo (activity type 107, TRAIN):
// 5099 of The Ninja Scrolls: Azur Flash (r04),
// activity_event_pt_consume row 1.
//
// What the client fixes [client: view/activity/senrankaguratrainscene.lua,
// senrankaguratrainmediator.lua; controller/command/activity/
// senrankaguratraincommand.lua; model/vo/drop.lua (virtual_type 99, which
// the client doesn't add); activity_event_pt_consume; activity_const
// SENRANKAGURA_TRAIN_ACT_ID]:
//   - data1 is the Shinobi Teachings held (59507, virtual_type 99, link_id
//     the dojo): the missions pay them as [2, 59507, n] and the client adds
//     none itself, so the activity comes back (SC_11201);
//   - data1_list is the level of each attribute (one per target row, read
//     by place unchecked: InitButton, UpdateFlush), data2_list the rewards
//     taken (their index in reward_display);
//   - CS_11202 cmd 2 raises attribute arg1 one level, up to its last
//     target, for target[arg1][level + 1] Teachings, and takes the reward of
//     arg_list ({levels before + 1}); on result 0 the client raises the
//     level, takes the cost off data1, adds arg_list to data2_list and shows
//     award_list. cmd 1 (GET_REWARD, which the 9.3.397 scene no longer
//     sends) takes the rewards of arg_list already reached.
// The rewards are reward_display's (reward_drop names server drops the
// client lacks). "Spend N Shinobi Teachings in the Ninjutsu Dojo" (sub_type
// 123, target the dojo) counts what each level costs.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeTrain = 107 // ACTIVITY_TYPE_TRAIN

	// taskSubSpendInActivity is task_data_template sub_type 123: the
	// currency spent in activity target_id ("Spend 1,000 Shinobi Teachings
	// in the Ninjutsu Dojo", "Spend 1,000 Energy Stones in the event
	// exchange", "Spend a total of 1000 Battle Contributions in the event
	// shop")
	taskSubSpendInActivity = 123

	trainRewardsTaken = 0xB0FF0107 // data2_list: reward index -> 1
)

var (
	errTrainLevel  = refusal{"dojo: not an attribute, or at its last level", resultFailed}
	errTrainPoints = refusal{"dojo: not enough Teachings", resultFailed}
	errTrainReward = refusal{"dojo: a reward not reached or already taken", resultFailed}
)

// activity_event_pt_consume row
type trainRow struct {
	Pt            uint32     `json:"pt"`
	Target        [][]uint32 `json:"target"`
	RewardDisplay [][]uint32 `json:"reward_display"`
}

var trainRows = sync.OnceValue(func() map[uint32]trainRow {
	rows, err := gamedata.Table[trainRow]("activity_event_pt_consume")
	if err != nil {
		return map[uint32]trainRow{}
	}
	return rows
})

// trainPoints are the dojos' Teachings (their row's pt), by item: the dojo.
var trainPoints = sync.OnceValue(func() map[uint32]uint32 {
	points := map[uint32]uint32{}
	for id, config := range activityConfigs {
		if config.Type != activityTypeTrain {
			continue
		}
		if row, ok := trainRows()[config.ConfigID]; ok && row.Pt != 0 {
			points[row.Pt] = id
		}
	}
	return points
})

// trainLevels is data1_list with one level per attribute.
func trainLevels(row trainRow, state db.CommanderActivity) []uint32 {
	levels := slices.Clone([]uint32(state.Data1List))
	for len(levels) < len(row.Target) {
		levels = append(levels, 0)
	}
	return levels
}

// trainInfo is the dojo as the scene reads it: every attribute's level and
// the rewards taken.
func trainInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data1List = trainLevels(trainRows()[config.ConfigID], state)
	info.Data2List = keyValueKeys(lists[trainRewardsTaken])
}

// addTrainPoints adds Teachings to their dojo's data1 (or keeps them as the
// item while it isn't running) and sends the dojo back.
func (tx *Tx) addTrainPoints(id, count uint32, now time.Time) error {
	config, open := openActivity(trainPoints()[id], now)
	if !open {
		return tx.AddVirtualItem(id, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	state.Data1 += count
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	info := activityInfo(config, state, stop, nil)
	trainInfo(config, state, info, lists[config.ID])
	tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	return nil
}

// convertTrainItems moves the Teachings kept elsewhere to where the dojo
// reads them, at login (engineOnLogin, as convertMysteryItems;
// A2): the ones in the bag as an item (before this file, the missions'
// [2, 59507, n] went there as an item no use reads) go where addTrainPoints
// puts them now, the dojo's data1 while it runs or the virtual item; the
// virtual item kept while the dojo was closed goes to its data1 once it
// runs. It returns how many moved; once moved there is nothing left to move.
func (tx *Tx) convertTrainItems(now time.Time) (uint32, error) {
	bag, err := tx.ListItems(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	moved := uint32(0)
	for _, row := range bag {
		if row.Count == 0 || trainPoints()[row.ItemID] == 0 {
			continue
		}
		if err := tx.SpendItem(row.ItemID, row.Count); err != nil {
			return moved, err
		}
		if err := tx.addTrainPoints(row.ItemID, row.Count, now); err != nil {
			return moved, err
		}
		moved += row.Count
	}
	for item, dojo := range trainPoints() {
		if _, open := openActivity(dojo, now); !open {
			continue
		}
		held, err := tx.GetVirtualItem(tx.ctx, db.GetVirtualItemParams{CommanderID: tx.commanderID, ItemID: item})
		if errors.Is(err, sql.ErrNoRows) || held == 0 {
			continue
		}
		if err != nil {
			return moved, err
		}
		if _, err := tx.SpendVirtualItem(tx.ctx, db.SpendVirtualItemParams{Count: held, CommanderID: tx.commanderID, ItemID: item}); err != nil {
			return moved, err
		}
		if err := tx.addTrainPoints(item, held, now); err != nil {
			return moved, err
		}
		moved += held
	}
	if moved > 0 {
		logger.WithFields("Train", logger.FieldValue("commander", tx.commanderID)).Info(fmt.Sprintf("%d Shinobi Teachings moved to the dojo (or kept as its virtual item)", moved))
	}
	return moved, nil
}

// trainOperation is the dojo's CS_11202 (SenrankaguraTrainCommand).
func (game *Game) trainOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) (err error) {
		reply.AwardList, err = tx.operateTrain(config, req)
		if err != nil {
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

// operateTrain raises an attribute (cmd 2) and takes rewards (cmds 1 and 2):
// the drops to give.
func (tx *Tx) operateTrain(config activityConfig, req *protobuf.CS_11202) ([]*protobuf.DROPINFO, error) {
	row, ok := trainRows()[config.ConfigID]
	if !ok {
		return nil, errActivityUnhandled
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	taken := keyValueKeys(lists[config.ID][trainRewardsTaken])
	levels := trainLevels(row, state)
	switch req.GetCmd() {
	case 2:
		attr := int(req.GetArg1())
		if attr < 1 || attr > len(row.Target) || int(levels[attr-1]) >= len(row.Target[attr-1]) {
			return nil, errTrainLevel
		}
		cost := row.Target[attr-1][levels[attr-1]]
		if state.Data1 < cost {
			return nil, errTrainPoints
		}
		state.Data1 -= cost
		levels[attr-1]++
		state.Data1List = levels
		tx.event(TaskEvent{SubType: taskSubSpendInActivity, Target: config.ID, Count: cost})
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return nil, err
		}
	case 1:
	default:
		return nil, errActivityUnhandled
	}
	reached := uint32(0)
	for _, level := range levels {
		reached += level
	}
	var drops []*protobuf.DROPINFO
	for _, index := range req.GetArgList() {
		if index == 0 || index > reached || int(index) > len(row.RewardDisplay) || slices.Contains(taken, index) {
			return nil, errTrainReward
		}
		taken = append(taken, index)
		if reward := row.RewardDisplay[index-1]; len(reward) >= 3 {
			drops = mergeDrop(drops, reward[0], reward[1], reward[2])
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, trainRewardsTaken, index, 1); err != nil {
			return nil, err
		}
	}
	return resolveMysteryDrops(drops), nil // motor: mysterydrops.go
}
