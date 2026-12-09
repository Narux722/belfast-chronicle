//go:build !core

package game

// The dorm for one player (layer, 2026-12-04: "Train 6/6" with more
// characters, the second floor training, comfort without a ceiling, more EXP
// and more food). Layer: local_dormplus.go, JSON dorm_plus.json.
//
// Each option has its "enabled"; off, the official value stays:
//   - slots: per_floor ships on each floor (training_ship_number and
//     fix_ship_number). The last slot expansion (the dorm_exp_pos row of the
//     highest range, shop_template 26) is sold up to per_floor: its
//     limit_args becomes ["number", 5, per_floor-1] (the game picks the row
//     by that range, Dorm:getExtendTrainPosShopId).
//   - rest_floor_trains: the second floor's ships train too (EXP and food)
//     and count with the first floor's for the tables by count.
//   - comfort: the comfort term without a ceiling, linear (exp × C / divisor
//     instead of exp × C/(C+100)); the furniture counted per group of
//     comfortable_count × count_multiplier; each level's comfort.
//   - exp: dorm_exp_ratio_by_N (per ship, by how many train), each level's
//     exp and the cap per settlement (dorm_exp_once_limit_*).
//   - food: each level's capacity, the food expansions (dorm_food_max) ×
//     extension_multiplier, dorm_food_ratio_by_N (the food of a tick of N
//     ships, ×100/consume) and the meals' EXP buffs × meal_buff_multiplier
//     (rounded: 5→8, 10→15, 20→30).
// The game gets the same values through ClientDerived (`client-tables`), and
// a modified game does what tables can't carry (the second floor's EXP and
// food, the linear comfort, the 10 cards): the gameset rows
// mod_dorm_rest_trains and mod_dorm_comfort_divisor tell it what is on.
// The values are in dorm_plus.json.

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const dormPlusFile = "dorm_plus.json"

// dormPlusConfig is dorm_plus.json as read; each option off is its zero value.
type dormPlusConfig struct {
	on           bool
	perFloor     uint32 // 0: the official slots
	restTrains   bool
	comfortOn    bool
	divisor      float64
	countMult    uint32
	levelComfort []uint32
	expOn        bool
	expRatios    []uint32
	levelExp     []uint32
	onceBase     uint32
	onceByLevel  uint32
	foodOn       bool
	capacity     []uint32
	extensionMul uint32
	foodRatios   []uint32
	mealMul      float64
}

var dormPlus dormPlusConfig

