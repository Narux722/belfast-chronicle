package game

import (
	"context"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// Encounters on the map. Before, every plain cell a
// fleet walked through rolled a fixed 5% plus ambush_ratio_extra, always an
// ambush, whatever the fleet.
//
// What the client fixes [client: model/vo/chapterleveldata.lua
// getAmbushRate, GetWillActiveAmbush; model/vo/chapter.lua existAmbush;
// model/vo/chaptercell/chapterfleet.lua getInvestSums,
// getEquipAmbushRateReduce; view/level/levelgrid.lua moveFleet;
// model/const/chapterconst.lua NeedClearStep]:
//   - a stage has encounters when is_ambush or is_air_attack is 1, and they
//     are off for the whole sortie when a surface fleet's recon (getInvestSums
//     over all its ships, sunk ones too) reaches avoid_require, and in
//     Clearing Mode;
//   - the rate on a cell is 0.05 + investigation_ratio / (investigation_ratio
//     + recon) / 4 × max(step - 1, 0) + the cell's and the stage's
//     ambush_ratio_extra / 10000, less the fleet's best ambush_extra / 10000
//     when those are 0, within [0, 1]; recon is (Σ Air + Dodge of the fleet's
//     ships afloat, with its cats)^(2/3), step the fleet's steps since its
//     last encounter (the client adds one per cell walked and sets it to 0
//     on an ambush or an airstrike: the server keeps step_count the same
//     way). The cell is rolled with the steps walked before it, the rate the
//     client shows for the next cell;
//   - ambush_event_ratio [[3001, w]]: with w / 10000 the encounter is the
//     airstrike box (box_data_template 3001, BoxAirStrike), else an ambush
//     fleet [W EN: Combat § Encounters, "ambush or airstrike"; the weight is
//     read from the data, the client doesn't use it]. The client opens the
//     box with OpBox (checkAnyInteractive) and plays doPlayAirStrike; the HP
//     the fleet loses is the local layer's (no source
//     gives a number);
//   - no encounter on enemy, elite, boss, ammo, box or start cells, nor on
//     a cell a fleet already triggered [W EN: Combat § Encounters; W CN:
//     侦查值与伏击; medium].
//
// A ship's Air and Dodge are Ship:getProperties with the fleet's cats: its
// stats at its level with its enhancement, affinity and retrofits
// (getShipProperties, as shipStats), its active equipment's values and best
// rate, its cats' talents and abilities (Commander:getAttrRatioAddition,
// getAttrValueAddition, getAbilitysAddition, updateAbilitys), and at max
// star the Fleet Technology bonus of its type (getTechNationAddition: the
// value set with CS_64009, else the total). Not counted: augment modules
// (GetSpWeapon) and the Research and META ships' own stat bonuses.
//
// Air control: the sortie's air dominance status takes 8% (Air
// Supremacy) or 5% (Air Superiority) off the ambush rate, as the client's
// own strategy texts say ("Your Ambush encounter rate is decreased by 8%",
// strategy_data_template 10011 arg 800; 10012 "by 5%", 500); the rate's
// formula on the client leaves it out, so it is taken off where the
// equipment's ambush_extra is (only on a cell without ambush_ratio_extra: a
// scripted cell keeps its odds). The status is the client's [client:
// model/vo/chapterleveldata.lua getFleetStates, getAirDominanceValue,
// getAirDominanceStg; support/helpers/calculation.lua
// calcAirDominanceValue, calcAirDominanceStatus; model/vo/ship.lua
// getAircraftCount; model/const/chapterconst.lua AirDominance]: on a stage
// with air_dominance (OPEN_AIR_DOMINANCE), the surface and submarine fleets'
// air values (each ship afloat's Air × the planes of its slots 1-3 by type,
// base_list, an empty slot counting as its default_equip_list gear, × p, q,
// s or t, × (0.8 + level × r / 100) / 100) against the stage's
// air_dominance × a / (their AA + a), in calcAirDominanceStatus' bands
// (gameset air_dominance_*); status 5 is air_dominance_level_1 (10011),
// 4 level_2 (10012).

const (
	talentAttrAir     = 5  // AttributeType.Air in CommanderConst.PROPERTIES (from 1)
	techAttrAir       = 5  // AttributeType.Air in TechnologyConst.TECH_NATION_ATTRS (from 1)
	techAttrDodge     = 9  // AttributeType.Dodge
	talentAttrAntiAir = 4  // AttributeType.AntiAircraft (both lists)
	shipTypeDestroyer = 1  // ShipType.QuZhu
	shipTypeDaoQuV    = 20 // ShipType.DaoQuV, counted as a destroyer by getTechNationAddition
	shipTypeDaoQuM    = 21 // ShipType.DaoQuM
	boxAirStrike      = 4  // ChapterConst.BoxAirStrike
	ambushBaseRate    = 0.05
)

// meowfficerAbilityIDs are the commander_attribute_template rows of
// command, tactic and support (Commander:updateAbilitys).
var meowfficerAbilityIDs = [3]uint32{101, 102, 103}

// meowfficerAbilityRates are commander_attribute_template's rate_<attr>, by
// ability.
var meowfficerAbilityRates = sync.OnceValue(func() map[uint32]map[string]any {
	rows, err := gamedata.Table[map[string]any]("commander_attribute_template")
	if err != nil {
		logger.WithFields("Chapter").Warn("commander_attribute_template: " + err.Error())
		return map[uint32]map[string]any{}
	}
	return rows
})

// meowfficerAbilities are a cat's command, tactic and support at its level:
// floor(value + value × (level - 1) × commander_grow_form_a /
// commander_grow_form_b).
func meowfficerAbilities(cat db.Meowfficer) [3]float64 {
	template := meowfficerTemplates[cat.TemplateID]
	gameset, _ := gamedata.Gameset()
	growA, growB := float64(gameset["commander_grow_form_a"]), float64(max(gameset["commander_grow_form_b"], 1))
	var abilities [3]float64
	for i, value := range [3]uint32{template.CommandValue, template.TacticValue, template.SupportValue} {
		v := float64(value)
		abilities[i] = math.Floor(v + v*float64(max(cat.Level, 1)-1)*growA/growB)
	}
	return abilities
}

// meowfficerAbilityAddition is getAbilitysAddition()[attr], in percent: (a -
// b / (Σ ability × rate_attr / 10000 + c)) × n, to three decimals.
func meowfficerAbilityAddition(cat db.Meowfficer, attr string) float64 {
	gameset, _ := gamedata.Gameset()
	sum := 0.0
	abilities := meowfficerAbilities(cat)
	for i, id := range meowfficerAbilityIDs {
		rate, _ := meowfficerAbilityRates()[id]["rate_"+attr].(float64)
		if rate/10000 > 0 {
			sum += abilities[i] * rate / 10000
		}
	}
	a, b, c, n := float64(gameset["commander_form_a"]), float64(gameset["commander_form_b"]), float64(gameset["commander_form_c"]), float64(gameset["commander_form_n"])
	return math.Round((a-b/(sum+c))*n*1000) / 1000
}

// meowfficerAttrBonus is what a fleet's cats add to one attribute of a ship
// in getProperties.
func meowfficerAttrBonus(cats []db.Meowfficer, template shipTemplate, attr string, talentAttr uint32) attrBonus {
	var bonus attrBonus
	for _, cat := range cats {
		bonus.flat += talentBonus(cat, talentAdditionNumber, talentAttr, template.Nationality, template.Type)
		ratio := talentBonus(cat, talentAdditionRatio, talentAttr, template.Nationality, template.Type)
		bonus.rate += (meowfficerAbilityAddition(cat, attr) + ratio/100) / 100
	}
	return bonus
}

// fleetTechAdditions are what getTechNationAddition gives a max star ship,
// by ship type and TECH_NATION_ATTRS index: the value set with CS_64009,
// else the bonuses' total (TechnologyNationProxy getShipAddition,
// getSetableAttrAdditionValueByTypeAttr).
func fleetTechAdditions(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]map[uint32]uint32, error) {
	additions, err := fleetTechMost(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	sets, err := queries.ListFleetTechAttrs(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	for _, set := range sets {
		if _, ok := additions[set.ShipType][set.AttrType]; ok {
			additions[set.ShipType][set.AttrType] = set.SetValue
		}
	}
	return additions, nil
}

// fleetTechMost are the same bonuses' totals, whatever the commander set
// (getTechNationMaxAddition).
func fleetTechMost(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]map[uint32]uint32, error) {
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	owned := make(map[uint32]techShipGroup, len(groups))
	for _, group := range groups {
		owned[group.GroupID] = techShipGroup{star: archiveStar(group), level: group.LvMax}
	}
	rows, err := queries.ListFleetTechs(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	techs := make(map[uint32]db.FleetTech, len(rows))
	for _, row := range rows {
		techs[row.GroupID] = row
	}
	return fleetTechMaxBonuses(owned, techs), nil
}

// reconShip is what getProperties reads of one ship.
type reconShip struct {
	ship      db.Ship
	strengths []db.ShipStrength
	retrofits []db.ShipTransform
	slots     []uint32
	meta      map[string]float64 // motor: a META ship's additions by attribute (metaAttrAdditions)
}

// metaAttrAdditions is MetaCharacter:getAttrAddition by attribute, what
// getShipProperties adds to a META ship before its affinity: the repairs
// done (getRepairAddition: cannon, torpedo, air and reload, none for a
// locked one) plus the repair_effect milestones its repair rate reached
// (getPercentageAddition: getRepairRate * 100 >= progress, any attribute,
// evasion too). Nil for any other ship.
func metaAttrAdditions(ctx context.Context, queries *db.Queries, ship db.Ship) (map[string]float64, error) {
	if _, meta := metaBreakouts[ship.TemplateID]; !meta {
		return nil, nil
	}
	group := ship.TemplateID / 10
	config, known := metaShips[group]
	if !known {
		return nil, nil
	}
	lab, err := metaLab()
	if err != nil {
		return nil, err
	}
	done, err := queries.ListMetaRepairs(ctx, ship.ID)
	if err != nil {
		return nil, err
	}
	levels, exp := metaRepairLevels(config, done)
	out := map[string]float64{}
	for i, list := range config.repairs() {
		for j, id := range list {
			if uint32(j) < levels[i]-1 {
				_, value, _ := metaAttrValue(lab.steps[id].EffectAttr)
				out[metaRepairAttrs[i]] += value
			}
		}
	}
	total := lab.ships[group].RepairTotalExp
	for _, effect := range lab.ships[group].RepairEffect {
		if len(effect) < 2 || total == 0 || uint64(exp)*100 < uint64(effect[0])*uint64(total) {
			continue
		}
		for _, pair := range lab.effects[effect[1]].EffectAttr {
			if attr, value, ok := metaAttrValue(pair); ok {
				out[attr] += value
			}
		}
	}
	return out, nil
}

// shipBaseProperty is getShipProperties' attribute (index in Ship.PROPERTIES,
// name): base and growth at its level, its enhancement, affinity and
// retrofits, as shipStats.
func shipBaseProperty(s reconShip, index int, name string) float64 {
	row := shipStatistics[s.ship.TemplateID]
	if index >= len(row.Attrs) || index >= len(row.AttrsGrowth) {
		return 0
	}
	value := row.Attrs[index] + (float64(s.ship.Level)-1)*row.AttrsGrowth[index]/1000
	if s.ship.Level > extraAttrLevelLimit && index < len(row.AttrsGrowthExtra) {
		value += float64(s.ship.Level-extraAttrLevelLimit) * row.AttrsGrowthExtra[index] / 1000
	}
	if template, ok := ownableShips[s.ship.TemplateID]; ok {
		strengthen := strengthens[template.StrengthenID]
		for _, strength := range s.strengths {
			for i, attr := range shipModAttrs {
				if attr.id != strength.AttrID || attr.name != name || i >= len(strengthen.Durability) || i >= len(strengthen.LevelExp) {
					continue
				}
				capped := min(strength.Exp, strengthen.Durability[i]*strengthen.LevelExp[i])
				value += calcFloor(float64(capped) / float64(max(shipModExpRatio(s.ship, strengthen, i), 1)))
			}
		}
	}
	value += s.meta[name] // motor: a META ship's repairs and milestones, before its affinity (getShipProperties)
	if intimacyStats[name] {
		value *= 1 + float64(intimacyBonus(s.ship.Intimacy, s.ship.Propose != 0))/10000
	}
	return value + transformBonus(s.retrofits, name)
}

// reconAttr is an attribute getProperties is read for: its index in
// Ship.PROPERTIES and its name, and its place in CommanderConst.PROPERTIES
// and TECH_NATION_ATTRS (from 1).
type reconAttr struct {
	index        int
	name         string
	talent, tech uint32
}

var (
	reconAir     = reconAttr{propertyAir, attributeAir, talentAttrAir, techAttrAir}
	reconDodge   = reconAttr{propertyDodge, attributeDodge, talentAttrDodge, techAttrDodge}
	reconAntiAir = reconAttr{propertyAntiAir, attributeAntiAir, talentAttrAntiAir, talentAttrAntiAir}
)

// shipReconProperty is getProperties(cats)[attr] of a ship.
func shipReconProperty(s reconShip, cats []db.Meowfficer, tech map[uint32]map[uint32]uint32, attr reconAttr) float64 {
	template := shipTemplateOf(s.ship.TemplateID)
	flat, rate := 0.0, 0.0
	for _, equip := range activeEquipments(s.slots) {
		e := equipEvasions[equip]
		switch attr.name {
		case attributeAir:
			flat, rate = flat+e.air, max(rate, e.airRate)
		case attributeAntiAir:
			flat, rate = flat+e.antiAir, max(rate, e.antiAirRate)
		default:
			flat, rate = flat+e.dodge, max(rate, e.dodgeRate)
		}
	}
	cat := meowfficerAttrBonus(cats, template, attr.name, attr.talent)
	value := calcFloor(calcFloor(shipBaseProperty(s, attr.index, attr.name))*(1+rate+cat.rate)) + cat.flat + flat
	if template.StarMax > 0 && template.Star >= template.StarMax {
		shipType := template.Type
		if shipType == shipTypeDaoQuV || shipType == shipTypeDaoQuM {
			shipType = shipTypeDestroyer
		}
		value += float64(tech[shipType][attr.tech])
	}
	return value
}

// equipType is an equipment's equip_data_statistics type (its base row's
// for an upgraded one).
func equipType(id uint32) uint32 {
	return equipEvasions[id].kind
}

// EquipType.AirDomainEquip and their gameset weights (p, q, s, t)
var airDomainWeights = map[uint32]string{7: "air_dominance_p", 8: "air_dominance_q", 9: "air_dominance_s", 12: "air_dominance_t"}

// shipAirDominance is calcAirDominanceValue for a ship of Air air: air ×
// Σ planes of slots 1-3 × their type's weight × (0.8 + level × r / 100) /
// 100 (AirDominate, which no gear has, left out).
func shipAirDominance(s reconShip, air float64) float64 {
	stats := shipStatistics[s.ship.TemplateID]
	gameset, _ := gamedata.Gameset()
	planes := 0.0
	for i := 0; i < 3 && i < len(stats.BaseList); i++ {
		equip := s.slots[i]
		if equip == 0 && i < len(stats.DefaultEquipList) {
			equip = stats.DefaultEquipList[i]
		}
		if weight, ok := airDomainWeights[equipType(equip)]; ok {
			planes += float64(stats.BaseList[i]) * float64(gameset[weight])
		}
	}
	return air * planes * (0.8 + float64(s.ship.Level)*float64(gameset["air_dominance_r"])/100) / 100
}

// airDominanceStatus is calcAirDominanceStatus: 0 no contest, 1 Air
// Incapability … 5 Air Supremacy.
func airDominanceStatus(value, chapter, antiAir float64) int {
	gameset, _ := gamedata.Gameset()
	a, x, y := float64(gameset["air_dominance_a"]), float64(gameset["air_dominance_x"]), float64(gameset["air_dominance_y"])
	chapter *= a / (antiAir + a)
	bands := func(top int) int {
		switch {
		case value <= chapter*0.5:
			return 1
		case value <= chapter*0.75:
			return 2
		case value <= chapter*1.3:
			return 3
		case top == 5 && value <= chapter*2:
			return 4
		}
		return top
	}
	near := func() int { // the enemy's power within y
		switch {
		case value <= chapter*0.75:
			return 2
		case value <= chapter*1.3:
			return 3
		}
		return 4
	}
	switch {
	case value == 0:
		if chapter <= x {
			return 0
		} else if chapter <= y {
			return 2
		}
		return 1
	case value <= x:
		if chapter <= x {
			return 0
		} else if chapter <= y {
			return near()
		}
		return bands(4)
	case value <= y:
		if chapter == 0 {
			return 4
		} else if chapter <= y {
			return near()
		}
		return bands(4)
	case chapter == 0:
		return 5
	}
	return bands(5)
}

// airControlReduce is what the sortie's air control takes off the ambush
// rate: the status strategy's arg / 10000 (air_dominance_level_<6 -
// status>; only Supremacy and Superiority have one).
func airControlReduce(status int) float64 {
	if status < 1 || status > 5 {
		return 0
	}
	gameset, _ := gamedata.Gameset()
	return strategyArg(gameset["air_dominance_level_"+strconv.Itoa(6-status)], 1) / 10000
}

// groupRecon is what the encounter rolls read of a fleet: getInvestSums of
// its ships afloat and of all of them, getEquipAmbushRateReduce, its ships
// afloat's air value (getFleetAirDominanceValue) and AA
// (getAntiAircraftSums), and what the sortie's air control takes off.
type groupRecon struct {
	afloat, all, ambushReduce float64
	airDominance, antiAir     float64
	airReduce                 float64
	// what the formation screen shows as aviation, without the augments
	// (Fleet:GetPropertiesSum; chapterfog.go)
	aviation float64
	// motor: the cats' ambush_doge (fleetcatskills.go)
	catAmbush float64
}

// readGroupRecon works a fleet's groupRecon out.
func readGroupRecon(ctx context.Context, queries *db.Queries, commanderID uint32, group *protobuf.GROUPINCHAPTER_P13, tech map[uint32]map[uint32]uint32) (groupRecon, error) {
	ships, err := groupShips(ctx, queries, commanderID, group)
	if err != nil {
		return groupRecon{}, err
	}
	cats, err := groupMeowfficers(ctx, queries, commanderID, group)
	if err != nil {
		return groupRecon{}, err
	}
	var recon groupRecon
	sumAfloat, sumAll := 0.0, 0.0
	for _, member := range group.GetShipList() {
		ship, ok := ships[member.GetId()]
		if !ok {
			continue
		}
		s := reconShip{ship: ship, slots: make([]uint32, shipEquipSlots)}
		if s.strengths, err = queries.ListShipStrengths(ctx, ship.ID); err != nil {
			return groupRecon{}, err
		}
		if s.meta, err = metaAttrAdditions(ctx, queries, ship); err != nil { // motor: a META ship's additions
			return groupRecon{}, err
		}
		if err := s.develop(ctx, queries); err != nil { // motor: a research ship's (shippower.go)
			return groupRecon{}, err
		}
		if s.retrofits, err = queries.ListShipTransforms(ctx, ship.ID); err != nil {
			return groupRecon{}, err
		}
		rows, err := queries.ListShipEquipments(ctx, ship.ID)
		if err != nil {
			return groupRecon{}, err
		}
		for _, row := range rows {
			if row.Pos >= 1 && row.Pos <= shipEquipSlots {
				s.slots[row.Pos-1] = row.EquipID
			}
		}
		for _, equip := range activeEquipments(s.slots) {
			recon.ambushReduce = max(recon.ambushReduce, equipEvasions[equip].ambushExtra/10000)
		}
		air := shipReconProperty(s, cats, tech, reconAir)
		value := air + shipReconProperty(s, cats, tech, reconDodge)
		sumAll += value
		recon.aviation += math.Floor(air)
		if member.GetHpRant() > 0 {
			sumAfloat += value
			recon.airDominance += shipAirDominance(s, air)
			recon.antiAir += shipReconProperty(s, cats, tech, reconAntiAir)
		}
	}
	recon.afloat, recon.all = math.Pow(sumAfloat, 2.0/3), math.Pow(sumAll, 2.0/3)
	fleetCats, err := readFleetCats(ctx, queries, commanderID, group, false) // motor: the cats' ambush_doge (fleetcatskills.go)
	if err != nil {
		return groupRecon{}, err
	}
	recon.catAmbush = (*chapterSession)(nil).catBest(fleetCats, catSkillAmbushDodge)
	return recon, nil
}

// encounterOdds are what a move's encounter rolls read: whether encounters
// are on, and the moving fleet's recon.
type encounterOdds struct {
	active bool
	recon  groupRecon
}

// readEncounterOdds works a move's encounterOdds out (GetWillActiveAmbush,
// the moving fleet's recon).
func (game *Game) readEncounterOdds(ctx context.Context, commanderID uint32, session *chapterSession, groupID uint32) (encounterOdds, error) {
	template := session.template
	if session.loopMode() || !template.isAmbush && !template.isAirAttack {
		return encounterOdds{}, nil
	}
	tech, err := fleetTechAdditions(ctx, game.DB.Queries, commanderID)
	if err != nil {
		return encounterOdds{}, err
	}
	odds := encounterOdds{active: true}
	airValue, antiAir := 0.0, 0.0
	for _, group := range session.info.GetMainGroupList() {
		recon, err := readGroupRecon(ctx, game.DB.Queries, commanderID, group, tech)
		if err != nil {
			return encounterOdds{}, err
		}
		if recon.all >= float64(template.avoidRequire) {
			return encounterOdds{}, nil
		}
		if group.GetId() == groupID {
			odds.recon = recon
		}
		airValue, antiAir = airValue+recon.airDominance, antiAir+recon.antiAir
	}
	// the submarine fleets count in the air control too (getAirDominanceValue)
	for _, group := range session.info.GetSubmarineGroupList() {
		recon, err := readGroupRecon(ctx, game.DB.Queries, commanderID, group, tech)
		if err != nil {
			return encounterOdds{}, err
		}
		airValue, antiAir = airValue+recon.airDominance, antiAir+recon.antiAir
	}
	if template.airDominance > 0 {
		odds.recon.airReduce = airControlReduce(airDominanceStatus(airValue, float64(template.airDominance), antiAir))
	}
	return odds, nil
}

// ambushRate is Chapter:getAmbushRate on (row, column) after steps steps.
func (session *chapterSession) ambushRate(recon groupRecon, steps uint32, row, column uint32) float64 {
	template := session.template
	ratio := float64(template.investigationRatio)
	term := 0.0
	if ratio+recon.afloat > 0 {
		term = ratio / (ratio + recon.afloat) / 4
	}
	extra := 0.0
	for _, e := range template.ambushRatios {
		if e.anyCell || e.row == row && e.column == column {
			extra += float64(e.ratio) / 10000
		}
	}
	rate := ambushBaseRate + term*float64(max(int(steps)-1, 0)) + extra
	if extra == 0 {
		rate -= recon.ambushReduce + recon.airReduce
	}
	rate *= 1 - min(recon.catAmbush, 1) // motor: the cats' ambush_doge (fleetcatskills.go)
	return min(max(rate, 0), 1)
}

// encounterCell is whether an encounter may spring on (row, column): a plain
// cell (grids kind 0), empty and not triggered before.
func (session *chapterSession) encounterCell(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	cell := session.cell(row, column)
	if cell == nil || cell.GetItemType() != attachNone || session.occupied(row, column) {
		return nil
	}
	for _, grid := range session.template.grids {
		if grid.row == row && grid.column == column && grid.kind != 0 {
			return nil
		}
	}
	for _, key := range session.ambushed {
		if key == [2]uint32{row, column} {
			return nil
		}
	}
	return cell
}

// springEncounter rolls the encounter on (row, column) entered after steps
// steps since the fleet's last one: an ambush fleet or the airstrike box.
func (session *chapterSession) springEncounter(odds encounterOdds, steps, row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	if !odds.active {
		return nil
	}
	cell := session.encounterCell(row, column)
	if cell == nil || rand.Float64() >= session.ambushRate(odds.recon, steps, row, column) {
		return nil
	}
	template := session.template
	if template.isAirAttack {
		for _, strike := range template.airStrikes {
			if rand.IntN(10000) < int(strike[1]) {
				session.ambushed = append(session.ambushed, [2]uint32{row, column})
				setCell(cell, attachBox, strike[0], cellFlagActive)
				return cell
			}
		}
	}
	if !template.isAmbush || len(template.ambushes) == 0 {
		return nil
	}
	session.ambushed = append(session.ambushed, [2]uint32{row, column})
	setCell(cell, attachAmbush, template.ambushes[rand.IntN(len(template.ambushes))], cellFlagAmbush)
	return cell
}

// airStrike is the airstrike box opened (OpBox): each ship afloat loses the
// local layer's share of its HP, never sinking.
func airStrike(group *protobuf.GROUPINCHAPTER_P13, reply *protobuf.SC_13104) {
	damage := enemyAirStrikeDamageExt() // motor: an extension point (motor_ext.go)
	if damage == 0 {
		return
	}
	for _, ship := range group.ShipList {
		if ship.GetHpRant() == 0 {
			continue
		}
		ship.HpRant = proto.Uint32(max(ship.GetHpRant(), damage+1) - damage)
		reply.ShipUpdate = append(reply.ShipUpdate, &protobuf.SHIPINCHAPTER_P13{Id: ship.Id, HpRant: ship.HpRant})
	}
}
