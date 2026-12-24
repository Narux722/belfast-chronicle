package game

// motor: the Ally Support gauges of World-Spanning Arclight's maps (the
// SSSS collab, r01's rerun).
//
// What the client fixes [client: view/level/levelstagessssfeverpanel.lua]:
// two gauges, the Kaiju one full after stepCount (10) moves of the fleets
// (the chapter's moveStep) and the squad one after enemyCount (4) defeated
// enemies (defeatEnemies); in Clearing Mode (isLoop) both start full; the
// panel takes its icons from the chapter's buff_list, among five groups of
// strategies whose first is the group's "Flag" (9401 Rikka, 9421 Yume,
// 9441 the third pilot; 9461 and 9481 the Kaiju; strategy_data_template),
// the rest "Support barrage LV1-LV5"; it is hidden on T1 and EX. Which
// group a map uses is its chapter_strategy (T2 9406 and 9466, T3 9429 and
// 9469, T4 9452 and 9492, SP all five at LV5); the TSS maps' strategy is the
// flags themselves. The EN wiki (World-Spanning Arclight, Ally Support):
// "Mecha Support: Defeat 4 nodes… Kaiju support: Move 10 spaces… for all
// remaining battles in the sortie the buffs are applied"; "Clearing mode
// activates supports from the start".
//
// So a map's flags go into its buff_list once their gauge is full (from
// the start in Clearing Mode, or when its strategy holds the flag itself),
// which also counts the wins for "Achieve 60 victories with the Ally
// Support Gauge maxed" (18981: sub_type 13, target the five flags,
// buffWinEvents). On SP the strategies hold all five, and its events
// (map_event_template 583, 585, 568 and 569) draw one of the three pilots and
// one of the two Kaiju for the sortie.
//
// The events of the maps also give the statuses the client explains it with
// (22 "Mecha support gauge is full!", 24 the Kaiju's; chapterevents.go).

import (
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
)

const (
	ssssSteps   = 10 // LevelStageSSSSFeverPanel.stepCount
	ssssEnemies = 4  // LevelStageSSSSFeverPanel.enemyCount
)

// the panel's strategy groups, each led by its flag
var (
	ssssSquadGroups = [][]uint32{
		{9401, 9403, 9406, 9409, 9412, 9415},
		{9421, 9423, 9426, 9429, 9432, 9435},
		{9441, 9443, 9446, 9449, 9452, 9455},
	}
	ssssKaijuGroups = [][]uint32{
		{9461, 9463, 9466, 9469, 9472, 9475},
		{9481, 9483, 9486, 9489, 9492, 9495},
	}
)

// ssssStrategies are chapter_template's chapter_strategy of the chapters
// holding a gauge strategy.
var ssssStrategies = sync.OnceValue(func() map[uint32][]uint32 {
	chapters := map[uint32][]uint32{}
	rows, err := gamedata.Table[struct {
		Strategy []uint32 `json:"chapter_strategy"`
	}]("chapter_template")
	if err != nil {
		return chapters
	}
	for id, row := range rows {
		for _, group := range slices.Concat(ssssSquadGroups, ssssKaijuGroups) {
			if slices.ContainsFunc(row.Strategy, func(buff uint32) bool { return slices.Contains(group, buff) }) {
				chapters[id] = row.Strategy
				break
			}
		}
	}
	return chapters
})

// ssssFlags are the flags of strategy's groups among groups: each with
// whether the strategy holds the flag itself.
func ssssFlags(strategy []uint32, groups [][]uint32) (flags []uint32, own []bool) {
	for _, group := range groups {
		if slices.ContainsFunc(strategy, func(buff uint32) bool { return slices.Contains(group, buff) }) {
			flags = append(flags, group[0])
			own = append(own, slices.Contains(strategy, group[0]))
		}
	}
	return flags, own
}

// fillSupportGauges adds a gauge map's flags to its buff_list once their
// gauge is full; it tells whether it added any.
func (session *chapterSession) fillSupportGauges() bool {
	strategy, ok := ssssStrategies()[session.template.id]
	if !ok {
		return false
	}
	loop := session.info.GetLoopFlag() == 1
	added := false
	add := func(groups [][]uint32, full bool) {
		flags, own := ssssFlags(strategy, groups)
		if len(flags) > 1 { // SP's: one of them for the whole sortie
			if !full || slices.ContainsFunc(flags, func(flag uint32) bool { return slices.Contains(session.info.GetBuffList(), flag) }) {
				return
			}
			at := rand.IntN(len(flags))
			flags, own = flags[at:at+1], own[at:at+1]
		}
		for i, flag := range flags {
			if (full || own[i]) && !slices.Contains(session.info.GetBuffList(), flag) {
				session.info.BuffList = append(session.info.BuffList, flag)
				added = true
			}
		}
	}
	add(ssssSquadGroups, loop || session.info.GetKillCount() >= ssssEnemies)
	add(ssssKaijuGroups, loop || session.info.GetMoveStepCount() >= ssssSteps)
	return added
}
