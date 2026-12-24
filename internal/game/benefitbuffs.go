package game

// The benefit buffs the official server applies itself (engine, 2026-12-06:
// every buff applies its effect). benefit_buff_template's
// types the client only shows (BuffUsageConst names them, no client code
// reads their effect) are the server's to apply; belfast read dorm_exp,
// dorm_energy, more_oil, chapter_up, extra_drop, skill_learn_time and
// character_strengthen_exp, not:
//   - ship_battle_exp: "Earn N% bonus Ship EXP" (the buildings of Manjuu
//     Campus: "Campaign/Event/Raid XP 3% / 4% / 5%", wiki EN; the PT buffs of
//     the idol pages), benefit_effect in percent;
//   - ship_battle_intimacy: "Increases the Affinity your ships earn from
//     battles" (Port Soirée, the cores of r11); every row has
//     benefit_effect 1 and no source says how much: deduced as +100 %
//     (1 × the win's gain), as the High-Efficiency Combat Logistics Plan
//     doubles it (CN wiki, 好感度), added to that plan's rate.
//   - skill_learncost_up: "Leveling skills in the Tactical Class takes N%
//     less time" (benefit_effect N × 100: 300 is 3 %), applied when a
//     lesson starts.
//   - rookie_battle_exp: "Earn 100% bonus Commander EXP and Ship EXP from
//     Normal stages, Hard stages, Event stages, War Archives stages and
//     daily missions when you are lower than lv. 80" (ids 4 and 101, the
//     new commanders' activities; benefit_condition ["lv", "<", 80 or 100]);
//     the client only shows it in the battle result, the first it finds
//     (NewBattleResultDataExtender.GetExpBuffs): an event's and the
//     newcomers' at once are the same double, not more.
// A buff is active as the client has it (BuffHelper.GetBenefitTypeBuffs):
// the player's until their timestamp and those of the running activities
// (activityBuffIDs) whose benefit_condition holds (benefitConditionHolds),
// a "chapter" one only in its chapters (ActivityBuff:checkChaper).

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

const (
	benefitShipBattleExp       = "ship_battle_exp"
	benefitRookieBattleExp     = "rookie_battle_exp"
	benefitSkillLearnCostUp    = "skill_learncost_up"
	benefitShipBattleIntimacy  = "ship_battle_intimacy"
	benefitConditionChapterKey = "chapter"
)

// benefitSum is Σ benefit_effect of the commander's buffs of kind active now,
// in a battle of chapter (0: outside a chapter, whose "chapter" buffs don't
// count); the most of them for rookie_battle_exp, which counts once.
func benefitSum(ctx context.Context, queries *db.Queries, commanderID uint32, kind string, chapter uint32, now time.Time) (float64, error) {
	all := benefitBuffs()
	sum := 0.0
	add := func(effect float64) {
		if kind == benefitRookieBattleExp {
			sum = max(sum, effect)
			return
		}
		sum += effect
	}
	stored, err := queries.ActivityKeyList(ctx, commanderID, playerBuffStore, playerBuffList)
	if err != nil {
		return 0, err
	}
	for _, id := range slices.Sorted(maps.Keys(stored)) {
		if buff := all[id]; buff.kind == kind && int64(stored[id]) > now.Unix() && benefitInChapter(buff.condition, chapter) {
			add(buff.effect)
		}
	}
	commander, err := queries.GetCommander(ctx, commanderID)
	if err != nil {
		return 0, err
	}
	own, err := commanderActivities(ctx, queries, commanderID, now)
	if err != nil {
		return 0, err
	}
	running := func(id uint32) bool {
		if _, open := openActivity(id, now); open {
			return true
		}
		_, ok := own[id]
		return ok
	}
	lists, err := activityKeyValues(ctx, queries, commanderID)
	if err != nil {
		return 0, err
	}
	resources, err := resourceMap(ctx, queries, commanderID)
	if err != nil {
		return 0, err
	}
	configs := openActivities(now)
	for _, id := range slices.Sorted(maps.Keys(own)) {
		if config, ok := activityConfigs[id]; ok && (own[id] == 0 || int64(own[id]) > now.Unix()) && !slices.ContainsFunc(configs, func(c activityConfig) bool { return c.ID == id }) {
			config.Time = gamedata.Window{Always: true}
			configs = append(configs, config)
		}
	}
	for _, config := range configs {
		for _, id := range activityBuffIDs(config, lists[config.ID], now) {
			buff := all[id]
			if buff.kind == kind && benefitConditionHolds(buff.condition, config, commander, running, resources) && benefitInChapter(buff.condition, chapter) {
				add(buff.effect)
			}
		}
	}
	return sum, nil
}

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
