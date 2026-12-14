package game

// What a whirlwind does to a fleet that stops on it, and where there can be one.

import "slices"

// windPath are the cells a wind takes a fleet over: it jumps as far as the
// wind is strong, over whatever is on the way (wiki JP セイレーン作戦/アイコン一覧
// § 竜巻: "踏むと矢印の方向にジャンプする。強さが三段階あり、ジャンプする距離が
// 異なる"; the 90 winds of the templates all end on a cell a fleet can stop on,
// 16 of them over rocks: 860's only one, from (12, 6) to (12, 2)). When it
// can't stop there (another fleet, what was put there since), on the last cell
// before it where it can.
func (m *worldMap) windPath(land worldLand, fleets []*worldFleet, self *worldFleet) [][2]uint32 {
	template := worldTemplates[m.TemplateID]
	var path, reached [][2]uint32
	cell := [2]uint32{land.Row, land.Column}
	for range max(land.Distance, 1) {
		next, ok := worldNeighbour(cell, [2]int{int(land.DirRow), int(land.DirColumn)})
		if !ok || !template.hasCell(next[0], next[1]) {
			break
		}
		path, cell = append(path, next), next
		if template.isWalkable(next[0], next[1]) && m.stayPoint(next, fleets, self) {
			reached = slices.Clone(path)
		}
	}
	return reached
}

// calmWinds takes away the winds over what a fleet has to stand on, and says
// which cells they were on. The client gives the map its turn as soon as a move
// ends, before anything on the cell runs (WSCommand:OpInteractive asks for the
// round first), so the wind takes the fleet away from what it came for, every
// time: a Promoted "Pawn" under the weather that another one left was never
// fought, and the client's automatic search went back to it for good. Only the
// events of the Explorable, Safe and Obscured Zones put winds at random; the
// ones of the other maps are the tables' own.
func (m *worldMap) calmWinds() [][2]uint32 {
	switch worldZones[m.RandomID] {
	case worldZoneExplorable, worldZoneSafe, worldZoneObscured:
	default:
		return nil
	}
	var calm [][2]uint32
	m.Lands = slices.DeleteFunc(m.Lands, func(land worldLand) bool {
		cell := [2]uint32{land.Row, land.Column}
		if land.Type != worldTerrainWind || !m.hasErrand(cell) {
			return false
		}
		calm = append(calm, cell)
		return true
	})
	return calm
}

// calmWinds is the map's, telling the client of the cells it changed.
func (op *worldOp) calmWinds() {
	for _, cell := range op.m.calmWinds() {
		if !slices.Contains(op.lands, cell) {
			op.lands = append(op.lands, cell)
		}
	}
}

// hasErrand tells whether there is something on a cell for a fleet that stops
// there: an enemy, a box, or an event that one fleet runs by standing on it.
func (m *worldMap) hasErrand(cell [2]uint32) bool {
	return slices.ContainsFunc(m.cellAttachments(cell[0], cell[1]), func(a *worldAttachment) bool {
		switch a.Type {
		case worldAttachEnemy, worldAttachBoss, worldAttachEnemyAI, worldAttachBox:
			return a.alive()
		case worldAttachEvent:
			if !a.alive() || len(a.Effects) == 0 || !a.allows(worldObstacleArrive) {
				return false
			}
			next := worldEffects[a.Effects[0]]
			return next.AutoActivate == 0 && next.EffectiveNum <= 1
		}
		return false
	})
}
