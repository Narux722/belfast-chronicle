package game

import (
	"math/rand/v2"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The Clear Bonus of chapters 9 to 16 (a weak source). Beating the boss of a
// stage of chapters
// 9 to 16 in Clearing Mode adds coins to its drops; with the High-Efficiency
// plan the bonus is rolled again with the other random drops (extra_drop).
// The client has no field for it: it shows what SC_40004 brings.
//
// The amounts are the EN wiki's, measured by players [W EN: Chapter 9 …
// Chapter 16 § Oil Caps and Farming Efficiency, "Coins (clear)" / "Avg Coins
// (clear)"; débil: one wiki only]: a range drawn evenly, the one number the
// wiki gives where it gives one (12-1, 12-4, 14-x, 15-1 … 15-3; 16-x, an
// average, rounded); 15-4 gives a range and a number, the range is taken.
// The chips and parts the wiki notes from chapter 12 on ("0 or ~12 Chips")
// have no amount to draw and are left out.
var clearBonusCoins = map[uint32][2]uint32{
	901: {650, 750}, 902: {700, 750}, 903: {750, 800}, 904: {800, 900},
	1001: {1000, 1100}, 1002: {1050, 1150}, 1003: {1150, 1250}, 1004: {1200, 1300},
	1101: {1250, 1350}, 1102: {1350, 1450}, 1103: {1450, 1550}, 1104: {1550, 1650},
	1201: {1632, 1632}, 1202: {1650, 1800}, 1203: {1800, 1950}, 1204: {1974, 1974},
	1301: {1900, 2150}, 1302: {2050, 2250}, 1303: {2200, 2400}, 1304: {2650, 2900},
	1401: {2112, 2112}, 1402: {2250, 2250}, 1403: {2377, 2377}, 1404: {2930, 2930},
	1501: {2168, 2168}, 1502: {2320, 2320}, 1503: {2470, 2470}, 1504: {2852, 3097},
	1601: {2310, 2310}, 1602: {2470, 2470}, 1603: {2270, 2270}, 1604: {2040, 2040},
}

// clearBonus is the coins beating expedition adds in session: the stage's
// Clear Bonus for its boss in Clearing Mode, none otherwise.
func clearBonus(session *chapterSession, expedition expeditionTemplate) []*protobuf.DROPINFO {
	coins, ok := clearBonusCoins[session.template.id]
	if !ok || !session.loopMode() || !expedition.isBoss() {
		return nil
	}
	amount := coins[0]
	if coins[1] > coins[0] {
		amount += rand.Uint32N(coins[1] - coins[0] + 1)
	}
	return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, amount)}
}