func loadDormPlus() error {
	dormPlus = dormPlusConfig{}
	raw, err := gamedata.ServerFile(dormPlusFile)
	if err != nil || raw == nil {
		return err
	}
	var file struct {
		Enabled bool `json:"enabled"`
		Slots   struct {
			Enabled  bool   `json:"enabled"`
			PerFloor uint32 `json:"per_floor"`
		} `json:"slots"`
		RestFloorTrains struct {
			Enabled bool `json:"enabled"`
		} `json:"rest_floor_trains"`
		Comfort struct {
			Enabled         bool     `json:"enabled"`
			Divisor         float64  `json:"divisor"`
			CountMultiplier uint32   `json:"count_multiplier"`
			LevelComfort    []uint32 `json:"level_comfort"`
		} `json:"comfort"`
		Exp struct {
			Enabled          bool     `json:"enabled"`
			RatioByShips     []uint32 `json:"ratio_by_ships"`
			LevelExp         []uint32 `json:"level_exp"`
			OnceLimitBase    uint32   `json:"once_limit_base"`
			OnceLimitByLevel uint32   `json:"once_limit_by_level"`
		} `json:"exp"`
		Food struct {
			Enabled             bool     `json:"enabled"`
			Capacity            []uint32 `json:"capacity"`
			ExtensionMultiplier uint32   `json:"extension_multiplier"`
			RatioByShips        []uint32 `json:"ratio_by_ships"`
			MealBuffMultiplier  float64  `json:"meal_buff_multiplier"`
		} `json:"food"`
	}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("server/%s: %w", dormPlusFile, err)
	}
	if !file.Enabled {
		return nil
	}
	config := dormPlusConfig{on: true}
	if file.Slots.Enabled {
		if file.Slots.PerFloor < 2 || file.Slots.PerFloor > 30 {
			return fmt.Errorf("server/%s: slots.per_floor %d out of 2..30", dormPlusFile, file.Slots.PerFloor)
		}
		config.perFloor = file.Slots.PerFloor
	}
	config.restTrains = file.RestFloorTrains.Enabled
	if c := file.Comfort; c.Enabled {
		if c.Divisor <= 0 {
			return fmt.Errorf("server/%s: comfort.divisor must be greater than 0", dormPlusFile)
		}
		config.comfortOn, config.divisor, config.countMult, config.levelComfort = true, c.Divisor, max(c.CountMultiplier, 1), c.LevelComfort
	}
	if e := file.Exp; e.Enabled {
		if slices.Contains(e.RatioByShips, 0) {
			return fmt.Errorf("server/%s: exp.ratio_by_ships with a 0", dormPlusFile)
		}
		config.expOn, config.expRatios, config.levelExp, config.onceBase, config.onceByLevel = true, e.RatioByShips, e.LevelExp, e.OnceLimitBase, e.OnceLimitByLevel
	}
	if f := file.Food; f.Enabled {
		if slices.Contains(f.RatioByShips, 0) {
			return fmt.Errorf("server/%s: food.ratio_by_ships with a 0", dormPlusFile)
		}
		config.foodOn, config.capacity, config.extensionMul, config.foodRatios = true, f.Capacity, max(f.ExtensionMultiplier, 1), f.RatioByShips
		config.mealMul = f.MealBuffMultiplier
		if config.mealMul <= 0 {
			config.mealMul = 1
		}
	}
	dormPlus = config
	// a tick's food is ratio × consume / 100 on the server (an integer) and in
	// the game (with decimals): a ratio that doesn't give an integer sets them apart
	for n, r := range config.foodRatios {
		for level := uint32(1); level <= dormMaxLevel; level++ {
			if consume := dormLevel(level).Consume; r*consume%100 != 0 {
				logger.WithFields("DormPlus").Warn(fmt.Sprintf("food.ratio_by_ships[%d] = %d: with consume %d a tick doesn't eat whole food (the game counts decimals)", n+1, r, consume))
				break
			}
		}
	}
	logger.WithFields("DormPlus").Info(fmt.Sprintf("on: %d ships a floor, 2nd floor trains %v, linear comfort /%g (furniture ×%d), EXP by level %v, food by level %v (expansions ×%d), meals ×%g",
		dormLevel(dormMaxLevel).TrainingShips, config.restTrains, config.divisor, config.countMult, config.levelExp, config.capacity, config.extensionMul, config.mealMul))
	return nil
}

// dormPlusAt is values[level-1], ok when it is there.
func dormPlusAt(values []uint32, level uint32) (uint32, bool) {
	if level < 1 || int(level) > len(values) {
		return 0, false
	}
	return values[level-1], true
}

// localDormLevel is a level's dorm_data_template row with the options that are
// on.
func localDormLevel(level uint32, row dormConfig) dormConfig {
	if !dormPlus.on {
		return row
	}
	if dormPlus.perFloor > 0 {
		row.TrainingShips = dormPlus.perFloor
	}
	if dormPlus.comfortOn {
		counts := make([][2]uint32, len(row.ComfortableCount))
		for i, count := range row.ComfortableCount {
			counts[i] = [2]uint32{count[0], count[1] * dormPlus.countMult}
		}
		row.ComfortableCount = counts
		if value, ok := dormPlusAt(dormPlus.levelComfort, level); ok {
			row.Comfortable = value
		}
	}
	if value, ok := dormPlusAt(dormPlus.levelExp, level); ok && dormPlus.expOn {
		row.Exp = value
	}
	if value, ok := dormPlusAt(dormPlus.capacity, level); ok && dormPlus.foodOn {
		row.Capacity = value
	}
	return row
}

// localDormRules are the dorm's gameset rows with the options that are on.
func localDormRules(rules dormGameset) dormGameset {
	if !dormPlus.on {
		return rules
	}
	if dormPlus.expOn {
		if len(dormPlus.expRatios) > 0 {
			rules.expRatio = dormPlus.expRatios
		}
		if dormPlus.onceBase > 0 {
			rules.onceLimitBase = dormPlus.onceBase
		}
		if dormPlus.onceByLevel > 0 {
			rules.onceLimitByLevel = dormPlus.onceByLevel
		}
	}
	if dormPlus.foodOn && len(dormPlus.foodRatios) > 0 {
		rules.foodRatio = dormPlus.foodRatios
	}
	return rules
}

