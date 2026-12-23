package game

// motor: worldRareT4Chance is the chance, in 1/100, of the T4 part of an Obscured
// Zone's rare crates and gimmicks at corrosion h. The CN wiki (大型作战/作战
// § 隐秘海域奖励) has none at 2 and 3, one at least at 4 and two at least at 5 and
// 6, which are the rare crates the zone ends with: one in the middle-sized
// zones, two in the big ones. A players' count (金菜获取汇总计算) has 0, 0.08, 1.10,
// 2.62 and 3.41 a zone at 2 to 6, the 0.08 from the Meowfficer searches: what is
// over those crates at 5 and 6, shared among the two or three gimmicks of a big
// zone, is about one in five and one in two.
func worldRareT4Chance(branch, h uint32) uint32 {
	switch {
	case branch == worldBranchRareCrate && h >= 4:
		return worldLootPercent
	case branch == worldBranchRare && h == 5:
		return 20
	case branch == worldBranchRare && h >= 6:
		return 50
	}
	return 0
}
