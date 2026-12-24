package game

// motor: the little games of 2018 and 2019 that give one prize a day:
//   - the pairs of cards (activity type 33, CARD_PAIRS): Flower Festival (30077) and
//     Would you like a Mooncake? (30216);
//   - the pairs of tiles joined by a line (type 45, LINK_LINK): Sparkling Battle Star
//     (30198);
//   - the lot drawn at New Year (type 49, LOTTERY_AWARD): Happy New Year 2019 (30049).
//
// What the client fixes [client: view/activity/cardpairsscene.lua,
// view/activity/linklinkscene.lua, view/activity/subpages/cygnetbathrobepage.lua;
// controller/command/activity/activityoperationcommand.lua (CARD_PAIRS, LINK_LINK,
// LOTTERY_AWARD); model/vo/activity.lua (readyToAchieve)]:
//   - the pairs: config_data is what the last prize asks for, the last prize, the prize
//     of each day and how many days there are; data3 is when the days start, data2 the
//     prizes taken, data1 1 with all of them, data4 the best time in milliseconds. One
//     more can be taken for each day that has come, also the ones missed; a round over
//     sends CS_11202 cmd 1, arg1 the prize it takes (data2 + 1) or data2 when none is
//     left and it only beats the best time, arg2 the time;
//   - the lot: config_data is {lot, its chance out of 10000, its prize} and
//     {{draws, prize}}. cmd 1 draws, once a day: data1 the draws, data2 the lot of today,
//     0 before drawing (the client clears it when the day changes), number the lot drawn;
//     cmd 2 takes the prize of arg1 draws, which data1_list keeps.
//
// The prizes are the server's own numbers, which no table of the client defines:
// server/daily_games.json, from the wiki's page of each event.

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeCardPairs    = 33 // ACTIVITY_TYPE_CARD_PAIRS
	activityTypeLinkLink     = 45 // ACTIVITY_TYPE_LINK_LINK
	activityTypeLotteryAward = 49 // ACTIVITY_TYPE_LOTTERY_AWARD
)

var (
	errDailyGameData  = refusal{"the game's row can't be read", resultFailed}
	errDailyGamePrize = refusal{"not the game's next prize", resultFailed}
	errDailyGameEarly = refusal{"the day of that prize hasn't come", resultFailed}
	errLotDrawn       = refusal{"today's lot was drawn already", resultFailed}
	errLotPrize       = refusal{"not a prize to take with those draws", resultFailed}
)

// dailyGamePrizes is server/daily_games.json: what each prize number gives.
var dailyGamePrizes map[uint32][][]uint32

func loadDailyGames() error {
	rows, err := serverFileByID("daily_games.json")
	if err != nil {
		return err
	}
	if rows == nil {
		logger.WithFields("DailyGames").Warn("no server/daily_games.json: the games of a prize a day give nothing")
	}
	dailyGamePrizes = make(map[uint32][][]uint32, len(rows))
	for id, raw := range rows {
		var prize struct {
			Drops [][]uint32 `json:"drops"`
		}
		if err := json.Unmarshal(raw, &prize); err != nil {
			return fmt.Errorf("daily_games.json %d: %w", id, err)
		}
		dailyGamePrizes[id] = prize.Drops
	}
	return nil
}

// pairsGame is the config_data of a game of pairs.
type pairsGame struct {
	last  uint32   // the prize with every day's taken
	daily []uint32 // the one of each day
}

func pairsGameOf(config activityConfig) (pairsGame, bool) {
	var raw []json.RawMessage
	var game pairsGame
	var days int
	if json.Unmarshal(config.ConfigData, &raw) != nil || len(raw) < 4 ||
		json.Unmarshal(raw[1], &game.last) != nil || json.Unmarshal(raw[2], &game.daily) != nil || json.Unmarshal(raw[3], &days) != nil {
		return game, false
	}
	game.daily = game.daily[:min(days, len(game.daily))]
	return game, len(game.daily) > 0
}

// lot is one of the lots of a New Year's draw, and lotGoal what a number of draws gives.
type (
	lot     struct{ number, chance, prize uint32 }
	lotGoal struct{ draws, prize uint32 }
)

func lotsOf(config activityConfig) (lots []lot, goals []lotGoal) {
	var raw [][][]uint32
	if json.Unmarshal(config.ConfigData, &raw) != nil {
		return nil, nil
	}
	for i, list := range raw {
		for _, row := range list {
			switch {
			case i == 0 && len(row) >= 3:
				lots = append(lots, lot{row[0], row[1], row[2]})
			case i == 1 && len(row) >= 2:
				goals = append(goals, lotGoal{row[0], row[1]})
			}
		}
	}
	return lots, goals
}

