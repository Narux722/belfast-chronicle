package game

// What a whirlwind does to a fleet that stops on it.

import "slices"

// windPath are the cells a wind takes a fleet over: it jumps as far as the
// wind is strong, over whatever is on the way (wiki JP セイレーン作戦/アイコン一覧
// § 竜巻: "踏むと矢印の方向にジャンプする。強さが三段階あり、ジャンプする距離が
// 異なる"; the 90 winds of the templates all end on a cell a fleet can stop on,
// 16 of them over rocks: 860's only one, from (12, 6) to (12, 2)). When it
// can't stop there (another fleet, what was put there since), on the last cell
// before it where it can.
func (op *worldOp) windPath(fleet *worldFleet, land worldLand) [][2]uint32 {
	template := worldTemplates[op.m.TemplateID]
	var path, reached [][2]uint32
	cell := fleetCell(fleet)
	for range max(land.Distance, 1) {
		next, ok := worldNeighbour(cell, [2]int{int(land.DirRow), int(land.DirColumn)})
		if !ok || !template.hasCell(next[0], next[1]) {
			break
		}
		path, cell = append(path, next), next
		if template.isWalkable(next[0], next[1]) && op.m.stayPoint(next, op.state.Fleets, fleet) {
			reached = slices.Clone(path)
		}
	}
	return reached
}
