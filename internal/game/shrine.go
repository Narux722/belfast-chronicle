package game

// motor: the New Year shrine's page (activity type 63, SHRINE):
// 30300, 830, 4203, 4603, 5142, 5720 and 50298, the seven wishes that end in a
// New Year's invitation.
//
// What the client fixes [client: view/activity/subpages/newyearshrinepage.lua
// and its 2023 to 2025 pages; view/activity/corepage/winterfestival2025/
// winterfestival2025shrinepage.lua; view/minigame/gameview/shrine2022view.lua,
// newyearshrineview.lua, shrineview.lua (OnSendMiniGameOPDone);
// controller/command/activity/activityoperationcommand.lua (SHRINE)]:
//   - data3 is when the days start, data2 the wishes made and data1 whether
//     the prize was taken; the page lights a day when it has come
//     (DiffDay(data3, now) + 1) and a wish was made for it;
//   - a wish is made in the shrine's mini-game, not in the page: the game adds
//     one to data2 of the open shrine activity after its CMD_SPECIAL_GAME op 2
//     answers. In the shrines with shipgirls' cards (Shrine2022View and the
//     winter one of 2025) the card game's op 2 counts; in the older ones, the
//     commander's wish;
//   - CS_11202 cmd 1 takes the prize: the page asks with the last day come,
//     that many wishes made and data1 0, and sets data1 to 1. The days are 7
//     (MAX_COUNT), config_id's in the 2025 page.
//
// The prize isn't in the client's rows. [wiki EN: Vacation Resort,
// Light-Chasing Sea of Stars, Substellar Crepuscule ("Complete the mini-game
// each day for seven (7) days to get the Blessings and New Year's Invitations
// <year>"); its notices of 2020-12-29 and 2021-12-29 ("Collect 7 Origami Cranes to
// get the limited item New Year's Invitation"); the 2025 page's own text ("Collect 7 Winter Wishes to get the
// limited item, Wish-Fulfilling Card")]: the invitation of that year, the
// client's item of that name (item_data_statistics, usage_invitation).

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeShrine = 63 // ACTIVITY_TYPE_SHRINE
	shrineDays         = 7  // NewYearShrinePage.MAX_COUNT
	shrineDaysByConfig = 50298
)

// shrinePrizes are the invitations, by activity: New Year's Tidings (2019-12),
// New Year's Invitation (2020-12), (New Year 2022), (New Year 2023), (2024),
// (2025) and Wish-Fulfilling Card (2026).
var shrinePrizes = map[uint32]uint32{
	30300: 59940,
	830:   60105,
	4203:  60216,
	4603:  60283,
	5142:  60457,
	5720:  60519,
	50298: 60565,
}

var (
	errShrineEarly = refusal{"the shrine's days or wishes aren't complete", resultFailed}
	errShrineTaken = refusal{"the shrine's prize was taken already", resultFailed}
	errShrinePrize = refusal{"the shrine's prize isn't known", resultFailed}
)

// shrineDaysOf is how many wishes the page asks for: 7, config_id's in the
// page of 2025 (maxDay).
func shrineDaysOf(config activityConfig) int {
	if config.ID == shrineDaysByConfig && config.ConfigID > 0 {
		return int(config.ConfigID)
	}
	return shrineDays
}

// shrineInfo is the page's data3: the days count from the activity's start.
func shrineInfo(config activityConfig, info *protobuf.ACTIVITYINFO) {
	if info.GetData3() == 0 && !config.Time.Start.IsZero() {
		info.Data3 = proto.Uint32(uint32(config.Time.Start.Unix()))
	}
}

