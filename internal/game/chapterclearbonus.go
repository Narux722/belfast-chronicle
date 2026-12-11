package game

import (
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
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
// (clear)"; weak: one wiki only]: a range drawn evenly, the one number the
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

// The War Archives' D maps of E.X. events have one too, in Clearing Mode
// [W EN: War Archives § Oil Caps and Farming Efficiency, "Coins (clear)"
// 600–700, 900–1000 and 1050–1150 on the first, second and third D map,
// "Upgrade Parts" 3–7, 3–8 and 3–9 "T2T3"; weak: one wiki only]. The wiki doesn't say which parts: each is a
// T2 or a T3 part of any of the five kinds, as likely (deduced).
var archiveClearBonus = map[string]struct{ coins, parts [2]uint32 }{
	"D1": {[2]uint32{600, 700}, [2]uint32{3, 7}},
	"D2": {[2]uint32{900, 1000}, [2]uint32{3, 8}},
	"D3": {[2]uint32{1050, 1150}, [2]uint32{3, 9}},
}

// clearBonusParts are the T2 and T3 upgrade parts (general, main gun,
// torpedo, anti-air gun, aircraft).
var clearBonusParts = []uint32{17002, 17003, 17012, 17013, 17022, 17023, 17032, 17033, 17042, 17043}

// archiveChapterNames is chapter_template chapter_name of the War Archives
// stages.
var archiveChapterNames = sync.OnceValue(func() map[uint32]string {
	rows, err := gamedata.Table[struct {
		Name string `json:"chapter_name"`
	}]("chapter_template")
	names := map[uint32]string{}
	if err != nil {
		logger.WithFields("ClearBonus").Warn("chapter_template: " + err.Error())
		return names
	}
	for id, row := range rows {
		if isRemasterChapter(id) {
			names[id] = row.Name
		}
	}
	return names
})

// drawBetween is a number drawn evenly in [low, high].
func drawBetween(low, high uint32) uint32 {
	if high > low {
		return low + rand.Uint32N(high-low+1)
	}
	return low
}

// clearBonus is what beating expedition adds in session: the stage's Clear
// Bonus for its boss in Clearing Mode, none otherwise.
func clearBonus(session *chapterSession, expedition expeditionTemplate) []*protobuf.DROPINFO {
	if !session.loopMode() || !expedition.isBoss() {
		return nil
	}
	if coins, ok := clearBonusCoins[session.template.id]; ok {
		return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, drawBetween(coins[0], coins[1]))}
	}
	bonus, ok := archiveClearBonus[archiveChapterNames()[session.template.id]]
	if !ok {
		return nil
	}
	drops := []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, drawBetween(bonus.coins[0], bonus.coins[1]))}
	for range drawBetween(bonus.parts[0], bonus.parts[1]) {
		drops = mergeDrop(drops, dropTypeItem, clearBonusParts[rand.IntN(len(clearBonusParts))], 1)
	}
	return drops
}
