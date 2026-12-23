package game

// The Specialized Cores a map's boss gives. The client's tables only name the
// item; how many is the official server's, and the wikis give it:
//   - the campaign by chapter, 1 in the first to 11 in the sixteenth, and the
//     Hard maps by theirs, 5 to 10 [W EN: Shops, Specialized Core Collection
//     Plan; W JP and W CN: Prototype Shop, the same up to chapter 13 and 16;
//     W CN: each map's own page];
//   - an event's stages, and the War Archives', by their name: A 2, B 3, C 4,
//     D 6, the once a day SP 10; T1-T3 2, T4-T6 3, HT1-HT3 4, HT4-HT6 6; the
//     three stages of a small event 2, 3 and 4 [the three wikis, event by
//     event];
//   - the events with a list of their own (ownStageCores).
//
// An EX stage gives nothing (scenarioDrops), nor does a story one with no
// award list. Every way to clear a map goes through scenarioDrops: a battle,
// the auto search, the repeated sorties and the Handover; the month's cap is
// corelimit.go's.

import (
	"strings"
	"sync"
	"unicode"
)

var (
	campaignBossCores = [...]uint32{1, 1, 1, 1, 2, 2, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	hardBossCores     = [...]uint32{5, 5, 5, 5, 6, 6, 6, 7, 7, 7, 8, 8, 9, 10}
	smallEventCores   = [...]uint32{2, 3, 4}
	// by stage letter: the first half's (1 to 3), the second's
	halfEventCores = map[string][2]uint32{"T": {2, 3}, "HT": {4, 6}}
	letterCores    = map[string]uint32{"A": 2, "B": 3, "C": 4, "D": 6}
)

const (
	dailyStageCores = 10
	leastStageCores = 2 // a stage no rule names: what the first of an event gives
)

// ownStageCores are the events with their own list: the first stage's
// chapter_template id and the cores of it and the ones that follow.
var ownStageCores = map[uint32][]uint32{
	// four stages: Vacation Lane, its two sequels, Operation Convergence and
	// Virtual Tower [W EN; W JP and W CN for Vacation Lane; W CN gives the
	// last two 2, 3, 4 and 5]. Visitors from Another Dimension, of the same
	// four, has no source
	1450001: {2, 2, 3, 5}, 1540001: {2, 2, 3, 5}, 2020001: {2, 2, 3, 5},
	1670001: {2, 2, 3, 5}, 2200151: {2, 2, 3, 5}, 2200131: {2, 2, 3, 5},
	1080001: {2, 2, 3, 5}, 1630001: {2, 2, 3, 5},
	// World-Spanning Arclight [W CN]
	1590001: {2, 3, 4, 5},
	// five stages: Passionate Polaris [W CN], Universe in Unison [W JP, W CN]
	2200041: {2, 2, 3, 3, 4},
	2200071: {2, 2, 3, 3, 5},

	// No source gives the ones below: worked out from the event points each
	// stage gives (pt_drop_display), against the stages above with as many.
	//
	// five stages of 30 to 180 points, as Universe in Unison's: Heart-Linking
	// Harmony, The Ninja Scrolls, the Archipelago of Secrets, the Tower of
	// Horizons and Dangerous Inventions Incoming!
	1800001: {2, 2, 3, 3, 5}, 1770001: {2, 2, 3, 3, 5}, 1690001: {2, 2, 3, 3, 5},
	1940001: {2, 2, 3, 3, 5}, 1870001: {2, 2, 3, 3, 5},
	// the Archipelago of Secrets' hard stages (180 points, as the last of a stage D) and its
	// gathering site, and the ones of the Tower of Horizons
	1690021: {6, 6, 6, 6, 6}, 1690031: {3}, 1940021: {5, 5, 5, 5, 5},
	// three stages of 30, 70 and 150, a small event's: Whence Flowers Bear No
	// Fruit
	1840001: {2, 3, 4}, 2200201: {2, 3, 4},
	// Tempesta's six stages of 30 to 180, with no hard ones
	1760001: {2, 2, 3, 3, 4, 5}, 1860001: {2, 2, 3, 3, 4, 5}, 1970001: {2, 2, 3, 3, 4, 5}, 2070001: {2, 2, 3, 3, 4, 5},
	2200141: {2, 2, 3, 3, 4, 5}, 2200181: {2, 2, 3, 3, 4, 5}, 2200191: {2, 2, 3, 3, 4, 5},
	// three stages of 40, 60 and 80 points (what an A and two B give) and three
	// hard ones of 100, 120 and 180 (a C and two D): Interlude of Illusions,
	// Toward Tulipa's Seas, The Vagabond's Recruitment Plan and Miracle by
	// Midnight
	1820001: {2, 3, 3}, 1910001: {2, 3, 3}, 2010001: {2, 3, 3}, 2040001: {2, 3, 3}, 2200171: {2, 3, 3},
	1820021: {4, 6, 6}, 1910021: {4, 6, 6}, 2010021: {4, 6, 6}, 2040021: {4, 6, 6}, 2200174: {4, 6, 6},
}

// ownCores is ownStageCores by chapter.
var ownCores = sync.OnceValue(func() map[uint32]uint32 {
	cores := map[uint32]uint32{}
	for first, list := range ownStageCores {
		for i, n := range list {
			cores[first+uint32(i)] = n
		}
	}
	return cores
})

// bossCores is how many Specialized Cores the boss of a chapter gives.
func bossCores(template *chapterTemplate) uint32 {
	quota := chapterQuotaRules()[template.id]
	switch {
	case quota.mapType == mapTypeScenario:
		return campaignBossCores[min(max(template.mapID, 1), uint32(len(campaignBossCores)))-1]
	case quota.elite:
		return hardBossCores[min(max(hardChapters()[template.id], 1), uint32(len(hardBossCores)))-1]
	case len(template.awards) == 0:
		return 0
	}
	if n := ownCores()[template.id]; n > 0 {
		return n
	}
	if quota.count > 0 {
		return dailyStageCores
	}
	name := strings.ReplaceAll(chapterLabels()[template.id].name, ".", "")
	digits := strings.TrimLeftFunc(name, func(r rune) bool { return !unicode.IsDigit(r) })
	letters := strings.TrimSuffix(name, digits)
	place := 0
	if len(digits) == 1 {
		place = int(digits[0] - '0')
	}
	if letters == "SP" && place >= 1 && place <= len(smallEventCores) {
		return smallEventCores[place-1]
	}
	// a stage with an S more is a side one, TS2 of the second half; no source
	// gives those: their half's
	side := strings.TrimSuffix(letters, "S")
	if half, ok := halfEventCores[side]; ok {
		if side != letters && place > 1 || place > 3 {
			return half[1]
		}
		return half[0]
	}
	if n := letterCores[side]; n > 0 {
		return n
	}
	return leastStageCores
}
