package game

// The Missile Strike Area of Tower of Transcendence: A2 and C2 on a first
// clear, and every stage of the event in Clearing Mode.
//
// An enemy fleet is aimed at and three moves later the missile lands on the
// 3×3 around where it stood [W JP, 遡望せし虹彩の塔, 特殊兵装着弾: "3×3 cells
// around an enemy Siren fleet are aimed at and a missile lands there 3
// actions later... friend or foe (only the enemy in Clearing Mode) take
// proportional damage of 10%. The flagship fleet doesn't"; W EN: "Every 3
// movements, a targeted 3x3 area will get hit, inflicting damage on all ships
// in that area, friend or foe (excluding the Boss)... In Clearing Mode, damage
// is only afflicted to enemy fleets"]. The stage's events are its clock: the
// statuses that read "Turns until impact" 3, 2 and 1 and the event "fire"
// (chapterevents.go).
//
// The client marks the cell aimed at from its flag 12 (FlagMissleAiming) and,
// as an act of type 3 takes the flag off, plays the impact there with what
// the act changes [client: view/level/chapteractions/
// chaptermissileexplodeaction.lua, cell_flag_list, map_update, ship_update].
//
// Any fleet that stands may be aimed at, but the boss, and the next one as the
// missile lands, which is when the status goes back to 3 turns [a recording of
// C2].
//
// Inferred: that it lands after the enemies' moves; and that it
// leaves a ship with 1 HP rather than sink her, as a strike on an enemy does.

import (
	"math/rand/v2"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	flagAimed     = 12          // ChapterConst.FlagMissleAiming
	missileDamage = fullHP / 10 // 10% [W JP]
)

// hasMissiles is whether the stage's events fire missiles.
func (template *chapterTemplate) hasMissiles() bool {
	return slices.ContainsFunc(template.events, func(event *stageEvent) bool { return event.fire })
}

// aimedAt are the cells aimed at.
func (session *chapterSession) aimedAt() []*protobuf.CELLFLAG {
	var aimed []*protobuf.CELLFLAG
	for _, flags := range session.info.GetCellFlagList() {
		if slices.Contains(flags.GetFlagList(), flagAimed) {
			aimed = append(aimed, flags)
		}
	}
	return aimed
}

// aim marks the cell of a fleet of the enemy's, drawn, and tells it; nil when
// there is none to aim at. It isn't the cell the last one landed on, whose
// impact the client plays from its mark going off.
func (session *chapterSession) aim(last ...[2]uint32) *protobuf.CELLFLAG {
	var targets []*protobuf.CHAPTERCELLINFO_P13
	for _, fleet := range session.fleetsOnMap() {
		if strikable(fleet) && !slices.Contains(last, [2]uint32{fleet.GetPos().GetRow(), fleet.GetPos().GetColumn()}) {
			targets = append(targets, fleet)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	at := targets[rand.IntN(len(targets))].GetPos()
	flags := session.cellFlags(at.GetRow(), at.GetColumn())
	flags.FlagList = append(flags.FlagList, flagAimed)
	return flags
}

// fireMissile lands the missile where it was aimed at and aims the next one.
func (session *chapterSession) fireMissile() {
	var landed [][2]uint32
	var act *protobuf.AI_ACT_P13
	for _, flags := range session.aimedAt() {
		row, column := flags.GetPos().GetRow(), flags.GetPos().GetColumn()
		landed = append(landed, [2]uint32{row, column})
		flags.FlagList = slices.DeleteFunc(flags.FlagList, func(flag uint32) bool { return flag == flagAimed })
		act = &protobuf.AI_ACT_P13{AiPos: cellPos(row, column), ActType: proto.Uint32(actTypeTargetDown), CellFlagList: []*protobuf.CELLFLAG{proto.CloneOf(flags)}}
		in := func(pos *protobuf.CHAPTERCELLPOS_P13) bool {
			return absDiff(pos.GetRow(), row) <= 1 && absDiff(pos.GetColumn(), column) <= 1
		}
		for _, fleet := range session.fleetsOnMap() {
			if in(fleet.GetPos()) && strikable(fleet) {
				damageEnemy(fleet, missileDamage)
				act.MapUpdate = append(act.MapUpdate, proto.CloneOf(fleet))
			}
		}
		if session.info.GetLoopFlag() != 1 {
			for _, group := range session.info.GetMainGroupList() {
				if !in(group.GetPos()) {
					continue
				}
				for _, ship := range group.GetShipList() {
					if ship.GetHpRant() == 0 {
						continue
					}
					ship.HpRant = proto.Uint32(max(ship.GetHpRant(), missileDamage+1) - missileDamage)
					act.ShipUpdate = append(act.ShipUpdate, proto.CloneOf(ship))
				}
			}
		}
		session.newActs = append(session.newActs, act)
	}
	if next := session.aim(landed...); next != nil && act != nil {
		act.CellFlagList = append(act.CellFlagList, proto.CloneOf(next))
	} else if next != nil {
		session.newWeather = append(session.newWeather, next)
	}
}
