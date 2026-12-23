package game

// The Meowfficers' map skills (motor, 2026-12-06), as the official
// server has them. A fleet's cats bring their skill's effect_tactic rows
// (commander_skill_template; commander_skill_effect_template: effect_type,
// args, condition) [client: model/vo/chaptercell/chapterfleet.lua
// updateCommanderSkills, getHuntingRange; model/vo/chapterleveldata.lua
// triggerSkill, triggerCheck; model/vo/fleetskill.lua;
// view/level/chapteractions/fleetaiaction.lua]. A skill counts when all its
// conditions hold and it is a submarine one ("insubteam") exactly when the
// fleet is the submarine fleet:
//   - "count" [types, min, max]: afloat ships of those types; "vang_count"
//     [min, max]: afloat vanguard; "dd_head": the first afloat vanguard is a
//     DD (ShipType.BundleList.quzhu: 1, 20, 21); "pos" [n]: the cat is in
//     slot n; "around_enemy" [d, types]: an enemy of those expedition types
//     within d (Manhattan) of the fleet; "around_land" [d]: a cell that isn't
//     walkable within d; "around_combat_ally" [d]: another fleet on an enemy
//     within d.
// What the client reads itself is the hunting range (hunt_lv adds its
// args[1] levels, ChapterFleet:getHuntingRange): exact. The rest the
// official server applies and no source gives the numbers of [stat, base,
// step, cap] (the JP wiki: "スキルの計算式 現在検証中"; the CN wiki points to
// a page that isn't there); deduced, the same for every one: the value is
// min(base + stat / step / 100, cap / 100), stat the cat's Directives (101),
// Tactics (102) or Logistics (103) at its level (Commander:updateAbilitys):
//   - ambush_doge ("Decreases the fleet's chance of running into an
//     Ambush", the table's spelling; the client's TypeAmbushDodge
//     "ambush_dodge" never matches it): the fleet's ambush rate × (1 − value);
//   - airfight_doge ("a chance to completely evade the Airstrike"): the
//     airstrike box does nothing with that chance;
//   - torpedo_power_up ("Increases the DMG dealt to enemy fleets while in
//     Attack Mode"): the submarine's strike × (1 + value), its cap raised from
//     20 % to 25 % ("Some Meowfficers can improve the maximum up to 25%",
//     EN wiki, Combat § Attack Mode);
//   - attack ["torpedo"|"airfight"|"cannon", stat, chance, coefficient, max]
//     ("15.0% chance to launch a preemptive strike when engaging any non-Boss
//     fleet ... based on the stat as well as the Level and Fleet Power of
//     both sides"): when a move ends on a non-boss enemy, chance / 10000; the
//     HP it takes is the submarine's formula with the skill's coefficient
//     (coefficient × √(fleet power) + 0.25 × (average level − enemy level) %,
//     between 3 % and max / 100 %), sent as a fleet act with the effect id
//     (FleetAIAction plays the cat and the strike);
//   - move_speed: the server doesn't hold moves to the fleet's speed.

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// commander_skill_effect_template effect_type values
const (
	catSkillHuntLv         = "hunt_lv"
	catSkillTorpedoPowerUp = "torpedo_power_up"
	catSkillAmbushDodge    = "ambush_doge"
	catSkillAirDodge       = "airfight_doge"
	catSkillAttack         = "attack"
)

// catSkillEffect is a commander_skill_effect_template row.
type catSkillEffect struct {
	EffectType string              `json:"effect_type"`
	Args       []json.RawMessage   `json:"args"`
	Condition  [][]json.RawMessage `json:"condition"`
}

var catSkillEffects = sync.OnceValue(func() map[uint32]catSkillEffect {
	rows, err := gamedata.Table[catSkillEffect]("commander_skill_effect_template")
	if err != nil {
		logger.WithFields("Meowfficer").Warn("commander_skill_effect_template: " + err.Error() + " (no map skills)")
	}
	return rows
})

var catSkillTactics = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		EffectTactic []uint32 `json:"effect_tactic"`
	}]("commander_skill_template")
	tactics := map[uint32][]uint32{}
	if err != nil {
		return tactics
	}
	for id, row := range rows {
		tactics[id] = row.EffectTactic
	}
	return tactics
})

// fleetCatSkill is one effect a cat of a fleet brings.
type fleetCatSkill struct {
	id     uint32
	effect catSkillEffect
	cat    db.Meowfficer
	pos    uint32
}

// fleetCats are a fleet's cats' skill effects and its ships.
type fleetCats struct {
	group   *protobuf.GROUPINCHAPTER_P13
	ships   map[uint32]db.Ship
	skills  []fleetCatSkill
	subTeam bool
}

