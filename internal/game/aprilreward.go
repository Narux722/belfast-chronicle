package game

// motor: the April Fools' page of 2022, Band of Bulins (activity type 81,
// APRIL_REWARD): 4291.
//
// What the client fixes [client: view/activity/subpages/aprilfool2022page.lua;
// controller/command/activity/activityoperationcommand.lua (APRIL_REWARD)]:
//   - the page lights three stars in an order (or a day after the start does
//     it by itself, config_client.autounlock) and then sends CS_11202 cmd 1
//     with arg1 1: data1 takes arg1 and the battle button shows;
//   - the button is a simulated battle (config_client.stageid); once won, the
//     page sends cmd 2 and data2 becomes 1. It shows what award_list brings.
//
// The prize is one the official server keeps by an id (config_data, 97114)
// that no table names; the page of the event in the wiki does [wiki EN, Band
// of Bulins, "Reward"].

import (
	"context"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeAprilReward = 81 // ACTIVITY_TYPE_APRIL_REWARD

	aprilRewardUnlock = 1
	aprilRewardClaim  = 2
)

// aprilRewards is each page's prize: the furniture Oath of the Bulins.
var aprilRewards = map[uint32][][]uint32{
	4291: {{dropTypeFurniture, 222, 1}},
}

var errAprilReward = refusal{"unlocked or claimed already, or claimed before it is unlocked", resultFailed}

// aprilRewardOperation is the page's CS_11202.
func (game *Game) aprilRewardOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		switch req.GetCmd() {
		case aprilRewardUnlock:
			if state.Data1 != 0 || req.GetArg1() == 0 {
				return errAprilReward
			}
			state.Data1 = req.GetArg1()
		case aprilRewardClaim:
			if state.Data1 == 0 || state.Data2 != 0 {
				return errAprilReward
			}
			state.Data2 = 1
			reply.AwardList = configDrops(aprilRewards[config.ID])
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
