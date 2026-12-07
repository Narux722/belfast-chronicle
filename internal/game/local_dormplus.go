//go:build !core

package game

// El dormitorio para un jugador (capa, 2026-12-04: "Train
// 6/6" con más personajes, el segundo piso entrenando, confort sin techo, más
// EXP y más comida). Capa: local_dormplus.go, JSON dorm_plus.json.
//
// Cada opción tiene su "enabled"; apagada, queda el valor oficial:
//   - slots: per_floor naves en cada piso (training_ship_number y
//     fix_ship_number). La última ampliación de plazas (la fila dorm_exp_pos
//     de rango más alto, shop_template 26) se vende hasta per_floor: su
//     limit_args pasa a ["number", 5, per_floor-1] (el juego elige la fila
//     por ese rango, Dorm:getExtendTrainPosShopId).
//   - rest_floor_trains: las naves del segundo piso también entrenan (EXP y
//     comida) y cuentan con las del primero para las tablas por cantidad.
//   - comfort: el término del confort sin techo, lineal (exp × C / divisor
//     en lugar de exp × C/(C+100)); las piezas que cuentan por grupo de
//     comfortable_count × count_multiplier; el confort de cada nivel.
//   - exp: dorm_exp_ratio_by_N (por nave, según cuántas entrenan), la exp de
//     cada nivel y el tope por liquidación (dorm_exp_once_limit_*).
//   - food: la capacidad de cada nivel, las ampliaciones de comida
//     (dorm_food_max) × extension_multiplier, dorm_food_ratio_by_N (la comida
//     de un tick de N naves, ×100/consume) y los bonos de EXP de las comidas
//     × meal_buff_multiplier (redondeado: 5→8, 10→15, 20→30).
// El juego recibe los mismos valores por ClientDerived (`client-tables`)
// y el mod dormitorio-plus hace lo que no sale por tablas (la EXP y la comida
// del segundo piso, el confort lineal, las 10 tarjetas): las filas de gameset
// mod_dorm_rest_trains y mod_dorm_comfort_divisor le dicen qué está prendido.
// Decisiones del usuario, 2026-12-04 (los valores, en dorm_plus.json).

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

// dormPlusConfig es dorm_plus.json leído; cada opción apagada es su valor cero.
type dormPlusConfig struct {
	on           bool
	perFloor     uint32 // 0: las plazas oficiales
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
			return fmt.Errorf("server/%s: slots.per_floor %d fuera de 2..30", dormPlusFile, file.Slots.PerFloor)
		}
		config.perFloor = file.Slots.PerFloor
	}
	config.restTrains = file.RestFloorTrains.Enabled
	if c := file.Comfort; c.Enabled {
		if c.Divisor <= 0 {
			return fmt.Errorf("server/%s: comfort.divisor tiene que ser mayor que 0", dormPlusFile)
		}
		config.comfortOn, config.divisor, config.countMult, config.levelComfort = true, c.Divisor, max(c.CountMultiplier, 1), c.LevelComfort
	}
	if e := file.Exp; e.Enabled {
		if slices.Contains(e.RatioByShips, 0) {
			return fmt.Errorf("server/%s: exp.ratio_by_ships con un 0", dormPlusFile)
		}
		config.expOn, config.expRatios, config.levelExp, config.onceBase, config.onceByLevel = true, e.RatioByShips, e.LevelExp, e.OnceLimitBase, e.OnceLimitByLevel
	}
	if f := file.Food; f.Enabled {
		if slices.Contains(f.RatioByShips, 0) {
			return fmt.Errorf("server/%s: food.ratio_by_ships con un 0", dormPlusFile)
		}
		config.foodOn, config.capacity, config.extensionMul, config.foodRatios = true, f.Capacity, max(f.ExtensionMultiplier, 1), f.RatioByShips
		config.mealMul = f.MealBuffMultiplier
		if config.mealMul <= 0 {
			config.mealMul = 1
		}
	}
	dormPlus = config
	// la comida de un tick es ratio × consume / 100 en el servidor (entero) y
	// en el juego (con decimales): un ratio que no da entero los desacomoda
	for n, r := range config.foodRatios {
		for level := uint32(1); level <= dormMaxLevel; level++ {
			if consume := dormLevel(level).Consume; r*consume%100 != 0 {
				logger.WithFields("DormPlus").Warn(fmt.Sprintf("food.ratio_by_ships[%d] = %d: con consume %d un tick no come comida entera (el juego cuenta con decimales)", n+1, r, consume))
				break
			}
		}
	}
	logger.WithFields("DormPlus").Info(fmt.Sprintf("on: %d naves por piso, 2.º piso entrena %v, confort lineal /%g (piezas ×%d), EXP por nivel %v, comida por nivel %v (ampliaciones ×%d), comidas ×%g",
		dormLevel(dormMaxLevel).TrainingShips, config.restTrains, config.divisor, config.countMult, config.levelExp, config.capacity, config.extensionMul, config.mealMul))
	return nil
}

