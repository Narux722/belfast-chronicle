package game

// The coastal guns of Stars of the Shimmering Fjord, and the dockyard of the SP
// stage of Ashen Simulacrum: the land bases (land_based) that act on the player's
// fleets.
//
// "Coastal Artillery" [W EN: Stars of the Shimmering Fjord § Maps; medium]:
//
//   - each gun has a range, "marked by red squares": the cells to the side its
//     land_based_template function_args say, rows and columns [client: model/vo/
//     chapterleveldata.lua getCoastalGunArea]. The game's paths don't go through
//     them: a fleet that gets into one ends its move there [client: the same,
//     calcWalkableCells, FindPath];
//   - "when your surface fleet enters the Coastal Artillery's range": its ships
//     "take ~3% damage", its "map movement is reduced by 1 (to a minimum of 1)" and
//     "an additional enemy fleet is spawned (up to a map-dependent limit)". The
//     client takes the step off by itself with the gun's act on the fleet's cell,
//     which brings the new fleet, and reads it from move_step_down at the next login
//     [client: view/level/chapteractions/chapteraiaction.lua applyToCoastalGun,
//     model/vo/chaptercell/chapterfleet.lua getSpeed];
//   - guns "are destroyed by moving a surface fleet to a square adjacent to them;
//     note that if this is also in the Coastal Artillery's attack range, the Coastal
//     Artillery will fire before it is destroyed": an act of the fleet's on the gun's
//     cell [client: fleetaiaction.lua];
//   - there are none in Clearing Mode: chapter_template_loop's land_based is empty.
//
// A dockyard mends the ships of a fleet on it [W JP: イベント87, 「ドック」, "it
// restores the durability"], function_args' first of their HP, and then needs as
// many turns as the second one: item_data is twice the turn it is ready at, as an
// anti-air gun's [client: view/level/cell/attachmentlbdockcell.lua, applyToDock].
//
// Inferred: that the limit of the fleets a gun brings is the cells of the map its
// enemies come out on, and that they are drawn as a wave's; that the guns, like the
// other harms of a map, leave a ship with 1 HP rather than sink her; and that a
// dockyard with nobody to mend waits.

import (
	"math/rand/v2"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	landBaseCoastalGun = 1 // land_based_template.type, ChapterConst.LBCoastalGun
	landBaseDock       = 3 // ChapterConst.LBDock

	coastalGunDamage = fullHP * 3 / 100
)

// landBasesOf are the land bases of a type that still stand.
func (session *chapterSession) landBasesOf(kind uint32) []*protobuf.CHAPTERCELLINFO_P13 {
	if len(session.template.landBases) == 0 {
		return nil
	}
	var bases []*protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() == attachLandBase && cell.GetItemFlag() != cellFlagDisabled && landBases()[cell.GetItemId()].Type == kind {
			bases = append(bases, cell)
		}
	}
	return bases
}

// gunReach are the cells a coastal gun fires on.
func gunReach(gun *protobuf.CHAPTERCELLINFO_P13) [][2]uint32 {
	args := landBases()[gun.GetItemId()].Args
	if len(args) < 2 {
		return nil
	}
	side := func(arg, step int32) int32 { return max(min(arg, step), -step) }
	var cells [][2]uint32
	for step := int32(1); step <= max(args[0], -args[0], args[1], -args[1]); step++ {
		row, column := int32(gun.GetPos().GetRow())+side(args[0], step), int32(gun.GetPos().GetColumn())+side(args[1], step)
		if row >= 0 && column >= 0 {
			cells = append(cells, [2]uint32{uint32(row), uint32(column)})
		}
	}
	return cells
}

// underGuns are the cells the coastal guns still standing fire on.
func (session *chapterSession) underGuns() map[[2]uint32]bool {
	cells := map[[2]uint32]bool{}
	for _, gun := range session.landBasesOf(landBaseCoastalGun) {
		for _, cell := range gunReach(gun) {
			cells[cell] = true
		}
	}
	return cells
}

