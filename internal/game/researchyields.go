package game

import (
	"math"
	"math/rand/v2"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// Research Academy yields: how much of its drop_client a claimed project
// gives. The client shows each entry with a count of 1 (drop_client); the
// amounts are server-side.
//
// What the sources fix (all weak: players' measures, not the game's data):
//   - azur-stats (about 56,000 projects of series 4, 2022-01-02, as the
//     table of AzurLaneAutoScript's dev_tools/research_optimizer.py keeps
//     it): per kind of project (its name's letter and its time), the
//     expected blueprints of the series' "Random Blueprint", drawn three to
//     one between a priority and a decisive ship; a targeted project's own
//     blueprints; and the chance of one of the series' research designs
//     ("Random Gear Design");
//   - the CN wiki, 军部研究室 § 研发选项/定向追赶: a project adds one to
//     three catch-up blueprints, fixed by its kind and time;
//   - the JP wiki, 科学研究室 § キューブ構造解析: the cube projects give
//     about 6 to 13 Cognitive Chips per cube spent;
//   - the CN wiki, 军部研究室 § 项目列表: a purple project's random T2 design
//     is a Super Rare or an Elite one.
//
// Deduced: the totals of series 4 for every series; the six hour C
// projects that list a Random Blueprint (series 1 to 3; series 4's don't)
// as many per hour as the eight and twelve hour ones; catch-up blueprints 1
// up to 2.5 hours, 2 up to 6, 3 beyond.

// researchKind is a project's kind: its name's letter and its time.
type researchKind struct {
	letter  byte
	minutes uint32
}

// researchYield is what a kind of project gives, on average.
type researchYield struct {
	blueprints         float64 // of the series' Random Blueprint, in all
	priority, decisive float64 // a targeted project's own, by its ship
	design             float64 // the chance of one of the series' designs
}

var researchYields = map[researchKind]researchYield{
	{'B', 240}: {blueprints: 1.04, design: 0.0588},
	{'C', 360}: {blueprints: 0.45, design: 0.06},
	{'C', 480}: {blueprints: 0.582, design: 0.08},
	{'C', 720}: {blueprints: 0.894, design: 0.12},
	{'D', 30}:  {priority: 9, decisive: 6, design: 0.14},
	{'D', 150}: {priority: 2.25, decisive: 1.2, design: 0.04},
	{'D', 300}: {priority: 3.75, decisive: 2.5, design: 0.06},
	{'D', 480}: {priority: 6, decisive: 4, design: 0.096},
	{'E', 120}: {design: 0.06}, // 0.024 for the blue one (researchYieldOf)
	{'G', 90}:  {blueprints: 1.105, design: 0.025},
	{'G', 150}: {blueprints: 1.48, design: 0.04},
	{'G', 240}: {blueprints: 2.687, design: 0.12},
	{'H', 30}:  {blueprints: 5.96},
	{'H', 60}:  {blueprints: 3.57},
	{'H', 120}: {blueprints: 5.223},
	{'H', 240}: {blueprints: 7.05},
	{'Q', 30}:  {design: 0.34},
	{'Q', 60}:  {design: 0.04},
	{'Q', 120}: {design: 0.08},
	{'Q', 240}: {design: 0.16},
	{'T', 180}: {design: 0.045},
	{'T', 240}: {design: 0.06},
	{'T', 360}: {design: 0.09},
}

const (
	// vitemResearchT3Design is "Random Gear Design T3": Super Rare designs,
	// not the series' research designs
	vitemResearchT3Design = 52003
	// itemWisdomCube is what the cube projects spend
	itemWisdomCube = 20001
	// the Cognitive Chips per cube a cube project gives, the lowest and
	// the highest
	researchChipsPerCubeMin, researchChipsPerCubeMax = 6, 13
	// the weights of a priority and a decisive ship's blueprint in a
	// Random Blueprint draw
	researchPriorityWeight, researchDecisiveWeight = 3, 1
)

// researchYieldOf is the yield of config's kind, false for a kind nobody
// measured.
func researchYieldOf(config researchConfig) (researchYield, bool) {
	if config.Name == "" {
		return researchYield{}, false
	}
	yield, ok := researchYields[researchKind{config.Name[0], config.Time / 60}]
	if ok && config.Name[0] == 'E' && config.Rarity == 1 {
		yield.design = 0.024
	}
	return yield, ok
}

// researchRound is expected as a whole count: its whole part, one more
// with the chance of what's left.
func researchRound(expected float64, roll func() float64) uint32 {
	whole := math.Floor(expected)
	if roll() < expected-whole {
		whole++
	}
	return uint32(whole)
}

// researchDecisive tells a decisive ship's blueprint item from a priority
// one's (technology_catchup_template ur_char).
func researchDecisive(item uint32) bool {
	for _, catchup := range researchCatchups {
		for _, group := range catchup.URChar {
			if researchBlueprintItems[group] == item {
				return true
			}
		}
	}
	return false
}

// researchBlueprintDraw draws n blueprints of a Random Blueprint pool, a
// priority ship's three times as likely as a decisive one's.
func researchBlueprintDraw(pool []dropRef, n uint32) []*protobuf.DROPINFO {
	var drops []*protobuf.DROPINFO
	weight := func(ref dropRef) uint32 {
		if researchDecisive(ref.id) {
			return researchDecisiveWeight
		}
		return researchPriorityWeight
	}
	for range n {
		if i := weightedPick(func(n uint32) uint32 { return rand.Uint32N(n) }, pool, weight); i >= 0 {
			drops = mergeDrop(drops, pool[i].kind, pool[i].id, 1)
		}
	}
	return drops
}

// researchChips is how many Cognitive Chips a project that spends cubes
// gives, false for one that spends none.
func researchChips(config researchConfig) (uint32, bool) {
	cubes := uint32(0)
	for _, cost := range config.Consume {
		if len(cost) >= 3 && cost[0] == dropTypeItem && cost[1] == itemWisdomCube {
			cubes += cost[2]
		}
	}
	if cubes == 0 {
		return 0, false
	}
	chips := uint32(0)
	for range cubes {
		chips += researchChipsPerCubeMin + rand.Uint32N(researchChipsPerCubeMax-researchChipsPerCubeMin+1)
	}
	return chips, true
}

// researchCatchupCount is how many catch-up blueprints a project adds.
func researchCatchupCount(config researchConfig) uint32 {
	switch {
	case config.Time <= 150*60:
		return 1
	case config.Time <= 360*60:
		return 2
	}
	return 3
}

// researchMeasuredDrops is what one of config's drop_client entries gives
// by the measures above, false for one they don't cover (given as the
// project's time says, researchUnits).
func researchMeasuredDrops(config researchConfig, kind, id uint32) ([]*protobuf.DROPINFO, bool) {
	item, isItem := researchItems[id]
	if kind != dropTypeItem {
		return nil, false
	}
	if isItem && item.Type == itemTypeMaterial {
		if chips, ok := researchChips(config); ok {
			return []*protobuf.DROPINFO{dropInfo(kind, id, chips)}, true
		}
		return nil, false
	}
	yield, ok := researchYieldOf(config)
	if !ok {
		return nil, false
	}
	if isItem {
		if item.Type != itemTypeBlueprint || yield.priority == 0 {
			return nil, false
		}
		expected := yield.priority
		if researchDecisive(id) {
			expected = yield.decisive
		}
		if n := researchRound(expected, rand.Float64); n > 0 {
			return []*protobuf.DROPINFO{dropInfo(kind, id, n)}, true
		}
		return nil, true
	}
	pool := dropPools[id]
	if len(pool) == 0 {
		return nil, false
	}
	switch researchItems[pool[0].id].Type {
	case itemTypeBlueprint:
		if yield.blueprints == 0 {
			return nil, false
		}
		return researchBlueprintDraw(pool, researchRound(yield.blueprints, rand.Float64)), true
	case itemTypeDesign:
		if id == vitemResearchT3Design || yield.design == 0 {
			return nil, false
		}
		if rand.Float64() < yield.design {
			return resolveContent(nil, kind, id, 1), true
		}
		return nil, true
	}
	return nil, false
}

// researchT2Design draws a "Random Gear Design T2": an Elite design, or,
// as likely, a Super Rare one (the T3 pool) for a purple project.
func researchT2Design(config researchConfig) uint32 {
	if pool := dropPools[vitemResearchT3Design]; config.Rarity == 2 && len(pool) > 0 && rand.IntN(2) == 0 {
		return pool[rand.IntN(len(pool))].id
	}
	if len(researchT2Designs) == 0 {
		return 0
	}
	return researchT2Designs[rand.IntN(len(researchT2Designs))]
}