// readFleetCats reads a fleet's cats and ships.
func readFleetCats(ctx context.Context, queries *db.Queries, commanderID uint32, group *protobuf.GROUPINCHAPTER_P13, subTeam bool) (fleetCats, error) {
	fleet := fleetCats{group: group, subTeam: subTeam}
	if group == nil || len(group.GetCommanderList()) == 0 {
		return fleet, nil
	}
	owned, err := ownedMeowfficers(ctx, queries, commanderID)
	if err != nil {
		return fleet, err
	}
	for _, slot := range group.GetCommanderList() {
		cat, ok := owned[slot.GetId()]
		if !ok {
			continue
		}
		for _, id := range catSkillTactics()[cat.SkillID] {
			if effect, ok := catSkillEffects()[id]; ok {
				fleet.skills = append(fleet.skills, fleetCatSkill{id: id, effect: effect, cat: cat, pos: slot.GetPos()})
			}
		}
	}
	if len(fleet.skills) > 0 {
		if fleet.ships, err = groupShips(ctx, queries, commanderID, group); err != nil {
			return fleet, err
		}
	}
	return fleet, nil
}

// afloatShips are a fleet's ships still afloat, in its order, the team of
// each alongside.
func (fleet fleetCats) afloatShips() (ships []db.Ship, teams []string) {
	for _, member := range fleet.group.GetShipList() {
		ship, ok := fleet.ships[member.GetId()]
		if !ok || member.GetHpRant() == 0 {
			continue
		}
		ships = append(ships, ship)
		teams = append(teams, shipTeams[shipTemplateOf(ship.TemplateID).Type])
	}
	return ships, teams
}

// catNumber reads a condition or arg number.
func catNumber(raw json.RawMessage) float64 { return luaNumber(raw) }

