package game

// A ship as the client weighs it: its attributes (Ship:getProperties, without
// cats) and its combat power (Ship:getShipCombatPower), with all it has: its
// level, enhancement or development, META repairs, affinity, retrofits, gear,
// augment and the Fleet Technology of a ship at max star. The combat power
// takes the technology's whole bonus and adds the gear score of what it wears
// and of its retrofits; the attributes, the bonus the commander has set.

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// shipAttributes are the attributes of Ship.PROPERTIES (and TECH_NATION_ATTRS),
// in its order: the ids of attribute_info_by_type, from 0.
var shipAttributes = [12]string{"durability", "cannon", "torpedo", "antiaircraft", "air", "reload", "armor", "hit", "dodge", "speed", "luck", "antisub"}

const shipAttributeSpeed = 9

// weighedShip is a ship's attributes and its combat power.
type weighedShip struct {
	attrs [12]float64
	power float64
}

// wornGear is what a piece of gear adds: the values of its attributes, the
// rate of the ones it raises (Equipment:GetPropertyRate) and its gear score.
type wornGear struct {
	flat, rate [12]float64
	score      float64
}

// gearScores are equip_data_by_quality's gear_score and gear_score_addition,
// by rarity (Equipment:GetGearScore).
var gearScores = [7][2]float64{1: {30, 5}, 2: {50, 8}, 3: {80, 10}, 4: {120, 12}, 5: {180, 15}, 6: {300, 20}}

// wornGears are the pieces of gear by id, each read over its base row's.
var wornGears = sync.OnceValue(func() map[uint32]wornGear {
	out := map[uint32]wornGear{}
	stats, err := gamedata.Table[map[string]json.RawMessage]("equip_data_statistics")
	if err != nil {
		logger.WithFields("Ships").Warn("equip_data_statistics: " + err.Error())
		return out
	}
	templates, err := gamedata.Table[map[string]json.RawMessage]("equip_data_template")
	if err != nil {
		logger.WithFields("Ships").Warn("equip_data_template: " + err.Error())
		return out
	}
	read := func(rows map[uint32]map[string]json.RawMessage, id uint32, key string) json.RawMessage {
		row := rows[id]
		if raw, ok := row[key]; ok {
			return raw
		}
		return rows[uint32(rawNumber(row["base"]))][key]
	}
	for id := range stats {
		var gear wornGear
		var rates map[string]float64
		_ = json.Unmarshal(read(stats, id, "property_rate"), &rates) // an empty list for none
		for i, name := range shipAttributes {
			gear.rate[i] = rates[name]
			for _, n := range []string{"1", "2", "3"} {
				var attribute string
				if json.Unmarshal(read(stats, id, "attribute_"+n), &attribute) == nil && attribute == name {
					gear.flat[i] += rawNumber(read(stats, id, "value_"+n))
				}
			}
		}
		if rarity := int(rawNumber(read(stats, id, "rarity"))); rarity > 0 && rarity < len(gearScores) {
			gear.score = gearScores[rarity][0] + gearScores[rarity][1]*rawNumber(read(templates, id, "level"))
		}
		out[id] = gear
	}
	return out
})

// rawNumber is a number, or a text tonumber reads; 0 for anything else.
func rawNumber(raw json.RawMessage) float64 {
	var value float64
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0
	}
	value, _ = strconv.ParseFloat(text, 64)
	return value
}

// blueprintGains is what a level of a research ship's development adds:
// effect, over attr_exp, to BLUEPRINT_ATTRS, and the attributes of
// effect_attr (ShipBluePrint:getTotalAdditions).
type blueprintGains struct {
	Effect     []float64       `json:"effect"`
	EffectAttr json.RawMessage `json:"effect_attr"`
}

var blueprintLevelGains = sync.OnceValue(func() map[uint32]blueprintGains {
	rows, err := gamedata.Table[blueprintGains]("ship_strengthen_blueprint")
	if err != nil {
		logger.WithFields("Ships").Warn("ship_strengthen_blueprint: " + err.Error())
	}
	return rows
})

// blueprintAttrExp is attr_exp, 100 for the five attributes of every row.
const blueprintAttrExp = 100

// blueprintAdditions are a research ship's, by its development.
func blueprintAdditions(config blueprintConfig, progress blueprintProgress) map[string]float64 {
	out, gains := map[string]float64{}, blueprintLevelGains()
	names := [5]string{"cannon", "torpedo", "antiaircraft", "air", "reload"} // ShipModAttr.BLUEPRINT_ATTRS
	add := func(id uint32, part float64) {
		for i, value := range gains[id].Effect {
			if i < len(names) {
				out[names[i]] += value * part / blueprintAttrExp
			}
		}
	}
	extra := func(id uint32) {
		var pairs [][]json.RawMessage
		if json.Unmarshal(gains[id].EffectAttr, &pairs) != nil {
			return // "" for none
		}
		for _, pair := range pairs {
			var name string
			if len(pair) == 2 && json.Unmarshal(pair[0], &name) == nil {
				out[name] += rawNumber(pair[1])
			}
		}
	}
	for _, id := range config.Strengthen[:progress.level] {
		add(id, 1)
		extra(id)
	}
	if int(progress.level) < len(config.Strengthen) {
		if need := config.levels[progress.level].NeedExp; need > 0 {
			add(config.Strengthen[progress.level], float64(progress.exp)/float64(need))
		}
	}
	for i := 0; i < progress.fate && i < len(config.Fate); i++ {
		extra(config.Fate[i])
	}
	return out
}