// meetLandBases has the land bases act as a fleet ends its move: the coastal guns
// that reach it fire, the ones next to it are destroyed, and the dockyards mend.
func (session *chapterSession) meetLandBases(group *protobuf.GROUPINCHAPTER_P13, reply *protobuf.SC_13104) {
	at := [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}
	guns := session.landBasesOf(landBaseCoastalGun)
	hurt := false
	for _, gun := range guns {
		if slices.Contains(gunReach(gun), at) {
			reply.AiActList = append(reply.AiActList, session.shell(group, gun))
			hurt = true
		}
	}
	if hurt {
		for _, ship := range group.GetShipList() {
			reply.ShipUpdate = append(reply.ShipUpdate, &protobuf.SHIPINCHAPTER_P13{Id: ship.Id, HpRant: ship.HpRant})
		}
	}
	for _, gun := range guns {
		if absDiff(gun.GetPos().GetRow(), at[0])+absDiff(gun.GetPos().GetColumn(), at[1]) != 1 {
			continue
		}
		gun.ItemFlag = proto.Uint32(cellFlagDisabled)
		reply.FleetActList = append(reply.FleetActList, &protobuf.AI_ACT_P13{
			AiPos:     proto.CloneOf(group.GetPos()),
			TargetPos: proto.CloneOf(gun.GetPos()),
			MapUpdate: []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(gun)},
		})
	}
	reply.AiActList = append(reply.AiActList, session.mendInDocks()...)
}

// shell has a coastal gun fire on a fleet: its act.
func (session *chapterSession) shell(group *protobuf.GROUPINCHAPTER_P13, gun *protobuf.CHAPTERCELLINFO_P13) *protobuf.AI_ACT_P13 {
	for _, ship := range group.GetShipList() {
		if ship.GetHpRant() > 0 {
			ship.HpRant = proto.Uint32(max(ship.GetHpRant(), coastalGunDamage+1) - coastalGunDamage)
		}
	}
	group.MoveStepDown = proto.Uint32(group.GetMoveStepDown() + 1)
	act := &protobuf.AI_ACT_P13{AiPos: proto.CloneOf(gun.GetPos()), TargetPos: proto.CloneOf(group.GetPos())}
	free := session.freeCells(gridEnemy)
	pick := weightedPick(rand.Uint32N, session.template.enemies, func(enemy weightedExpedition) uint32 { return enemy.weight })
	if len(free) == 0 || pick < 0 {
		return act
	}
	if fleet := session.putFleet(free[0], session.template.enemies[pick].id); fleet != nil {
		act.MapUpdate = append(act.MapUpdate, proto.CloneOf(fleet))
	}
	return act
}

// mendInDocks has the dockyards that are ready mend the fleets on them.
func (session *chapterSession) mendInDocks() []*protobuf.AI_ACT_P13 {
	var acts []*protobuf.AI_ACT_P13
	turn := session.info.GetRound() / 2 // getRoundNum
	for _, dock := range session.landBasesOf(landBaseDock) {
		base := landBases()[dock.GetItemId()]
		at := slices.IndexFunc(session.info.GetMainGroupList(), func(group *protobuf.GROUPINCHAPTER_P13) bool {
			return group.GetPos().GetRow() == dock.GetPos().GetRow() && group.GetPos().GetColumn() == dock.GetPos().GetColumn()
		})
		if at < 0 || turn < (dock.GetItemData()+1)/2 {
			continue
		}
		act := &protobuf.AI_ACT_P13{AiPos: proto.CloneOf(dock.GetPos()), TargetPos: proto.CloneOf(dock.GetPos())}
		for _, ship := range session.info.GetMainGroupList()[at].GetShipList() {
			if hp := ship.GetHpRant(); hp > 0 && hp < fullHP {
				ship.HpRant = proto.Uint32(min(hp+base.arg(0), fullHP))
				act.ShipUpdate = append(act.ShipUpdate, proto.CloneOf(ship))
			}
		}
		if len(act.ShipUpdate) == 0 {
			continue
		}
		dock.ItemData = proto.Uint32(2 * (turn + base.arg(1)))
		act.MapUpdate = []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(dock)}
		acts = append(acts, act)
	}
	return acts
}