// shrineWish counts a wish made in a shrine's mini-game for the open shrine
// activity (the first by id, as getActivityByType): game is the game whose
// CMD_SPECIAL_GAME op 2 was answered.
func (tx *Tx) shrineWish(game miniGameConfig, op uint32, now time.Time) error {
	if op != miniGameRequestSave || !shrineGameCounts(game) {
		return nil
	}
	for _, config := range openActivities(now) {
		if config.Type != activityTypeShrine {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data2++
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	}
	return nil
}

// shrineGameCounts tells the game whose wish the client counts: the
// shipgirls' cards where the shrine has them, the commander's wish where it
// doesn't.
func shrineGameCounts(game miniGameConfig) bool {
	switch game.Type {
	case miniGameTypeShrineShips:
		return true
	case miniGameTypeShrine:
		for _, other := range miniGameHub[game.HubID].games {
			if miniGames[other].Type == miniGameTypeShrineShips {
				return false
			}
		}
		return true
	}
	return false
}

// The commander's visits to a shrine (config_data's third value, one where there is
// none) are earned, and stay until used:
//   - in the first three, which had no shipgirls' cards, by the games of their hub:
//     "After completing the minigame you receive a Stamp, and two Shrine Visits" (EN
//     wiki, Naval Base New Year Festival), one in the Summer Festival of 2019 (idem,
//     "Shrine Visit: original run only") [client: SnackView, ShootingGameView and
//     FireworkFactoryMediator add one to it when a game ends, SnowballGameView two to
//     2020-12's];
//   - in the ones after, by the cards sent: "After sending a card … You can make an
//     additional 2 wishes" (gametip Pray_activity_tips1; EN wiki, Vacation Resort: "Using
//     an Ema will grant 2 Offerings") [client: Shrine2022View asks for the commander's
//     count again after each card].
//
// A card comes every day, "up to 7 at a time" (gametip help_xinnian2022_feast), and one
// not sent isn't lost.

// shrineByPlaying tells the shrines whose visits come from the games of their hub.
func shrineByPlaying(game miniGameConfig) bool {
	return game.Type == miniGameTypeShrine && shrineGameCounts(game)
}

// shrineVisits is how many visits a game played, or a card sent, gives.
func (game miniGameConfig) shrineVisits() uint32 {
	return max(game.shrineWishes, 1)
}

// addShrineVisits gives the commander's visits of a game of the hub being completed, or
// of a card being sent.
func (tx *Tx) addShrineVisits(hub miniGameHubConfig, card bool) error {
	for _, id := range hub.games {
		config := miniGames[id]
		if config.Type != miniGameTypeShrine || shrineByPlaying(config) == card {
			continue
		}
		data, err := tx.shrineData(config)
		if err != nil {
			return err
		}
		data.Count += config.shrineVisits()
		if err := tx.SaveMiniGameData(tx.ctx, db.SaveMiniGameDataParams(data)); err != nil {
			return err
		}
	}
	return nil
}

// shrineCards are the shipgirls' cards at hand: one a day of the hub, up to the seven,
// less the ones sent.
func (tx *Tx) shrineCards(config miniGameConfig, now time.Time) (uint32, error) {
	states, err := miniGameHubStates(tx.ctx, tx.Queries, tx.commanderID, config.HubID, now)
	if err != nil {
		return 0, err
	}
	hub := states[config.HubID]
	if !hub.open || now.Before(hub.start) {
		return 0, nil
	}
	sent, err := tx.shrineCardsSent(config)
	if err != nil {
		return 0, err
	}
	days := uint32(startOfDay(now).Sub(startOfDay(hub.start)).Hours()/24) + 1
	cards := min(days, shrineDays)
	return cards - min(sent, cards), nil
}

// shrineCardsSent are the cards sent in a shipgirls' shrine.
func (tx *Tx) shrineCardsSent(config miniGameConfig) (uint32, error) {
	values, err := tx.ListMiniGameValues(tx.ctx, db.ListMiniGameValuesParams{CommanderID: tx.commanderID, GameID: config.ID})
	sent := uint32(0)
	for _, value := range values {
		if value.ListKey == miniGameShrineShipsCards {
			sent++
		}
	}
	return sent, err
}

// shrineData is the data of a commander's shrine. One kept with a day got its visits by
// the day: it has the ones of the games played, or the cards sent, till now.
func (tx *Tx) shrineData(config miniGameConfig) (db.CommanderMinigameDatum, error) {
	data, err := tx.GetMiniGameData(tx.ctx, db.GetMiniGameDataParams{CommanderID: tx.commanderID, GameID: config.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return db.CommanderMinigameDatum{CommanderID: tx.commanderID, GameID: config.ID}, nil
	}
	if err != nil || data.CountDay == 0 {
		return data, err
	}
	times := uint32(0)
	if shrineByPlaying(config) {
		hub, err := tx.GetMiniGameHub(tx.ctx, db.GetMiniGameHubParams{CommanderID: tx.commanderID, HubID: config.HubID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return data, err
		}
		times = hub.UsedCnt
	} else {
		for _, id := range miniGameHub[config.HubID].games {
			if miniGames[id].Type == miniGameTypeShrineShips {
				if times, err = tx.shrineCardsSent(miniGames[id]); err != nil {
					return data, err
				}
			}
		}
	}
	data.Count, data.CountDay = times*config.shrineVisits(), 0
	return data, nil
}

// shrineOperation is CS_11202 cmd 1: the prize of the seven wishes.
func (game *Game) shrineOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if state.Data1 != 0 {
			return errShrineTaken
		}
		days := shrineDaysOf(config)
		if activityDayIndex(config, now) < days || int(state.Data2) < days {
			return errShrineEarly
		}
		prize := shrinePrizes[config.ID]
		if prize == 0 { // not taken as given: it could never be claimed again
			return errShrinePrize
		}
		drops := configDrops([][]uint32{{dropTypeItem, prize, 1}})
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		state.Data1 = 1
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		reply.AwardList = drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// shrineBlessing grants a wish's blessing: the commander's
// shrine sends {game, 2, the blessing chosen} and the shipgirls' {game, 2,
// the card's blessing, slot, card}, both a buff of the game's config_data[2]
// (ShrineView / Shrine2022View: ShrineBuffView and Shrine2022SelectShipView);
// the client shows it from the player's buff_list
// (BuffHelper.GetBuffsForMainUI, MG_TYPE_3 / MG_TYPE_5), which SC_11015
// updates. It lasts its max_time (a day for the dorm_exp blessings 61/62,
// 66/67, 76/77), the same blessing again starting it over, and one at a time
// for each game: "if you activate a new blessing while another one is still
// active, it will be replaced by the new one" (EN wiki, Naval Base New Year
// Festival), and the client shows the first of its game's it finds.
func (tx *Tx) shrineBlessing(game miniGameConfig, args []uint32, now time.Time) error {
	if len(args) < 3 || !slices.Contains(game.shrineBuffs, args[2]) {
		return nil
	}
	if err := tx.secretaryAffinity(now); err != nil { // the time before the blessing, without it (affinity.go)
		return err
	}
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return err
	}
	for _, other := range game.shrineBuffs {
		if other == args[2] || int64(stored[other]) < now.Unix() {
			continue
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, playerBuffStore, playerBuffList, other, uint32(now.Unix()-1)); err != nil {
			return err
		}
	}
	seconds := benefitBuffs()[args[2]].maxTime
	if seconds <= 0 {
		seconds = 86400
	}
	return tx.addPlayerBuff(args[2], seconds, now)
}
