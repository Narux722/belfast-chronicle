package game

// The skills that raise the EXP a battle gives. No Lua of the client's combat
// reads them: their buffs only carry exp_ratio by level and the ship_type it
// is for (gamecfg/buff/buff_10170, 10230, 10590, 13970 and 16523), and the
// server's exp is what the client adds.
//
//   - whose: the ships that fought, the submarines' fleet among them, and not
//     only the flagship's ("your Carriers", "SSs and SSVs that participated in
//     the battle"; the wikis, "the same fleet as this ship");
//   - how they add up: the skills' rates together ("these effects stack
//     additively", EN wiki, Experience; JP wiki, アーガス: 40 % with Langley,
//     Houshou and Argus), the same one twice at most (the skill's own text),
//     and with the events' ("stack additively with other experience-boosting
//     effects", EN wiki). A recording of the game has it on top of the rank and
//     the morale: 839 = 666 x 1.2 x 1.05, with Langley's first level;
//   - 13970's table only has type 8, and its text in the three wikis and in the
//     game says submarines and submarine carriers.

import (
	"context"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

// expSkill is a skill's percent more EXP by level, and for which ship types.
type expSkill struct {
	percent [10]float64
	types   []uint32
}

var expSkills = map[uint32]expSkill{
	10170: {[10]float64{5, 6.1, 7.2, 8.3, 9.4, 10.5, 11.6, 12.7, 13.8, 15}, []uint32{6, 7}},     // First-Generation Carrier: Langley, Houshou
	10230: {[10]float64{6, 7.3, 8.6, 9.9, 11.2, 12.5, 13.8, 15.2, 16.6, 18}, []uint32{1}},       // Prototype Destroyer: Amazon
	10590: {[10]float64{5, 6.1, 7.2, 8.3, 9.4, 10.5, 11.6, 12.7, 13.8, 15}, []uint32{2, 3, 18}}, // Prototype Cruiser: Yuubari
	13970: {[10]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []uint32{8, 17}},                        // Follow My Lead... Please!: Nürnberg
	16520: {[10]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []uint32{6, 7}},                         // Glory's Trailblazer: Argus (its buff 16523)
}

// expSkillStack is how many of the same skill count.
const expSkillStack = 2

// battleExpSkills reads the EXP skills of the ships of a battle; the function
// it gives is the percent more a ship of them gets.
func battleExpSkills(ctx context.Context, queries *db.Queries, commanderID uint32, ships map[uint32]db.Ship) (func(db.Ship) float64, error) {
	var owners []uint32
	for _, ship := range ships {
		if slices.ContainsFunc(ownableShips[ship.TemplateID].Skills, func(id uint32) bool { return expSkills[id].types != nil }) {
			owners = append(owners, ship.ID)
		}
	}
	if len(owners) == 0 {
		return func(db.Ship) float64 { return 0 }, nil
	}
	skills, err := queries.ListShipSkillsByID(ctx, db.ListShipSkillsByIDParams{CommanderID: commanderID, Ids: owners})
	if err != nil {
		return nil, err
	}
	percents := map[uint32][]float64{}
	for _, skill := range skills {
		if config := expSkills[skill.SkillID]; config.types != nil && skill.Level > 0 {
			percents[skill.SkillID] = append(percents[skill.SkillID], config.percent[min(skill.Level, 10)-1])
		}
	}
	byType := map[uint32]float64{}
	for id, rates := range percents {
		slices.Sort(rates)
		slices.Reverse(rates)
		for _, rate := range rates[:min(len(rates), expSkillStack)] {
			for _, kind := range expSkills[id].types {
				byType[kind] += rate
			}
		}
	}
	return func(ship db.Ship) float64 { return byType[shipStatistics[ship.TemplateID].Type] }, nil
}
