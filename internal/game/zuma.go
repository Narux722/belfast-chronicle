package game

// motor: the Zuma game's activity (activity type 105, ZUMA): 4990,
// the Youkai Resort investigation of the anniversary of 2023-09
// (SixInvitePage, the LaunchBall mini-game, ActivityConst.MINIGAME_ZUMA).
//
// What the client fixes [client: view/minigame/gameview/launchball/
// launchballactivitymgr.lua, launchballgameconst.lua; view/activity/subpages/
// sixinvitepage.lua; view/shops/zuma/zumaptshopscene.lua; controller/command/
// activity/activityoperationcommand.lua (ZUMA)]:
//   - config_data is {the story rounds' drops, the PT resource, a drop, {the
//     exclusive rounds' items, their drop}, the endless round's {score,
//     drop}..., the invitation's drop};
//   - CS_11202 cmd 1 tells a round won, arg1 its kind and arg2: a story round
//     (1; arg2 the round, the next one, one a day since the start: data1
//     counts them), an exclusive round (2; arg2 which, with its item in the
//     bag: joins data1_list) or the endless one (3; arg2 the score, once the
//     story is done and with a new threshold reached: data2 keeps the best);
//   - cmd 2 takes the invitation once the story rounds are all done (data3).
//
// What each drop gives is the official server's (drop tables 9006xx). The wiki EN
// has the story rounds', day by day (server/zuma_drops.json, engine data), with the
// Onsen Notes that open the last places of the resort's onsen (hotspring.go), which
// nothing else gives. The rest is in no source: the layer's. Without it those
// rounds count and give nothing.

import (
	"context"
	"encoding/json"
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
	activityTypeZuma = 105 // ACTIVITY_TYPE_ZUMA

	zumaRoundStory     = 1 // LaunchBallGameConst.round_type_juqing
	zumaRoundExclusive = 2 // round_type_zhuanshu
	zumaRoundEndless   = 3 // round_type_wuxian
)

var (
	errZumaRound      = refusal{"not the Zuma round to play, or its condition isn't met", resultFailed}
	errZumaInvitation = refusal{"the Zuma story isn't done, or the invitation was taken", resultFailed}
)

// zumaRules is config_data.
type zumaRules struct {
	story          []uint32   // a drop per story round
	exclusiveItems []uint32   // the item that opens each exclusive round
	exclusiveDrop  uint32     // what an exclusive round gives
	scores         [][]uint32 // {score, drop}...
	invitation     uint32
}

// zumaDrops are what the rounds with a source give, by drop
// (server/zuma_drops.json).
var zumaDrops = sync.OnceValue(func() map[uint32][][]uint32 {
	const name = "zuma_drops.json"
	var file struct {
		Drops map[uint32][][]uint32 `json:"drops"`
	}
	raw, err := gamedata.ServerFile(name)
	if err == nil && raw != nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		logger.WithFields("Zuma").Warn(name + ": " + err.Error())
	}
	return file.Drops
})

func zumaRulesOf(config activityConfig) zumaRules {
	var data []json.RawMessage
	rules := zumaRules{}
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 6 {
		return rules
	}
	_ = json.Unmarshal(data[0], &rules.story)
	var exclusive []json.RawMessage
	if json.Unmarshal(data[3], &exclusive) == nil && len(exclusive) >= 2 {
		_ = json.Unmarshal(exclusive[0], &rules.exclusiveItems)
		_ = json.Unmarshal(exclusive[1], &rules.exclusiveDrop)
	}
	_ = json.Unmarshal(data[4], &rules.scores)
	_ = json.Unmarshal(data[5], &rules.invitation)
	return rules
}

// zumaOperation is the game's CS_11202.
func (game *Game) zumaOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		rules := zumaRulesOf(config)
		var given []uint32 // the drops earned
		switch req.GetCmd() {
		case 1:
			switch round := req.GetArg2(); req.GetArg1() {
			case zumaRoundStory:
				// the next round, one a day (GetGameAward)
				if round != state.Data1+1 || int(round) > len(rules.story) || activityDayIndex(config, now) <= int(state.Data1) {
					return errZumaRound
				}
				state.Data1++
				given = append(given, rules.story[round-1])
			case zumaRoundExclusive:
				if round < 1 || int(round) > len(rules.exclusiveItems) {
					return errZumaRound
				}
				items, err := tx.ListItems(tx.ctx, tx.commanderID)
				if err != nil {
					return err
				}
				if !slices.ContainsFunc(items, func(item db.ListItemsRow) bool { return item.ItemID == rules.exclusiveItems[round-1] && item.Count > 0 }) {
					return errZumaRound
				}
				if !slices.Contains(state.Data1List, round) {
					state.Data1List = append(state.Data1List, round)
					given = append(given, rules.exclusiveDrop)
				}
			case zumaRoundEndless:
				if int(state.Data1) < len(rules.story) || round <= state.Data2 {
					return errZumaRound
				}
				for _, score := range rules.scores {
					if len(score) >= 2 && state.Data2 < score[0] && score[0] <= round {
						given = append(given, score[1])
					}
				}
				state.Data2 = round
			default:
				return errZumaRound
			}
		case 2:
			if state.Data3 != 0 || int(state.Data1) < len(rules.story) {
				return errZumaInvitation
			}
			state.Data3 = 1
			given = append(given, rules.invitation)
		default:
			return errActivityUnhandled
		}
		var drops []*protobuf.DROPINFO
		for _, id := range given {
			for _, drop := range zumaDropsExt(id, zumaDrops()[id]) { // motor: an extension point (motor_ext.go)
				drops = mergeDrop(drops, drop[0], drop[1], drop[2])
			}
		}
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.AwardList = drops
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
