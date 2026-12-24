package game

// The marked cells of the collaborations with Kizuna AI and with hololive: a
// "map_flag" of theirs is a warning on one cell, and ambush_ratio_extra what
// it does to a fleet that comes through it.
//
//   - 4 (FlagBanaiAirStrike), SP4 of Virtual Connection Synchronicity: "the
//     WARNING! tiles, which will stop your movement and have air strikes attack
//     your fleet" [W EN]. The box it leaves under the fleet is 6001, type 8.
//   - 10 (FlagLava), hololive's: "Entering red zones may result in lava
//     damage!" [W EN], "going to a lava zone or through it, damage with some
//     probability" [W CN, the notes of 2019-11-27]. The box is 6002, type 9.
//   - 9 (FlagNightmare), hololive's: "When night falls, certain zones become
//     more dangerous and you will come under enemy attack; when the sun rises,
//     the risk of ambush in the marked areas disappears" [W EN]; the client
//     draws them with StatusNight (4) and hides them with StatusDay (3)
//     [client: view/level/levelgrid.lua].
//
// The client gives each cell its rate: all the cells of those stages have
// -20000 in ambush_ratio_extra and the marked ones, 30000 or more the ambushes
// and the alarms, which never fail, and 26000 or 23000 the lava, over half and
// about a third. The stages have is_ambush and is_air_attack 0: nothing else
// springs on them. In Clearing Mode they have no events and nothing is marked.
//
// Inferred: that a box hits as the airstrike of an encounter does (the three
// have the same effect_id), and each time a fleet comes through; an ambush
// springs once on each cell, as an encounter.

import (
	"math/rand/v2"
	"slices"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	flagAlarm     = 4  // ChapterConst.FlagBanaiAirStrike
	flagNightmare = 9  // ChapterConst.FlagNightmare
	flagLava      = 10 // ChapterConst.FlagLava

	statusNight = 4 // ChapterConst.StatusNight

	boxAlarmStrike = 8 // ChapterConst.BoxBanaiDamage
	boxLava        = 9 // ChapterConst.BoxLavaDamage
)

// markedBoxes are the boxes a marked cell leaves under a fleet
// (box_data_template), by its flag.
var markedBoxes = map[uint32]uint32{flagAlarm: 6001, flagLava: 6002}

// flagged is whether (row, column) has a flag.
func (session *chapterSession) flagged(row, column, flag uint32) bool {
	return slices.ContainsFunc(session.info.GetCellFlagList(), func(flags *protobuf.CELLFLAG) bool {
		return flags.GetPos().GetRow() == row && flags.GetPos().GetColumn() == column && slices.Contains(flags.GetFlagList(), flag)
	})
}

// springMarked is what a marked cell does to a fleet that enters it, nil when
// it does nothing.
func (session *chapterSession) springMarked(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	if len(session.info.GetCellFlagList()) == 0 {
		return nil
	}
	cell := session.cell(row, column)
	if cell == nil || cell.GetItemType() != attachNone || session.occupied(row, column) || rand.Float64() >= session.ambushRate(groupRecon{}, 0, row, column) {
		return nil
	}
	for flag, box := range markedBoxes {
		if session.flagged(row, column, flag) {
			setCell(cell, attachBox, box, cellFlagActive)
			return cell
		}
	}
	fleets := session.template.ambushes
	if len(fleets) == 0 || !session.flagged(row, column, flagNightmare) || !slices.Contains(session.info.GetExtraFlagList(), statusNight) || session.encounterCell(row, column) == nil {
		return nil
	}
	session.ambushed = append(session.ambushed, [2]uint32{row, column})
	setCell(cell, attachAmbush, fleets[rand.IntN(len(fleets))], cellFlagAmbush)
	return cell
}
