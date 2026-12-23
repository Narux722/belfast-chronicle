package game

import (
	"encoding/json"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// What a won Daily Raid gives besides its items.
//
// Coins: the client's award_display names them with a word ("Few",
// "Numerous"), never a number. The EN wiki's Daily Raid tables give about
// how many by the stage's level: Escort, Advance and Fierce Assault about
// 800 at level 10 up to 1300 at level 95, Supply Line Disruption about 200
// at level 55 up to 350 at levels 75 and 95, Tactical Training about 300
// and 350, Module Development about 170 and 350 (weak: rounded amounts;
// the CN wiki's words come in the same order). Deduced: Supply Line
// Disruption's levels 35 and 45, which the wiki leaves blank, as its
// steps go (100, 150), and a tenth either way around each amount. The EN
// wiki: a Quick Battle gives "all items and gold you would normally
// receive per run".
//
// Commander EXP: battle_cost_template[2] (the daily system) has
// user_exp_award 1, so a won raid gives the commander EXP: 60 with an S for
// a fleet of any size (EN wiki, Experience; JP wiki, 指揮官), the rank and the
// level gap counting as in a campaign battle (playerBattleExpExt). The CN and
// JP wikis: a Quick Battle gives none.

// itemCoinsDisplay is the "Coins" placeholder of award_display
// (item_virtual_data_statistics 59001).
const itemCoinsDisplay = 59001

// dailyRaidCoins are the coins of a raid's stages by the level they open
// at, by raid (expedition_daily_template id).
var dailyRaidCoins = map[uint32]map[uint32]uint32{
	201: {10: 800, 25: 900, 35: 1000, 50: 1100, 70: 1200, 95: 1300},
	301: {10: 800, 25: 900, 35: 1000, 50: 1100, 70: 1200, 95: 1300},
	401: {10: 800, 25: 900, 35: 1000, 50: 1100, 70: 1200, 95: 1300},
	501: {35: 100, 45: 150, 55: 200, 65: 250, 75: 350, 95: 350},
	601: {60: 300, 100: 350},
	701: {35: 170, 75: 350},
}

// dailyStageCoins is the coins award of a stage of raid opening at level
// whose award_display entry names them with a word, false for any other
// entry.
func dailyStageCoins(raid, level uint32, entry []json.RawMessage) (dailyAward, bool) {
	var kind, id uint32
	if len(entry) < 2 || json.Unmarshal(entry[0], &kind) != nil || json.Unmarshal(entry[1], &id) != nil || kind != dropTypeItem || id != itemCoinsDisplay {
		return dailyAward{}, false
	}
	coins, ok := dailyRaidCoins[raid][level]
	if !ok {
		return dailyAward{}, false
	}
	return dailyAward{kind: dropTypeResource, id: ResourceGold, min: coins * 9 / 10, max: coins * 11 / 10}, true
}

// dailyRaidCommanderExp gives a won raid's commander EXP, with the new
// commander's rookie_battle_exp (percent). It is the same for any fleet, 60
// with an S (EN wiki, Experience), and falls with the level gap (JP wiki,
// 指揮官: 編成人数を増やしても増加しません).
func (tx *Tx) dailyRaidCommanderExp(reply *protobuf.SC_40004, expedition expeditionTemplate, score uint32, rookieBuff float64) error {
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	exp := playerBattleExpExt(expedition.Level, score, battleExp.playerRaid, commander.Level, battleExp.playerGaps, 1+rookieBuff/100)
	if exp == 0 {
		return nil
	}
	reply.PlayerExp = proto.Uint32(exp)
	return addCommanderExp(tx, exp)
}