// localDormRestTrains tells whether a floor's ships train through the layer:
// the second one, with rest_floor_trains.
func localDormRestTrains(floor uint32) bool {
	return dormPlus.on && dormPlus.restTrains && floor == dormFloorRest
}

// localDormComfortExp is the comfort term: linear with comfort on, the
// engine's otherwise.
func localDormComfortExp(levelExp, comfort uint32, scaled float64) float64 {
	if !dormPlus.on || !dormPlus.comfortOn {
		return scaled
	}
	return float64(levelExp) * float64(comfort) / dormPlus.divisor
}

// dormLastSlotGoods is the slot expansion of the highest range
// (shop_template 26 in 9.3.397), 0 when there is none.
func dormLastSlotGoods() uint32 {
	last := uint32(0)
	for _, id := range slices.Sorted(maps.Keys(shopTemplate)) {
		goods := shopTemplate[id]
		if goods.effect == effectDormExpPos && goods.hasCount && (last == 0 || goods.countMax > shopTemplate[last].countMax) {
			last = id
		}
	}
	return last
}

// dormSlotRange is the slot range of the last expansion with slots on (from
// its minimum up to per_floor-1).
func dormSlotRange(goods shopGoods) (uint32, uint32, bool) {
	if !dormPlus.on || dormPlus.perFloor == 0 || goods.effect != effectDormExpPos || !goods.hasCount {
		return 0, 0, false
	}
	last, ok := shopTemplate[dormLastSlotGoods()]
	if !ok || last.countMin != goods.countMin || last.countMax != goods.countMax || dormPlus.perFloor-1 <= goods.countMax {
		return 0, 0, false
	}
	return goods.countMin, dormPlus.perFloor - 1, true
}

// localDormExtension is a dorm expansion with the options that are on: the
// last slot one goes up to per_floor, the food ones give
// extension_multiplier times more.
func localDormExtension(goods shopGoods, amount uint32) (shopGoods, uint32) {
	if !dormPlus.on {
		return goods, amount
	}
	if low, high, ok := dormSlotRange(goods); ok {
		goods.countMin, goods.countMax = low, high
	}
	if goods.effect == effectDormFoodMax && dormPlus.foodOn {
		amount *= dormPlus.extensionMul
	}
	return goods, amount
}

// dormMealBuffs are the buffs the meals give (usage_food with a buff), buff ->
// the meals that give it.
var dormMealBuffs = sync.OnceValue(func() map[uint32][]uint32 {
	buffs := map[uint32][]uint32{}
	for _, id := range slices.Sorted(maps.Keys(itemUses)) {
		if use := itemUses[id]; use.usage == usageFood && use.mealBuff != 0 {
			buffs[use.mealBuff] = append(buffs[use.mealBuff], id)
		}
	}
	return buffs
})

// localDormBuffEffect is the benefit_effect of a dorm_exp buff: the meals'
// × meal_buff_multiplier, rounded, with food on.
func localDormBuffEffect(id uint32, effect float64) float64 {
	if !dormPlus.on || !dormPlus.foodOn || dormPlus.mealMul == 1 {
		return effect
	}
	if _, meal := dormMealBuffs()[id]; !meal {
		return effect
	}
	return math.Floor(effect*dormPlus.mealMul + 0.5)
}

// dormNumberText changes in a text the percentage old into new ("5.0%" ->
// "8.0%", "+10%" -> "+15%", "by 5%" -> "by 8%"), leaving other numbers alone.
func dormNumberText(text string, old, new float64) string {
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	re := regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(format(old)) + `((?:\.0)?%)`)
	return re.ReplaceAllString(text, "${1}"+format(new)+"${2}")
}

