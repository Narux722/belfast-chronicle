package game

// motor: the drops of a battle's branch in an event that has no battle.
//
// 10003, the branch of the promoted "Pawns" once beaten, gives nothing by
// itself, since their battle does (worldEventLoot). Two events that are put on
// the maps end on it without a battle, and it is all they give:
//
//   - 1110, the Siren Data Logging Tower destroyed: the second way to use one.
//     The EN wiki has it give Operation Supply Coins, Special Item Tokens and
//     sometimes Action Point refills, the JP one items and, with some chance, a
//     refill, the small or the medium one only;
//   - 5902, the one of the five drifting supplies a scan tells apart as
//     valuable: META Coordinates (EN wiki).
//
// No source has the amounts. They are a special container's
// (worldBranchContainer), with a refill in one of every four towers.

const (
	worldEventTowerDestroyed = 1110
	worldEventDriftValuables = 5902

	worldItemRefillSmall  = 251 // Action Point Refill (S)
	worldItemRefillMedium = 252 // Action Point Refill (M)
)

// deviceAwards gives what event ev drops when it is one of those.
func (op *worldOp) deviceAwards(ev *worldAttachment, drop uint32) {
	source, ok := worldDropSources[drop]
	if !ok || source.branch != worldBranchPromoted {
		return
	}
	h := worldHazard(source.difficulty)
	lo, hi := spread(worldNodeCoins[h])
	loot := []worldLoot{
		{dropTypeWorldItem, worldItemCoins, lo, hi, 0},
		{dropTypeWorldItem, worldItemTokens, 2 * h, 4 * h, 0},
	}
	switch ev.ID {
	case worldEventTowerDestroyed:
		loot = append(loot, worldLoot{dropTypeWorldItem, worldItemRefillSmall, 1, 1, 15},
			worldLoot{dropTypeWorldItem, worldItemRefillMedium, 1, 1, 10})
	case worldEventDriftValuables:
		loot = append(loot, worldLoot{dropTypeVItem, vitemMetaCoords, worldNodeMeta[h], worldNodeMeta[h], 0})
	default:
		return
	}
	op.drops = append(op.drops, worldEventDropsExt(op.rng, rollWorldLoot(op.rng, loot), drop, source.difficulty)...) // an extension point (motor_ext.go)
}