// dormPlusAt es values[level-1], ok si está.
func dormPlusAt(values []uint32, level uint32) (uint32, bool) {
	if level < 1 || int(level) > len(values) {
		return 0, false
	}
	return values[level-1], true
}

// localDormLevel es la fila de dorm_data_template de un nivel con las opciones
// prendidas.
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

// localDormRules son las filas de gameset del dormitorio con las opciones
// prendidas.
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

// localDormRestTrains dice si las naves de un piso entrenan por la capa: el
// segundo, con rest_floor_trains.
func localDormRestTrains(floor uint32) bool {
	return dormPlus.on && dormPlus.restTrains && floor == dormFloorRest
}

// localDormComfortExp es el término del confort: lineal con comfort
// prendido, el del motor si no.
func localDormComfortExp(levelExp, comfort uint32, scaled float64) float64 {
	if !dormPlus.on || !dormPlus.comfortOn {
		return scaled
	}
	return float64(levelExp) * float64(comfort) / dormPlus.divisor
}

// dormLastSlotGoods es la ampliación de plazas de rango más alto
// (shop_template 26 en 9.3.397), 0 si no hay.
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

// dormSlotRange es el rango de plazas de la última ampliación con slots
// prendido (desde su mínimo hasta per_floor-1).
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

// localDormExtension es una ampliación del dormitorio con las opciones
// prendidas: la última de plazas llega hasta per_floor, las de comida dan
// extension_multiplier veces más.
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

// dormMealBuffs son los buffs que dan las comidas (usage_food con buff),
// buff -> las comidas que lo dan.
var dormMealBuffs = sync.OnceValue(func() map[uint32][]uint32 {
	buffs := map[uint32][]uint32{}
	for _, id := range slices.Sorted(maps.Keys(itemUses)) {
		if use := itemUses[id]; use.usage == usageFood && use.mealBuff != 0 {
			buffs[use.mealBuff] = append(buffs[use.mealBuff], id)
		}
	}
	return buffs
})

// localDormBuffEffect es el benefit_effect de un buff dorm_exp: el de las
// comidas × meal_buff_multiplier, redondeado, con food prendido.
func localDormBuffEffect(id uint32, effect float64) float64 {
	if !dormPlus.on || !dormPlus.foodOn || dormPlus.mealMul == 1 {
		return effect
	}
	if _, meal := dormMealBuffs()[id]; !meal {
		return effect
	}
	return math.Floor(effect*dormPlus.mealMul + 0.5)
}

// dormNumberText cambia en un texto el porcentaje old por new ("5.0%" -> "8.0%",
// "+10%" -> "+15%", "by 5%" -> "by 8%"), sin tocar otros números.
func dormNumberText(text string, old, new float64) string {
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	re := regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(format(old)) + `((?:\.0)?%)`)
	return re.ReplaceAllString(text, "${1}"+format(new)+"${2}")
}

// clientDormPlus pone las filas del juego que cambia la capa (ClientDerived):
// dorm_data_template, las filas de gameset (también las
// nuevas: dorm_*_ratio_by_7.. y las mod_dorm_* que lee el mod
// dormitorio-plus), la última ampliación de plazas y las de comida, y los
// bonos de las comidas con sus textos.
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
	// el juego pide la fila de la cantidad que entrena: las dos tablas llegan
	// hasta la más larga (la otra repite su última, como ratio() en el servidor)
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