// clientDormPlus sets the game's rows the layer changes (ClientDerived):
// dorm_data_template, the gameset rows (the new ones too:
// dorm_*_ratio_by_7.. and the mod_dorm_* a modified game reads), the last
// slot expansion and the food ones, and the meals' buffs with their texts.
func clientDormPlus(set func(table, key, field string, value any)) {
	if !dormPlus.on {
		return
	}
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }
	for _, level := range slices.Sorted(maps.Keys(dormLevels)) {
		official, plus := dormLevels[level], dormLevel(level)
		if plus.TrainingShips != official.TrainingShips {
			set("dorm_data_template", id(level), "training_ship_number", plus.TrainingShips)
			set("dorm_data_template", id(level), "fix_ship_number", plus.TrainingShips)
		}
		if plus.Capacity != official.Capacity {
			set("dorm_data_template", id(level), "capacity", plus.Capacity)
		}
		if plus.Comfortable != official.Comfortable {
			set("dorm_data_template", id(level), "comfortable", plus.Comfortable)
		}
		if plus.Exp != official.Exp {
			set("dorm_data_template", id(level), "exp", plus.Exp)
		}
		if !slices.Equal(plus.ComfortableCount, official.ComfortableCount) {
			set("dorm_data_template", id(level), "comfortable_count", plus.ComfortableCount)
		}
	}
	official, plus := dormSettings, dormRules()
	ratios := func(name string, official, plus []uint32) {
		for n, value := range plus {
			if n >= len(official) || official[n] != value {
				set("gameset", fmt.Sprintf("dorm_%s_ratio_by_%d", name, n+1), "key_value", value)
			}
		}
	}
	ratios("exp", official.expRatio, plus.expRatio)
	ratios("food", official.foodRatio, plus.foodRatio)
	// the game asks for the row of the count that trains: both tables reach
	// the longer one (the other repeats its last, as ratio() on the server)
	for n := len(plus.foodRatio); n < len(plus.expRatio); n++ {
		set("gameset", fmt.Sprintf("dorm_food_ratio_by_%d", n+1), "key_value", ratio(plus.foodRatio, n+1))
	}
	for n := len(plus.expRatio); n < len(plus.foodRatio); n++ {
		set("gameset", fmt.Sprintf("dorm_exp_ratio_by_%d", n+1), "key_value", ratio(plus.expRatio, n+1))
	}
	if plus.onceLimitBase != official.onceLimitBase {
		set("gameset", "dorm_exp_once_limit_base", "key_value", plus.onceLimitBase)
	}
	if plus.onceLimitByLevel != official.onceLimitByLevel {
		set("gameset", "dorm_exp_once_limit_by_level", "key_value", plus.onceLimitByLevel)
	}
	if dormPlus.restTrains {
		set("gameset", "mod_dorm_rest_trains", "key_value", 1)
	}
	if dormPlus.comfortOn {
		set("gameset", "mod_dorm_comfort_divisor", "key_value", dormPlus.divisor)
	}
	for _, sid := range slices.Sorted(maps.Keys(shopTemplate)) {
		goods := shopTemplate[sid]
		if low, high, ok := dormSlotRange(goods); ok {
			set("shop_template", id(sid), "limit_args", []any{[]any{"number", low, high}})
		}
		if goods.effect == effectDormFoodMax && dormPlus.foodOn && dormPlus.extensionMul > 1 && goods.Num > 0 {
			set("shop_template", id(sid), "num", goods.Num*int64(dormPlus.extensionMul))
		}
	}
	meals := dormMealBuffs()
	if len(meals) == 0 || !dormPlus.foodOn || dormPlus.mealMul == 1 {
		return
	}
	buffTexts, _ := gamedata.Table[struct {
		Desc string `json:"desc"`
	}]("benefit_buff_template")
	itemTexts, _ := gamedata.Table[struct {
		Display string `json:"display"`
	}]("item_data_statistics")
	all := benefitBuffs()
	for _, buff := range slices.Sorted(maps.Keys(meals)) {
		old := all[buff].effect
		effect := localDormBuffEffect(buff, old)
		if effect == old {
			continue
		}
		set("benefit_buff_template", id(buff), "benefit_effect", strconv.FormatFloat(effect, 'f', -1, 64))
		if text := buffTexts[buff].Desc; text != "" {
			if changed := dormNumberText(text, old, effect); changed != text {
				set("benefit_buff_template", id(buff), "desc", changed)
			}
		}
		for _, item := range meals[buff] {
			if text := itemTexts[item].Display; strings.Contains(text, "%") {
				if changed := dormNumberText(text, old, effect); changed != text {
					set("item_data_statistics", id(item), "display", changed)
				}
			}
		}
	}
}

// The layer comes in through the engine's extension points.
func init() {
	dormLevelExt = localDormLevel
	dormRulesExt = localDormRules
	dormRestTrainsExt = localDormRestTrains
	dormComfortExpExt = localDormComfortExp
	dormExtensionExt = localDormExtension
	dormMealEffectExt = localDormBuffEffect
}