// develop gives a research ship what her development adds (Ship:getShipProperties,
// isBluePrintShip). It is added before the affinity, as a META ship's repairs
// are; she has no enhancement: her strengths are her development.
func (s *reconShip) develop(ctx context.Context, queries *db.Queries) error {
	config, ok := blueprintConfigs[shipGroup(s.ship.TemplateID)]
	if !ok {
		return nil
	}
	progress, err := shipBlueprintProgress(ctx, queries, config, s.ship.ID)
	if err != nil {
		return err
	}
	s.strengths, s.meta = nil, blueprintAdditions(config, progress)
	for name, value := range s.meta {
		s.meta[name] = calcFloor(value)
	}
	return nil
}

// weighShips are the commander's ships of those ids as the client has them,
// without the ones that aren't there any more.
func weighShips(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32) (map[uint32]weighedShip, error) {
	out := map[uint32]weighedShip{}
	owned, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil || len(owned) == 0 {
		return out, err
	}
	set, err := fleetTechAdditions(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	most, err := fleetTechMost(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	augments, err := queries.ListShipSpWeapons(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	for id, ship := range owned {
		s := reconShip{ship: ship}
		if s.strengths, err = queries.ListShipStrengths(ctx, id); err != nil {
			return nil, err
		}
		if s.retrofits, err = queries.ListShipTransforms(ctx, id); err != nil {
			return nil, err
		}
		if s.meta, err = metaAttrAdditions(ctx, queries, ship); err != nil {
			return nil, err
		}
		if err := s.develop(ctx, queries); err != nil {
			return nil, err
		}
		rows, err := queries.ListShipEquipments(ctx, id)
		if err != nil {
			return nil, err
		}
		s.slots = make([]uint32, shipEquipSlots)
		for _, row := range rows {
			if row.Pos >= 1 && row.Pos <= shipEquipSlots {
				s.slots[row.Pos-1] = row.EquipID
			}
		}
		var augment db.Spweapon
		for _, row := range augments {
			if row.ShipID == id {
				augment = row.Spweapon
			}
		}
		out[id] = weighShip(s, augment, set, most)
	}
	return out, nil
}

// weighShip is one of them, with the augment it wears (none for template 0)
// and the Fleet Technology bonuses set and whole.
func weighShip(s reconShip, augment db.Spweapon, set, most map[uint32]map[uint32]uint32) weighedShip {
	var gear wornGear
	for _, id := range activeEquipments(s.slots) {
		worn := wornGears()[id]
		gear.score += worn.score
		for i := range shipAttributes {
			gear.flat[i] += worn.flat[i]
			gear.rate[i] = max(gear.rate[i], worn.rate[i])
		}
	}
	if config, ok := spweapons[augment.TemplateID]; ok {
		for i, name := range shipAttributes {
			if name == config.Attribute1 {
				gear.flat[i] += config.Value1 + float64(augment.Attr1)
			}
			if name == config.Attribute2 {
				gear.flat[i] += config.Value2 + float64(augment.Attr2)
			}
		}
	}
	template := shipTemplateOf(s.ship.TemplateID)
	kind, best := template.Type, template.StarMax > 0 && template.Star >= template.StarMax
	if kind == shipTypeDaoQuV || kind == shipTypeDaoQuM {
		kind = shipTypeDestroyer
	}
	var ship weighedShip
	sum := gear.score
	for i, name := range shipAttributes {
		value := shipBaseProperty(s, i, name)
		if i == shipAttributeSpeed {
			value = value*(1+gear.rate[i]) + gear.flat[i]
		} else {
			value = calcFloor(calcFloor(value)*(1+gear.rate[i])) + gear.flat[i]
		}
		whole := value
		if best {
			value += float64(set[kind][uint32(i+1)])
			whole += float64(most[template.Type][uint32(i+1)]) // getTechNationMaxAddition goes by the ship's own type
		}
		ship.attrs[i] = value
		switch name {
		case "durability":
			sum += whole / 5
		case "hit", "dodge":
			sum += whole * 2
		case "armor", "luck":
		default:
			sum += whole
		}
	}
	for _, retrofit := range s.retrofits {
		scores := transforms[retrofit.TransformID].GearScore
		for level := 0; level < int(retrofit.Level) && level < len(scores); level++ {
			sum += scores[level]
		}
	}
	ship.power = math.Floor(sum)
	return ship
}
