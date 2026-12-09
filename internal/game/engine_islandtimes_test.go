package game

import (
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_ProductionWithStates (an audit of buffs): the time of
// each cycle of a delegation counts the character's states like the client
// (CalculateTimeToProductFormula): without states, the usual one; with a +5 %
// speed on the site (Farming Stat Boost, 8 h), shorter while it lasts; on
// another site, the same as without it.
func TestEngine_Island_ProductionWithStates(t *testing.T) {
	var chara uint32
	for id := range productionCharas {
		chara = id
		break
	}
	var formulaID uint32
	for id, f := range productionFormulas {
		if f.Workload > 0 {
			formulaID = id
			break
		}
	}
	if chara == 0 || formulaID == 0 {
		t.Skip("no characters or formulas")
	}
	formula := productionFormulas[formulaID]
	now := time.Now()
	ship := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(chara), Lv: proto.Uint32(1)}
	grade := float64(statGrade(shipStat(ship, formula.Attribute)).Effect)
	base := float64(productionBaseEfficiency)
	withoutState := uint32(math.Floor(float64(formula.Workload) / (base * (1 + 0.01*grade))))
	if got := statusCycleTimes(ship, float64(formula.Workload), formula.Attribute, 101, 2, 0, now); got[0] != withoutState || got[1] != withoutState {
		t.Fatalf("without states: %v, expected %d", got, withoutState)
	}
	ship.BuffList = []*protobuf.PB_ISLAND_BUFF{{Id: proto.Uint32(2), StartTime: proto.Uint32(uint32(now.Unix()))}}
	// the first 8 h at +5 %, the rest at the usual speed
	fast, normal := base*(1+0.01*(grade+5)), base*(1+0.01*grade)
	withState := uint32(math.Floor(float64(formula.Workload) / fast))
	if withState > 28800 {
		withState = 28800 + uint32(math.Floor((float64(formula.Workload)-28800*fast)/normal))
	}
	if got := statusCycleTimes(ship, float64(formula.Workload), formula.Attribute, 101, 1, 0, now); got[0] != withState || withState >= withoutState {
		t.Errorf("with +5 %% on site 101: %v, expected %d (without it %d)", got, withState, withoutState)
	}
	if got := statusCycleTimes(ship, float64(formula.Workload), formula.Attribute, 703, 1, 0, now); got[0] != withoutState {
		t.Errorf("on another site: %v, expected %d", got, withoutState)
	}
}

// TestEngine_Island_ProductionExtra: the "Fruit-Harvesting Expertise" skill
// (SHIP_PRODUCT_EXTRA, [[501], 1, 6] at level 1) gives 1 more with a 6 %
// chance per cycle in Sweetscent Orchard (501) and nothing on another site.
func TestEngine_Island_ProductionExtra(t *testing.T) {
	var chara uint32
	for id, config := range productionCharas {
		if effects := productionSkills[config.SkillID].SkillEffect; len(effects) > 0 && len(effects[0]) > 0 && effects[0][0] == 10130 {
			chara = id
		}
	}
	if chara == 0 {
		t.Skip("no character with Fruit-Harvesting Expertise")
	}
	ship := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(chara), BreakLv: proto.Uint32(productionCharas[chara].SkillUnlock), SkillLv: proto.Uint32(1)}
	extra := productExtra(ship, 501)
	if len(extra) != 1 || extra[0] != [2]float64{1, 6} {
		t.Fatalf("in 501: %v", extra)
	}
	if got := rollProductExtra(extra, func() float64 { return 0.05 }); got != 1 {
		t.Errorf("roll 5 %%: %d", got)
	}
	if got := rollProductExtra(extra, func() float64 { return 0.07 }); got != 0 {
		t.Errorf("roll 7 %%: %d", got)
	}
	if got := productExtra(ship, 101); len(got) != 0 {
		t.Errorf("on another site: %v", got)
	}
}
