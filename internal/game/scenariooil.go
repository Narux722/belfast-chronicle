package game

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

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

// GetLimitOilCost's use_oil_limit index: a surface fleet, one against a
// boss, the submarine fleet.
const (
	oilLimitFleet = iota
	oilLimitBoss
	oilLimitSubmarine
)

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
