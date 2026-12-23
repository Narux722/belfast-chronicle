//go:build !core

package game

// Commander exp of battles, raised (local, 2026-11-29).
//
// playerBattleExpBase (experience.go) is the official formula: the A-rank
// exp of the fleet's size (49.5 for 6 ships) x the rank's rate, cut to half
// when the commander is more than 20 levels above the enemy and to a tenth
// when more than 40 (battle_exp.json level_gaps). A level 70 commander
// farming early maps got a tenth of the exp, while level 70 needs 10,400
// (user_level). With data/EN/server/exp_rates.json:
//
//	{"enabled": true, "commander_exp_multiplier": 10, "ignore_level_gap": true,
//	 "ship_exp_multiplier": 1}
//
// the gap's cut is skipped (the commander counted at the enemy's level) and
// the result multiplied. It covers every battle that gives commander exp
// (campaign and event maps, boss rush, Operation Siren); the client adds
// SC_40004 player_exp to its own copy, so both level up together.
// ship_exp_multiplier does the same with the ships' (SC_40004 ship_exp_list)
// in maps, events, daily raids, boss rush and Operation Siren: 1 is the
// official game, 2 what this server gave until the campaign's EXP was put
// right (shipBattleExp).

import (
	"fmt"
	"math"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type expRatesConfig struct {
	multiplier     float64
	shipMultiplier float64
	ignoreLevelGap bool
	skillBookMult  float64
}

// expRates is exp_rates.json, read the first time it's needed (off: x1 with
// the gap's cut).
var expRates = sync.OnceValue(func() expRatesConfig {
	off := expRatesConfig{multiplier: 1, shipMultiplier: 1, skillBookMult: 1}
	raw, err := gamedata.ServerFile("exp_rates.json")
	if err != nil || raw == nil {
		return off
	}
	file := struct {
		Enabled                bool    `json:"enabled"`
		CommanderExpMultiplier float64 `json:"commander_exp_multiplier"`
		ShipExpMultiplier      float64 `json:"ship_exp_multiplier"`
		IgnoreLevelGap         bool    `json:"ignore_level_gap"`
		SkillBookExpMultiplier float64 `json:"skill_book_exp_multiplier"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("ExpRates").Warn(fmt.Sprintf("exp_rates.json: %v (off)", err))
		return off
	}
	if !file.Enabled {
		return off
	}
	config := expRatesConfig{multiplier: 1, shipMultiplier: 1, ignoreLevelGap: file.IgnoreLevelGap, skillBookMult: 1}
	if file.CommanderExpMultiplier > 0 {
		config.multiplier = min(file.CommanderExpMultiplier, 100)
	}
	if file.ShipExpMultiplier > 0 {
		config.shipMultiplier = min(file.ShipExpMultiplier, 100)
	}
	if file.SkillBookExpMultiplier > 0 {
		config.skillBookMult = min(file.SkillBookExpMultiplier, 100)
	}
	logger.WithFields("ExpRates").Info(fmt.Sprintf("on: commander exp x%g, level gap ignored: %v, ship exp x%g, skill books x%g", config.multiplier, config.ignoreLevelGap, config.shipMultiplier, config.skillBookMult))
	return config
})

// skillBookExp applies exp_rates.json's skill_book_exp_multiplier to a
// Tactical Class lesson's exp (skillclasses.go).
func skillBookExp(exp uint32) uint32 {
	mult := expRates().skillBookMult
	if mult == 1 {
		return exp
	}
	return uint32(math.Min(math.Round(float64(exp)*mult), math.MaxUint32))
}

// playerBattleExp is the commander exp of a battle (SC_40004 player_exp):
// the official formula with exp_rates.json applied.
func playerBattleExp(enemyLevel, score uint32, base float64, commanderLevel uint32, gaps []levelGapRate, boost float64) uint32 {
	config := expRates()
	if config.ignoreLevelGap {
		commanderLevel = min(commanderLevel, enemyLevel)
	}
	return playerBattleExpBase(enemyLevel, score, base, commanderLevel, gaps, boost*config.multiplier)
}

// shipExpRate is exp_rates.json's ship_exp_multiplier.
func shipExpRate() float64 { return expRates().shipMultiplier }

// The layer comes in through the engine's extension points.
func init() {
	playerBattleExpExt = playerBattleExp
	shipExpRateExt = shipExpRate
	skillBookExpExt = skillBookExp
}
