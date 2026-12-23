package game

// The weakness of an Abyssal Siren: from the first battle it outlives, its
// flagship takes 30 % more damage from shelling, torpedoes or airstrikes, by
// the Siren, and each one after may raise it to 50 and to 100 %. The client
// shows it in the enemy's window and on the scanner, puts it in the battle
// (WorldMapAttachment:GetBattleLuaBuffs) and plays "Weak Point Discovered" or
// "Exploited" when the zone's cell brings it (UpdateBuffList).
//
// world_expedition_data has three columns for it that the client doesn't read:
//   - weak_list, the lists of its levels (world_SLGbuff_data) to draw from,
//     with their weights in weak_weight. The Enforcers of the Abyssal Zones
//     have one list for certain; the elite of the big Obscured Zones, one with
//     80 against 20 of none;
//   - weak_upgrade, two chances in 1/10000 for the two steps between three
//     levels: 3000 for the first ones, 8000 for the second.
//
// Thirteen recordings of the official game (December 2020 to 2022, EN, JP and TW)
// say when: every Enforcer had its weakness after the first battle, and 9 of the
// 52 battles that followed at a level below the last raised it, 17 %. That is
// fewer than the column's 3000 would give (30 %: nine or less come up three times
// in a hundred), so it may not be the whole chance; it stays, being the only
// number there is. The CN wiki (大型作战, 深渊海域) has it as a chance after each
// battle, without a number.

import (
	"math/rand/v2"
	"slices"
)

// weakened are an enemy's buffs after a battle it outlived.
func (expedition worldExpedition) weakened(rng *rand.Rand, buffs []uint32) []uint32 {
	for _, levels := range expedition.WeakList {
		for i, level := range levels {
			at := slices.Index(buffs, level)
			if at < 0 {
				continue
			}
			if i+1 < len(levels) && i < len(expedition.WeakUpgrade) && rng.Uint32N(10000) < expedition.WeakUpgrade[i] {
				buffs = slices.Clone(buffs)
				buffs[at] = levels[i+1]
			}
			return buffs
		}
	}
	total := uint32(0)
	for i := range expedition.WeakList {
		if i < len(expedition.WeakWeight) {
			total += expedition.WeakWeight[i]
		}
	}
	if total == 0 {
		return buffs
	}
	roll := rng.Uint32N(total)
	for i, levels := range expedition.WeakList {
		if roll < expedition.WeakWeight[i] {
			if len(levels) > 0 {
				buffs = append(slices.Clone(buffs), levels[0])
			}
			break
		}
		roll -= expedition.WeakWeight[i]
	}
	return buffs
}
