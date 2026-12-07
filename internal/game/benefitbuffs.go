package game

// The benefit buffs the official server applies itself (motor, 2026-12-06,
// buff audit: "que todos apliquen sus efectos"). benefit_buff_template's
// types the client only shows (BuffUsageConst names them, no client code
// reads their effect) are the server's to apply; belfast read dorm_exp,
// dorm_energy, more_oil, chapter_up, extra_drop, skill_learn_time and
// character_strengthen_exp, not:
//   - ship_battle_exp: "Earn N% bonus Ship EXP" (the buildings of Manjuu
//     Campus: "Campaign/Event/Raid XP 3% / 4% / 5%", wiki EN; the PT buffs of
//     the idol pages), benefit_effect in percent;
//   - ship_battle_intimacy: "Increases the Affinity your ships earn from
//     battles" (Port Soirée, the cores of r09); every row has
//     benefit_effect 1 and no source says how much: deduced as +100 %
//     (1 × the win's gain), as the High-Efficiency Combat Logistics Plan
//     doubles it (CN wiki, 好感度), added to that plan's rate.
//   - skill_learncost_up: "Leveling skills in the Tactical Class takes N%
//     less time" (benefit_effect N × 100: 300 is 3 %), applied when a
//     lesson starts.
// A buff is active as the client has it (BuffHelper.GetBenefitTypeBuffs):
// the player's until their timestamp and those of the running activities
// (activityBuffIDs) whose benefit_condition holds (benefitConditionHolds),
// a "chapter" one only in its chapters (ActivityBuff:checkChaper).

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	benefitShipBattleExp       = "ship_battle_exp"
	benefitSkillLearnCostUp    = "skill_learncost_up"
	benefitShipBattleIntimacy  = "ship_battle_intimacy"
	benefitConditionChapterKey = "chapter"
)

// benefitInChapter is ActivityBuff:checkChaper: a buff without a "chapter"
// condition counts everywhere, one with it only in its chapters.
func benefitInChapter(raw json.RawMessage, chapter uint32) bool {
	var parts []json.RawMessage
	var kind string
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 2 || json.Unmarshal(parts[0], &kind) != nil || kind != benefitConditionChapterKey {
		return true
	}
	var chapters []uint32
	if json.Unmarshal(parts[1], &chapters) != nil {
		return false
	}
	return slices.Contains(chapters, chapter)
}

// resourceMap is the commander's player resources, by id.
func resourceMap(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]uint32, error) {
	rows, err := queries.ListResources(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	out := make(map[uint32]uint32, len(rows))
	for _, row := range rows {
		out[row.ResourceID] = row.Amount
	}
	return out, nil
}