// dailyGameInfo is the pages' data: the day the pairs start, and no lot of today when the
// last one drawn is another day's.
func dailyGameInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, now time.Time) {
	switch config.Type {
	case activityTypeCardPairs, activityTypeLinkLink:
		if !config.Time.Start.IsZero() {
			info.Data3 = proto.Uint32(uint32(config.Time.Start.Unix()))
		}
	case activityTypeLotteryAward:
		if !lotDrawnToday(state, now) {
			info.Data2 = proto.Uint32(0)
		}
	}
}

// lotDrawnToday tells whether the lot of state (data3, when it was drawn) is of now's day.
func lotDrawnToday(state db.CommanderActivity, now time.Time) bool {
	return state.Data3 != 0 && periodStart(time.Unix(int64(state.Data3), 0), day).Equal(periodStart(now, day))
}

// dailyGameOperation is the games' CS_11202.
func (game *Game) dailyGameOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		var prizes []uint32
		switch {
		case req.GetCmd() == 1 && config.Type != activityTypeLotteryAward:
			prizes, err = pairsRound(config, &state, req.GetArg1(), req.GetArg2(), now)
		case req.GetCmd() == 1:
			prizes, err = drawLot(config, &state, now)
			reply.Number = []uint32{state.Data2}
		case req.GetCmd() == 2 && config.Type == activityTypeLotteryAward:
			prizes, err = takeLotGoal(config, &state, req.GetArg1())
		default:
			err = errActivityUnhandled
		}
		if err != nil {
			return err
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		for _, prize := range prizes {
			drops, known := dailyGamePrizes[prize]
			if !known {
				logger.WithFields("DailyGames", logger.FieldValue("act_id", config.ID), logger.FieldValue("prize", prize)).Warn("no daily_games.json entry: it gives nothing")
			}
			for _, drop := range configDrops(drops) {
				reply.AwardList = mergeDrop(reply.AwardList, drop.GetType(), drop.GetId(), drop.GetNumber())
			}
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

// pairsRound is a round of a game of pairs over: the prizes it takes, none when it only
// beats the best time.
func pairsRound(config activityConfig, state *db.CommanderActivity, taking, millis uint32, now time.Time) ([]uint32, error) {
	game, ok := pairsGameOf(config)
	if !ok {
		return nil, errDailyGameData
	}
	var prizes []uint32
	switch taking {
	case state.Data2:
	case state.Data2 + 1:
		if int(taking) > len(game.daily) {
			return nil, errDailyGamePrize
		}
		if activityDayIndex(config, now) < int(taking) {
			return nil, errDailyGameEarly
		}
		prizes = append(prizes, game.daily[state.Data2])
		if state.Data2 = taking; int(taking) == len(game.daily) {
			state.Data1 = 1
			prizes = append(prizes, game.last)
		}
	default:
		return nil, errDailyGamePrize
	}
	if millis != 0 && (state.Data4 == 0 || millis < state.Data4) {
		state.Data4 = millis
	}
	return prizes, nil
}

// drawLot is today's lot.
func drawLot(config activityConfig, state *db.CommanderActivity, now time.Time) ([]uint32, error) {
	lots, _ := lotsOf(config)
	if len(lots) == 0 {
		return nil, errDailyGameData
	}
	if lotDrawnToday(*state, now) {
		return nil, errLotDrawn
	}
	total := uint32(0)
	for _, lot := range lots {
		total += lot.chance
	}
	drawn, at := lots[len(lots)-1], rand.Uint32N(max(total, 1))
	for _, lot := range lots {
		if at < lot.chance {
			drawn = lot
			break
		}
		at -= lot.chance
	}
	state.Data1++
	state.Data2, state.Data3 = drawn.number, uint32(now.Unix())
	return []uint32{drawn.prize}, nil
}

// takeLotGoal is the prize of a number of draws, once.
func takeLotGoal(config activityConfig, state *db.CommanderActivity, draws uint32) ([]uint32, error) {
	_, goals := lotsOf(config)
	at := slices.IndexFunc(goals, func(goal lotGoal) bool { return goal.draws == draws })
	if at < 0 || state.Data1 < draws || slices.Contains(state.Data1List, draws) {
		return nil, errLotPrize
	}
	state.Data1List = append(state.Data1List, draws)
	return []uint32{goals[at].prize}, nil
}
