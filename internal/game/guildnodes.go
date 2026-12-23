package game

// motor: whether a node of a guild mission succeeds. It is drawn, with a chance
// that depends on how many ships the members have on the mission (CN wiki, 大舰队:
// 节点的成功率受所有成员派遣的角色数量影响), and at most guildset node_ratio_max: 95 %.
//
// No source has the chance. In recordings of the official game two guilds of one,
// which send two fleets of four ships to a mission, had 5 of 13 nodes succeed:
// 5 % a ship gives 40 % to those eight, and 95 % from nineteen on. The missions
// were all graded B, and one with an A wouldn't be told apart by it.

import "math/rand/v2"

// guildNodeShipChance is what each ship adds, in 1/10000.
const guildNodeShipChance = 500

// guildNodeChance is the chance a node succeeds with that many ships on its
// mission, in 1/10000.
func guildNodeChance(ships int) uint32 {
	return min(uint32(ships)*guildNodeShipChance, guildNodeRatioMax)
}

// guildNodeRoll tells whether a chance (in 1/10000) comes up (the tests decide).
var guildNodeRoll = func(chance uint32) bool { return rand.Uint32N(10000) < chance }
