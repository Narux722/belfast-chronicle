package game

// motor: the dice of the Mid-Autumn Festival (activity type 20, BB): Moon Rabbit
// Enchanted by the Moonlit Night (30010, 2018-09-20 to 2018-10-08). Six dice are thrown
// once a day; what they show is one of six ranks, or none, and each has its prize. The
// third, fifth and eighth throws bring a piece of furniture by mail.
//
// What the client fixes [client: view/activity/subpages/bobingpage.lua;
// controller/command/activity/activityoperationcommand.lua (BB);
// model/proxy/activityproxy.lua (BB, at the day's change);
// model/const/activityconst.lua (BBRule); gameset.bb_front_awards]:
//   - config_data is {the prize of each rank, the last one with no rank} and
//     {{throws, prize, title, text of its mail}}; config_id is how many throws the page counts;
//   - data1 is the throws, data2 the ones left today, data1_list the last dice;
//   - CS_11202 cmd 1 throws: number is the six dice, which the client reads itself; it
//     takes one from data2, and at the day's change leaves it in 0: the new day's throw is
//     told by the server.
//
// What each rank gives is what the page's own rules show (bb_front_awards), and the prize
// without a rank and the furniture, the EN wiki's (server/daily_games.json, dailygames.go).
// The mails' titles and texts are names of the server's own, which no source has.

import (
	"context"
	"slices"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeMoonDice = 20 // ACTIVITY_TYPE_BB

	diceThrown   = 6
	diceNoRank   = 7 // BBRule's answer for dice that make none
	cmdThrowDice = 1
)

var errDiceThrown = refusal{"today's dice were thrown already", resultFailed}

// throwDice is the source of the dice.
var throwDice = func() []uint32 {
	dice := make([]uint32, diceThrown)
	for i := range dice {
		dice[i] = 1 + rand.Uint32N(6)
	}
	return dice
}

// diceRank is ActivityConst.BBRule: 1 with four fours or five of a kind, 2 with one of
// each, 3 with three fours, 4 with four of another kind, 5 and 6 with two fours and one.
func diceRank(dice []uint32) int {
	var of [7]int
	for _, die := range dice {
		of[die]++
	}
	rank, each := diceNoRank, true
	for face := 1; face <= 6; face++ {
		each = each && of[face] == 1
		switch n := of[face]; {
		case face == 4 && n >= 4, face != 4 && n >= 5:
			rank = min(rank, 1)
		case face == 4 && n == 3:
			rank = min(rank, 3)
		case face != 4 && n == 4:
			rank = min(rank, 4)
		case face == 4 && n == 2:
			rank = min(rank, 5)
		case face == 4 && n == 1:
			rank = min(rank, 6)
		}
	}
	if each {
		return 2
	}
	return rank
}

// diceMail is a prize of a number of throws.
type diceMail struct{ throws, prize uint32 }

// diceGameOf reads an activity's config_data: the prize of each rank and the mails.
func diceGameOf(config activityConfig) (ranks []uint32, mails []diceMail) {
	var raw []json.RawMessage
	var rows [][]json.RawMessage
	if json.Unmarshal(config.ConfigData, &raw) != nil || len(raw) < 2 ||
		json.Unmarshal(raw[0], &ranks) != nil || len(ranks) < diceNoRank || json.Unmarshal(raw[1], &rows) != nil {
		return nil, nil
	}
	for _, row := range rows {
		var mail diceMail
		if len(row) >= 2 && json.Unmarshal(row[0], &mail.throws) == nil && json.Unmarshal(row[1], &mail.prize) == nil {
			mails = append(mails, mail)
		}
	}
	return ranks, mails
}

// moonDiceInfo is the page's data: the throw left today, or none.
func moonDiceInfo(state db.CommanderActivity, info *protobuf.ACTIVITYINFO, now time.Time) {
	left := uint32(1)
	if lotDrawnToday(state, now) {
		left = 0
	}
	info.Data2, info.Data3 = proto.Uint32(left), proto.Uint32(0)
}

// moonDiceOperation is the dice's CS_11202.
func (game *Game) moonDiceOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		ranks, mails := diceGameOf(config)
		if req.GetCmd() != cmdThrowDice {
			return errActivityUnhandled
		}
		if ranks == nil {
			return errDailyGameData
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if lotDrawnToday(state, now) {
			return errDiceThrown
		}
		dice := throwDice()
		state.Data1++
		state.Data1List, state.Data3 = dice, uint32(now.Unix())
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		reply.Number = dice
		reply.AwardList = resolveMysteryDrops(configDrops(dailyGamePrize(config.ID, ranks[diceRank(dice)-1])))
		for _, mail := range mails {
			if mail.throws != state.Data1 {
				continue
			}
			if err := tx.SendMail(Mail{
				Title:       "Moon Rabbit Enchanted by the Moonlit Night",
				Sender:      "Azur Lane",
				Content:     fmt.Sprintf("You have thrown the dice on %d days of the Mid-Autumn Festival. Here is your gift, Commander!", mail.throws),
				Attachments: configDrops(dailyGamePrize(config.ID, mail.prize)),
			}); err != nil {
				return err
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

// dailyGamePrize is what a prize of daily_games.json gives, nothing with a warning when
// the file doesn't have it.
func dailyGamePrize(activity, prize uint32) [][]uint32 {
	drops, known := dailyGamePrizes[prize]
	if !known {
		logger.WithFields("DailyGames", logger.FieldValue("act_id", activity), logger.FieldValue("prize", prize)).Warn("no daily_games.json entry: it gives nothing")
	}
	return drops
}

// dayCountActivities are the types of activity whose count of the day the server works out,
// and the client only takes from: it doesn't ask for them again at its DayCall
// (ActivityProxy:timeCall): the Mid-Autumn dice, the exploration points of an expedition
// and the fireworks to launch.
var dayCountActivities = []uint32{activityTypeMoonDice, activityTypeExpedition, activityTypeFirework}

// dayCountsNewDay tells a commander playing through midnight the new day's.
func (game *Game) dayCountsNewDay(ctx context.Context, client *connection.Client, day time.Time) error {
	for _, config := range openActivities(day) {
		if !slices.Contains(dayCountActivities, config.Type) {
			continue
		}
		state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
		if err != nil {
			return err
		}
		if err := game.pushActivity(ctx, client, config, state, day); err != nil {
			return err
		}
	}
	return nil
}
