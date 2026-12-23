package game

// The commander's EXP in Operation Siren, and the level its enemies have.
//
// The EXP is a campaign battle's (playerBattleExpBase), with three differences
// (the first two, CN wiki, 升级经验: since 25 December 2020):
//   - the cuts by level gap come at 30 and 60 levels, not at 20 and 40 (the EN
//     wiki, Experience, has the same "31-60 and 61+");
//   - the enemy says how much of it it gives, world_expedition_data
//     exp_player in 1/10000: 8000 the common fleets (the wiki: 0.8 times),
//     10000 the humanoid Sirens, 0 the reinforcements and the elite of the
//     Obscured Zones, "the blue ones". The three amounts are the table's, row
//     by row as the wiki tells them apart;
//   - it goes to the nearest whole number, and not down: a recording of the
//     official game shows 48 and 24 for a common fleet's 47.52 and 23.76, and
//     59 and 87 for a boss's 59.4 and 87.48.
//
// An enemy whose expedition has difficulty 4 (BattleConst.Difficulty.WORLD) is
// not fought at the level of its row, 115 for most, but at the zone's plus 0 to
// 8 by its type: what the client shows on the map and in the battle
// (WorldConst.WorldLevelCorrect, BattleMediator WorldLevel).

import "encoding/json"

// expeditionDifficultyWorld is BattleConst.Difficulty.WORLD.
const expeditionDifficultyWorld = 4

// worldLevelCorrect is an entry of gameset world_expedition_level: {{types},
// levels over the zone's}.
type worldLevelCorrect struct {
	types  []uint32
	levels uint32
}

func (c *worldLevelCorrect) UnmarshalJSON(raw []byte) error {
	return json.Unmarshal(raw, &[2]any{&c.types, &c.levels})
}

// worldEnemyLevel is the level an expedition is fought at in a zone
// (WorldBossInformationLayer:GetEnemyLevel).
func worldEnemyLevel(zone *worldTemplate, expedition expeditionTemplate) uint32 {
	if expedition.Difficulty != expeditionDifficultyWorld {
		return expedition.Level
	}
	level := zone.ExpeditionLevel
	for _, correct := range worldOpSettings.levelCorrect {
		for _, kind := range correct.types {
			if kind == expedition.Type {
				level += correct.levels
			}
		}
	}
	return max(level, 1)
}

// worldCommanderExp is the commander's EXP of a battle won against an enemy
// of that level in Operation Siren.
func worldCommanderExp(enemy, enemyLevel, score, ships, commanderLevel uint32) uint32 {
	part := worldExpeditions[enemy].ExpPlayer
	if part == 0 {
		return 0
	}
	return playerBattleExpExt(enemyLevel, score, battleExpOfFleet(ships), commanderLevel, battleExp.sirenGaps, float64(part)/10000) // motor: an extension point (motor_ext.go)
}
