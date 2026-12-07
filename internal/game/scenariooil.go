package game

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// The oil of a campaign battle. The client spends it itself
// and the server has to spend the same, or the two drift apart:
//   - when the battle starts, the fleet's start oil (BattleGateScenario.
//     Entrance: consume getFleetCost's first part, as battle_cost_template[1]
//     has oil_cost > 0) [cliente: mod/battle/command/gate/
//     battlegatescenario.lua];
//   - when it is won (score above C), its end oil (BattleGateScenario.Exit →
//     GeneralPlayerCosume, finishstagecommand.lua);
//   - ChapterLevelData:getFleetCost: ChapterFleet:getCost (the start and end
//     oil of the fleet's ships), the end one clamped to GetLimitOilCost minus
//     the start (use_oil_limit [normal, boss, submarine] in clearing mode,
//     9999 otherwise), both x GetExtraCostRate (1 + the "more_oil"
//     operation buffs' benefit_effect %), none on an EX chapter (model
//     TypeExtra) [cliente: model/vo/chapterleveldata.lua, chapter.lua,
//     chaptercell/chapterfleet.lua].
//
// The fleet's oil is its ships afloat before the battle's (getShips(false));
// a battle the submarine fleet aided adds its end oil (scenarioSubmarineAidOil).

// chapterModelExtra is ChapterConst.TypeExtra, chapter_template.model of the
// EX chapters.
const chapterModelExtra = 5

// benefitMoreOil is ChapterLevelData.OPERATION_BUFF_TYPE_COST.
const benefitMoreOil = "more_oil"

// chapterOilRule is what a chapter_template row sets for its battles' oil.
type chapterOilRule struct {
	extra bool     // model TypeExtra: no oil
	limit []uint32 // use_oil_limit
}

var chapterOilRules = sync.OnceValue(func() map[uint32]chapterOilRule {
	rows, err := gamedata.Table[struct {
		Model       uint32   `json:"model"`
		UseOilLimit []uint32 `json:"use_oil_limit"`
	}]("chapter_template")
	rules := map[uint32]chapterOilRule{}
	if err != nil {
		logger.WithFields("Battle").Warn("campaign battle oil: " + err.Error())
		return rules
	}
	for id, row := range rows {
		rules[id] = chapterOilRule{extra: row.Model == chapterModelExtra, limit: row.UseOilLimit}
	}
	return rules
})

// moreOilBuffs are the benefit_buff_template rows of type more_oil, their
// benefit_effect (a percentage, held as text: tonumber) by id.
var moreOilBuffs = sync.OnceValue(func() map[uint32]float64 {
	rows, err := gamedata.Table[struct {
		BenefitType   string          `json:"benefit_type"`
		BenefitEffect json.RawMessage `json:"benefit_effect"`
	}]("benefit_buff_template")
	buffs := map[uint32]float64{}
	if err != nil {
		logger.WithFields("Battle").Warn("operation buffs: " + err.Error())
		return buffs
	}
	for id, row := range rows {
		if row.BenefitType == benefitMoreOil {
			buffs[id] = luaNumber(row.BenefitEffect)
		}
	}
	return buffs
})

// luaNumber is tonumber of a table value that is a number or its text (0
// when it is neither).
func luaNumber(raw json.RawMessage) float64 {
	var number float64
	if json.Unmarshal(raw, &number) == nil {
		return number
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		number, _ = strconv.ParseFloat(strings.TrimSpace(text), 64)
	}
	return number
}

// scenarioOilRate is GetExtraCostRate: 1 plus the session's more_oil
// operation buffs, at least 1.
func scenarioOilRate(session *chapterSession) float64 {
	rate := 1.0
	for _, buff := range session.info.GetOperationBuff() {
		rate += moreOilBuffs()[buff] * 0.01
	}
	return max(1, rate)
}

// scenarioBattleOil is getFleetCost for the session's fleet (ships, the
// ones that fight) against expedition: the oil spent when the battle starts
// and when it is won.
func scenarioBattleOil(session *chapterSession, expedition expeditionTemplate, ships map[uint32]db.Ship) (start, end uint32) {
	rule := chapterOilRules()[session.template.id]
	if rule.extra {
		return 0, 0
	}
	start, end = battleStartOil(ships), battleEndOil(ships)
	limit := scenarioOilLimit(session, oilLimitFleet)
	if expedition.isBoss() {
		limit = scenarioOilLimit(session, oilLimitBoss)
	}
	end = min(end, limit-min(limit, start))
	rate := scenarioOilRate(session)
	return uint32(float64(start) * rate), uint32(float64(end) * rate)
}

// GetLimitOilCost's use_oil_limit index: a surface fleet, one against a
// boss, the submarine fleet.
const (
	oilLimitFleet = iota
	oilLimitBoss
	oilLimitSubmarine
)

// scenarioOilLimit is GetLimitOilCost: in clearing mode the chapter's
// use_oil_limit[i], 9999 otherwise or without it [cliente: model/vo/
// chapter.lua GetLimitOilCost]. No chapter_template_loop row has its own
// use_oil_limit.
func scenarioOilLimit(session *chapterSession, i int) uint32 {
	rule := chapterOilRules()[session.template.id]
	if session.loopMode() && i < len(rule.limit) {
		return rule.limit[i]
	}
	return 9999
}

// scenarioSubmarineAidOil is the end oil the submarine fleet adds to a battle
// it aided (Exit, submarineAid): its ships' end oil (ships, the ones in the
// battle), at most GetLimitOilCost(true), x GetExtraCostRate; none on an EX
// chapter [cliente: battlegatescenario.lua Exit].
func scenarioSubmarineAidOil(session *chapterSession, ships map[uint32]db.Ship) uint32 {
	if len(ships) == 0 || chapterOilRules()[session.template.id].extra {
		return 0
	}
	oil := min(battleEndOil(ships), scenarioOilLimit(session, oilLimitSubmarine))
	return uint32(float64(oil) * scenarioOilRate(session))
}

// battleMorale is the morale a battle takes from each ship that enters it.
// A campaign battle's (scenario) is BattleGateScenario.Entrance's:
// battle_consume_energy x GetExtraCostRate, none on an EX chapter, as
// battle_cost_template[1].enter_energy_cost is 1 [cliente: mod/battle/
// command/gate/battlegatescenario.lua]; another system's, battle_consume_energy.
func battleMorale(scenario *chapterSession) uint32 {
	if scenario == nil {
		return battleConsumeEnergy
	}
	if chapterOilRules()[scenario.template.id].extra {
		return 0
	}
	return uint32(float64(battleConsumeEnergy) * scenarioOilRate(scenario))
}

// spendBattleEndOil spends a won battle's end oil; the client checked the
// start and end oil before the battle, so a shortfall (oil spent meanwhile)
// is only logged.
func (tx *Tx) spendBattleEndOil(win bool, oil uint32) error {
	if !win {
		return nil
	}
	err := tx.SpendResource(ResourceOil, oil)
	if err == ErrNotEnough {
		logger.WithFields("Battle", logger.FieldValue("oil", oil)).Warn("not enough oil left for the end of a campaign battle")
		return nil
	}
	return err
}
