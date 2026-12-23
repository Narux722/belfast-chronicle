package game

// The hazardous zone of Tower of Transcendence, "Ground Zero Protocol": the last
// stage of its second part, normal and hard, on a first clear.
//
// It comes in from the left, a column at a time [the official notes, CN
// 2021-12-29: "a danger zone that grows with the turns; as a move ends the
// fleets in it take damage once", and not in Clearing Mode; W EN: "Every
// second movement a column at the left side of the map is filled up"]. The
// events of the stage are its columns, "map_flag", a rectangle of cells and
// their flag, 5 (FlagPoison), and round_gametip, the turn whose end the client
// warns at that it grows, 2, 4, 6... The warning is for what comes next [W JP:
// "right before it comes out there is a notice... so get out of its way"]: the
// column comes with the move after it, the 3rd, the 5th... (map_events.json).
//
// The client draws the zone from the cells' flags and plays the harm from an
// act of the fleet's, act_type 1 (ActType_Poison), in fleet_act_list [client:
// view/battle/levelmediator2.lua playAIActions]; it takes the ships' HP from
// it only with a target_pos [client: view/level/chapteractions/
// fleetaiaction.lua applyToFleet].
//
// It takes a proportion of the HP [W JP: 割合ダメージ], 3% each time: in a
// recording of the official game's B3 the six bars of a fleet that stays in the
// zone go down as one, from full to 88% and with the next move to 85%.
//
// Inferred: that it leaves a ship with 1 HP rather than sink her, as a missile
// does (chaptermissiles.go).

import (
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	flagHazard    = 5 // ChapterConst.FlagPoison
	actTypeHazard = 1 // ChapterConst.ActType_Poison
	hazardDamage  = fullHP * 3 / 100
)

// eventFlag is a "map_flag" effect, [row, column, row, column, flag]: the flag
// of the cells between two corners.
type eventFlag struct {
	from, to [2]uint32
	flag     uint32
}

// flagCells puts a flag on the cells of an event's.
func (session *chapterSession) flagCells(rule eventFlag) {
	for _, grid := range session.template.grids {
		if grid.row < rule.from[0] || grid.row > rule.to[0] || grid.column < rule.from[1] || grid.column > rule.to[1] {
			continue
		}
		if flags := session.cellFlags(grid.row, grid.column); !slices.Contains(flags.GetFlagList(), rule.flag) {
			flags.FlagList = append(flags.FlagList, rule.flag)
			session.newWeather = append(session.newWeather, flags)
		}
	}
}

// inHazard is whether (row, column) is in the zone.
func (session *chapterSession) inHazard(row, column uint32) bool {
	return slices.ContainsFunc(session.info.GetCellFlagList(), func(flags *protobuf.CELLFLAG) bool {
		return flags.GetPos().GetRow() == row && flags.GetPos().GetColumn() == column && slices.Contains(flags.GetFlagList(), flagHazard)
	})
}

// hurtInHazard harms the player's fleets that are in the zone as a move ends.
func (session *chapterSession) hurtInHazard() []*protobuf.AI_ACT_P13 {
	var acts []*protobuf.AI_ACT_P13
	for _, group := range session.info.GetMainGroupList() {
		if !session.inHazard(group.GetPos().GetRow(), group.GetPos().GetColumn()) {
			continue
		}
		act := &protobuf.AI_ACT_P13{ActType: proto.Uint32(actTypeHazard), AiPos: proto.CloneOf(group.GetPos()), TargetPos: proto.CloneOf(group.GetPos())}
		for _, ship := range group.GetShipList() {
			if ship.GetHpRant() == 0 {
				continue
			}
			ship.HpRant = proto.Uint32(max(ship.GetHpRant(), hazardDamage+1) - hazardDamage)
			act.ShipUpdate = append(act.ShipUpdate, proto.CloneOf(ship))
		}
		if len(act.ShipUpdate) > 0 {
			acts = append(acts, act)
		}
	}
	return acts
}