// catTriggered is Chapter:triggerSkill's filter for one effect: its
// submarine-ness matches the fleet's and every condition holds (session
// nil: none of the map ones).
func (session *chapterSession) catTriggered(fleet fleetCats, skill fleetCatSkill) bool {
	inSub := false
	for _, cond := range skill.effect.Condition {
		var kind string
		if len(cond) >= 2 && json.Unmarshal(cond[0], &kind) == nil && kind == "insubteam" && catNumber(cond[1]) == 1 {
			inSub = true
		}
	}
	if inSub != fleet.subTeam {
		return false
	}
	ships, teams := fleet.afloatShips()
	at := [2]int{int(fleet.group.GetPos().GetRow()), int(fleet.group.GetPos().GetColumn())}
	near := func(row, column uint32, d float64) bool {
		return math.Abs(float64(int(row)-at[0]))+math.Abs(float64(int(column)-at[1])) <= d
	}
	for _, cond := range skill.effect.Condition {
		var kind string
		if len(cond) == 0 || json.Unmarshal(cond[0], &kind) != nil {
			return false
		}
		switch kind {
		case "insubteam":
		case "dd_head":
			ok := false
			for i, team := range teams {
				if team == teamVanguard {
					ok = isDestroyerType(shipTemplateOf(ships[i].TemplateID).Type)
					break
				}
			}
			if !ok {
				return false
			}
		case "vang_count":
			n := 0.0
			for _, team := range teams {
				if team == teamVanguard {
					n++
				}
			}
			if len(cond) < 3 || n < catNumber(cond[1]) || n > catNumber(cond[2]) {
				return false
			}
		case "count":
			var types []uint32
			if len(cond) < 4 || json.Unmarshal(cond[1], &types) != nil {
				return false
			}
			n := 0.0
			for _, ship := range ships {
				for _, t := range types {
					if shipTemplateOf(ship.TemplateID).Type == t {
						n++
						break
					}
				}
			}
			if n < catNumber(cond[2]) || n > catNumber(cond[3]) {
				return false
			}
		case "pos":
			if len(cond) < 2 || float64(skill.pos) != catNumber(cond[1]) {
				return false
			}
		case "around_enemy":
			if session == nil || len(cond) < 3 {
				return false
			}
			var types []uint32
			if json.Unmarshal(cond[2], &types) != nil {
				types = []uint32{uint32(catNumber(cond[2]))}
			}
			found := false
			for _, cell := range session.fleetsOnMap() { // motor: the AI fleets too (chapterchampions.go)
				if !isFleetCell(cell) || !near(cell.GetPos().GetRow(), cell.GetPos().GetColumn(), catNumber(cond[1])) {
					continue
				}
				for _, t := range types {
					if expeditionTemplates[cell.GetItemId()].Type == t {
						found = true
					}
				}
			}
			if !found {
				return false
			}
		case "around_land":
			if session == nil || len(cond) < 2 {
				return false
			}
			found := false
			for _, grid := range session.template.grids {
				if !grid.walkable && near(grid.row, grid.column, catNumber(cond[1])) {
					found = true
				}
			}
			if !found {
				return false
			}
		case "around_combat_ally":
			if session == nil || len(cond) < 2 {
				return false
			}
			found := false
			for _, other := range session.info.GetMainGroupList() {
				pos := other.GetPos()
				if other.GetId() != fleet.group.GetId() && isEnemyCell(session.cell(pos.GetRow(), pos.GetColumn())) && near(pos.GetRow(), pos.GetColumn(), catNumber(cond[1])) {
					found = true
				}
			}
			if !found {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// isDestroyerType is ShipType.IsTypeQuZhu.
func isDestroyerType(t uint32) bool { return t == 1 || t == 20 || t == 21 }

// catSkillValue is a [stat, base, step, cap] effect's value for its cat:
// min(base + stat / step / 100, cap / 100) (deduced, see above); 0 for any
// other args.
func catSkillValue(skill fleetCatSkill) float64 {
	args := skill.effect.Args
	if len(args) < 4 {
		return 0
	}
	stat := int(catNumber(args[0])) - 101
	if stat < 0 || stat > 2 {
		return 0
	}
	step := catNumber(args[2])
	if step <= 0 {
		return 0
	}
	value := catNumber(args[1]) + meowfficerAbilities(skill.cat)[stat]/step/100
	return min(value, catNumber(args[3])/100)
}

// catSum adds args[1] of the fleet's triggered effects of kind (hunt_lv).
func (session *chapterSession) catSum(fleet fleetCats, kind string) uint32 {
	total := 0.0
	for _, skill := range fleet.skills {
		if skill.effect.EffectType == kind && len(skill.effect.Args) > 0 && session.catTriggered(fleet, skill) {
			total += catNumber(skill.effect.Args[0])
		}
	}
	return uint32(total)
}

// catBest is the highest value of the fleet's triggered effects of kind.
func (session *chapterSession) catBest(fleet fleetCats, kind string) float64 {
	best := 0.0
	for _, skill := range fleet.skills {
		if skill.effect.EffectType == kind && session.catTriggered(fleet, skill) {
			best = max(best, catSkillValue(skill))
		}
	}
	return best
}

// catPreemptiveStrike rolls the fleet's attack effects when its move ended
// on a non-boss enemy: the first that comes up hits it, as a fleet act.
func (session *chapterSession) catPreemptiveStrike(fleet fleetCats, reply *protobuf.SC_13104, roll func() float64) {
	pos := fleet.group.GetPos()
	cell := session.enemyAt(pos.GetRow(), pos.GetColumn()) // motor: an AI fleet too (chapterchampions.go)
	if cell == nil || !strikable(cell) {
		return
	}
	for _, skill := range fleet.skills {
		args := skill.effect.Args
		if skill.effect.EffectType != catSkillAttack || len(args) < 5 || !session.catTriggered(fleet, skill) {
			continue
		}
		if roll()*10000 >= catNumber(args[2]) {
			continue
		}
		ships, _ := fleet.afloatShips()
		power, level := 0.0, 0.0
		for _, ship := range ships {
			power += shipCombatPower(db.GuildOperationShip{TemplateID: ship.TemplateID, Level: ship.Level})
			level += float64(ship.Level)
		}
		if len(ships) > 0 {
			level /= float64(len(ships))
		}
		percent := catNumber(args[3])*math.Sqrt(power) + 0.25*(level-float64(expeditionTemplates[cell.GetItemId()].Level))
		rate := uint32(min(max(math.Round(percent*100), subStrikeMinRate), catNumber(args[4])))
		damageEnemy(cell, rate)
		reply.FleetActList = append(reply.FleetActList, &protobuf.AI_ACT_P13{
			AiPos:                  cellPos(pos.GetRow(), pos.GetColumn()),
			TargetPos:              cellPos(pos.GetRow(), pos.GetColumn()),
			MapUpdate:              []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(cell)},
			CommanderSkillEffectId: proto.Uint32(skill.id),
		})
		return
	}
}

// catAirStrikeDodged rolls the fleet's airfight_doge: true when the
// airstrike misses.
func (session *chapterSession) catAirStrikeDodged(fleet fleetCats, roll func() float64) bool {
	chance := session.catBest(fleet, catSkillAirDodge)
	return chance > 0 && roll() < chance
}

// catRandom is the rolls' source.
func catRandom() float64 { return rand.Float64() }
