package game

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The fleets of a sortie on a campaign map. CS_13101's
// FLEET_INFO has three kinds of team (Chapter.PackEliteFleetInfo,
// TrackingCommand): main_team the surface fleets, submarine_team the
// submarine fleets (FleetType.Submarine, FleetProxy's fleets 11 and 12 on a
// SelectFleet chapter), support_team the support fleet (FleetType.Support,
// the chapter's elite fleet 4: carriers, or submarines on a
// submarine_support stage) [client: controller/command/stage/
// trackingcommand.lua; model/vo/chapter.lua]. They come back in
// CURRENTCHAPTERINFO main_group_list, submarine_group_list and
// support_group_list, one ChapterFleet each, all looked up by id
// (ChapterLevelData:update, getFleetById) [client: model/vo/
// chapterleveldata.lua]: a submarine fleet keeps its fleet id (11, 12;
// from 11 on a CustomFleet chapter, whose elite teams come without one);
// the support fleet, which the map never shows (LevelGrid skips it), takes
// supportGroupID. Which ids the official server gives them is not known
// (no capture): these keep them apart from the surface fleets' and name
// the submarine fleets as the client does (Fleet.DEFAULT_NAME).
//
// A fleet's ammo is getFleetAmmo: the stage's ammo_total for a surface
// fleet, ammo_submarine for a submarine one, plus getShipAmmo of its ships
// (the highest for a surface fleet, their sum for a submarine one, 0 for
// support) [client: chapterleveldata.lua getFleetAmmo; chaptercell/
// chapterfleet.lua getShipAmmo]; a ship's (Ship:getShipAmmo) is its
// ship_data_statistics ammo, plus the ammo of its skills' skill_benefit_
// template rows (effect[1]) that are active (BENEFIT_SKILL with no limit or
// its team's ship count as limit[1], BENEFIT_EQUIP with one of its
// equipment in limit), plus its active equipment's equip_parameters.ammo
// [client: model/vo/ship.lua getShipAmmo, IsBenefitSkillActive,
// getAllSkills, GetEquipmentSkills]. A sortie starts with that much ammo
// (EN wiki). Not modeled: getAllSkills' trigger skills (the
// AddBuff of skill effects) and an augment's skill; no skill_benefit_
// template row giving ammo is one of them (the three that give ammo are
// the ship skills 152370 and 11460 and Round Shot's 60120).
//
// Submarine fleets start on the stage's AttachBorn_Sub cells (grids kind 16),
// in order.

// supportGroupID numbers the support fleets: no client fleet has it (the
// submarine fleets are numbered from submarineFleetID, Fleet.SUBMARINE_FLEET_ID)
const supportGroupID = 21

// Ship.BENEFIT_SKILL / BENEFIT_EQUIP
const (
	benefitSkill = 2
	benefitEquip = 3
)

// sortieFleet is a fleet entering the map, with getShipAmmo of its ships.
type sortieFleet struct {
	team     *protobuf.TEAM_INFO
	shipAmmo uint32
}

// sortieFleets are a sortie's fleets by kind.
type sortieFleets struct {
	main, submarine, support []sortieFleet
	lent                     bool // motor: main is the stage's, not the commander's (npcsquads.go)
}

// mainFleets is a sortie of surface fleets only, their ships without ammo
// of their own.
func mainFleets(teams []*protobuf.TEAM_INFO) sortieFleets {
	var fleets sortieFleets
	for _, team := range teams {
		fleets.main = append(fleets.main, sortieFleet{team: team})
	}
	return fleets
}

// skillBenefit is a skill_benefit_template row a ship's ammo reads.
type skillBenefit struct {
	kind    uint32
	ammo    uint32   // effect[1]
	hunting uint32   // effect[2], getHuntingLv (chapterhunting.go)
	limit   []uint32 // a team's ship count (BENEFIT_SKILL) or equipment ids (BENEFIT_EQUIP)

	// motor: world_extra_effect[1], the AP discount of Operation Siren's
	// submarine order (WorldMapShip GetStaminaDiscount, worldsubmarine.go)
	worldDiscount uint32
}

// skillBenefits are skill_benefit_template's BENEFIT_SKILL and BENEFIT_EQUIP
// rows by id (a skill id followed by its level in two digits).
var skillBenefits = sync.OnceValue(func() map[uint32]skillBenefit {
	rows, err := gamedata.Table[struct {
		Type   uint32          `json:"type"`
		Effect json.RawMessage `json:"effect"`
		Limit  json.RawMessage `json:"limit"`
		World  json.RawMessage `json:"world_extra_effect"` // motor: worldsubmarine.go
	}]("skill_benefit_template")
	benefits := map[uint32]skillBenefit{}
	if err != nil {
		return benefits
	}
	for id, row := range rows {
		if row.Type != benefitSkill && row.Type != benefitEquip {
			continue
		}
		benefit := skillBenefit{kind: row.Type}
		var effect []float64
		if json.Unmarshal(row.Effect, &effect) == nil && len(effect) > 0 {
			benefit.ammo = uint32(effect[0])
			if len(effect) > 1 {
				benefit.hunting = uint32(effect[1])
			}
		}
		_ = json.Unmarshal(row.Limit, &benefit.limit) // an empty table is {}
		var world []float64                           // motor: worldsubmarine.go
		if json.Unmarshal(row.World, &world) == nil && len(world) > 0 {
			benefit.worldDiscount = uint32(world[0])
		}
		benefits[id] = benefit
	}
	return benefits
})

// skillBenefitID is tonumber(skill .. string.format("%.2d", level)).
func skillBenefitID(skill, level uint32) uint32 {
	if level >= 100 {
		return skill*1000 + level
	}
	return skill*100 + level
}

// equipSkill is an equip_data_statistics skill_id's first [skill, level].
func equipSkill(raw json.RawMessage) [2]uint32 {
	var skills [][]uint32
	if json.Unmarshal(raw, &skills) != nil || len(skills) == 0 || len(skills[0]) < 2 {
		return [2]uint32{}
	}
	return [2]uint32{skills[0][0], skills[0][1]}
}

// shipAmmo is Ship:getShipAmmo for a ship with skills, the equipment in its
// slots, and teamShips ships of its team type in its fleet.
func shipAmmo(ship db.Ship, skills []db.ShipSkill, slots []uint32, teamShips int) uint32 {
	ammo := shipStatistics[ship.TemplateID].Ammo
	for _, benefit := range activeBenefits(skills, slots, teamShips) {
		ammo += benefit.ammo
	}
	for _, equip := range activeEquipments(slots) {
		ammo += equipEvasions[equip].ammo
	}
	return ammo
}

// activeBenefits are the skill_benefit_template rows of a ship's skills and
// its equipment's (getAllSkills) that IsBenefitSkillActive keeps.
func activeBenefits(skills []db.ShipSkill, slots []uint32, teamShips int) []skillBenefit {
	levels := map[uint32]uint32{} // getAllSkills: the ship's, then its equipment's
	for _, skill := range skills {
		levels[skill.SkillID] = skill.Level
	}
	active := activeEquipments(slots)
	for _, equip := range active {
		if skill := equipEvasions[equip].skill; skill[0] != 0 {
			levels[skill[0]] = skill[1]
		}
	}
	var benefits []skillBenefit
	for skill, level := range levels {
		benefit, ok := skillBenefits()[skillBenefitID(skill, level)]
		if !ok {
			continue
		}
		switch benefit.kind {
		case benefitSkill:
			if len(benefit.limit) > 0 && benefit.limit[0] != uint32(teamShips) {
				continue
			}
		case benefitEquip:
			if !slices.ContainsFunc(slots, func(equip uint32) bool { return equip != 0 && slices.Contains(benefit.limit, equip) }) {
				continue
			}
		}
		benefits = append(benefits, benefit)
	}
	return benefits
}

// teamShipAmmo is ChapterFleet:getShipAmmo for a team of kind (the highest
// of its ships for a surface fleet, the sum for a submarine one).
func teamShipAmmo(ctx context.Context, queries *db.Queries, commanderID uint32, team *protobuf.TEAM_INFO, submarine bool) (uint32, error) {
	ids := team.GetShipList()
	ships, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil {
		return 0, err
	}
	skills, err := queries.ListShipSkillsByID(ctx, db.ListShipSkillsByIDParams{CommanderID: commanderID, Ids: ids})
	if err != nil {
		return 0, err
	}
	bySkill := map[uint32][]db.ShipSkill{}
	for _, skill := range skills {
		bySkill[skill.ShipID] = append(bySkill[skill.ShipID], skill)
	}
	teams := map[string]int{} // prepareShips: the ships of each team type
	for _, id := range ids {
		if ship, ok := ships[id]; ok {
			teams[shipTeams[shipTemplateOf(ship.TemplateID).Type]]++
		}
	}
	total := uint32(0)
	for _, id := range ids {
		ship, ok := ships[id]
		if !ok {
			continue
		}
		rows, err := queries.ListShipEquipments(ctx, ship.ID)
		if err != nil {
			return 0, err
		}
		slots := make([]uint32, shipEquipSlots)
		for _, row := range rows {
			if row.Pos >= 1 && row.Pos <= shipEquipSlots {
				slots[row.Pos-1] = row.EquipID
			}
		}
		ammo := shipAmmo(ship, bySkill[ship.ID], slots, teams[shipTeams[shipTemplateOf(ship.TemplateID).Type]])
		if submarine {
			total += ammo
		} else {
			total = max(total, ammo)
		}
	}
	return total, nil
}

// withShipAmmo fills each surface and submarine fleet's shipAmmo.
func (fleets sortieFleets) withShipAmmo(ctx context.Context, queries *db.Queries, commanderID uint32) (sortieFleets, error) {
	for _, kind := range []struct {
		list      []sortieFleet
		submarine bool
	}{{fleets.main, false}, {fleets.submarine, true}} {
		for i := range kind.list {
			ammo, err := teamShipAmmo(ctx, queries, commanderID, kind.list[i].team, kind.submarine)
			if err != nil {
				return fleets, err
			}
			kind.list[i].shipAmmo = ammo
		}
	}
	return fleets, nil
}

// newGroup is a fleet's GROUPINCHAPTER_P13 at pos with ammo.
func newGroup(team *protobuf.TEAM_INFO, id uint32, pos *protobuf.CHAPTERCELLPOS_P13, ammo uint32) *protobuf.GROUPINCHAPTER_P13 {
	group := &protobuf.GROUPINCHAPTER_P13{
		Id:        proto.Uint32(id),
		Pos:       pos,
		StepCount: proto.Uint32(0),
		Bullet:    proto.Uint32(ammo),
		// where it entered: a submarine fleet's hunting range and its
		// teleports start from it (chapterfleet.lua getHuntingRange,
		// levelstageview.lua SwitchSubTeleportBottomStage); (0, 0) put the
		// submarine's range in a corner
		StartPos:      cellPos(pos.GetRow(), pos.GetColumn()),
		MoveStepDown:  proto.Uint32(0),
		KillCount:     proto.Uint32(0),
		FleetId:       proto.Uint32(id),
		VisionLv:      proto.Uint32(0),
		CommanderList: teamMeowfficers(team),
	}
	for _, ship := range team.GetShipList() {
		group.ShipList = append(group.ShipList, &protobuf.SHIPINCHAPTER_P13{Id: proto.Uint32(ship), HpRant: proto.Uint32(fullHP)})
	}
	return group
}

// placeSupportFleets puts a sortie's submarine fleets on the stage's
// submarine starts (bornSub, in order; past them at 0,0) and its support
// fleets off the map.
func placeSupportFleets(info *protobuf.CURRENTCHAPTERINFO, template *chapterTemplate, fleets sortieFleets, bornSub []*protobuf.CHAPTERCELLINFO_P13) {
	for i, fleet := range fleets.submarine {
		pos := cellPos(0, 0)
		if i < len(bornSub) {
			pos = cellPos(bornSub[i].GetPos().GetRow(), bornSub[i].GetPos().GetColumn())
		}
		id := fleet.team.GetId()
		if id == 0 {
			id = submarineFleetID + uint32(i)
		}
		info.SubmarineGroupList = append(info.SubmarineGroupList, newGroup(fleet.team, id, pos, template.ammoSubmarine+fleet.shipAmmo))
	}
	for i, fleet := range fleets.support {
		info.SupportGroupList = append(info.SupportGroupList, newGroup(fleet.team, supportGroupID+uint32(i), cellPos(0, 0), 0))
	}
}

// submarineGroup is the sortie's submarine fleet (GetSubmarineFleet: the
// first one with a ship afloat, isValid), nil without one.
func (session *chapterSession) submarineGroup() *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.GetSubmarineGroupList() {
		if slices.ContainsFunc(group.GetShipList(), func(ship *protobuf.SHIPINCHAPTER_P13) bool { return ship.GetHpRant() > 0 }) {
			return group
		}
	}
	return nil
}

// groupShipsAfloat are byID's ships of group with hp left (ChapterFleet:
// getShips(false), hpRant > 0): the ones getFleetCost reads.
func groupShipsAfloat(group *protobuf.GROUPINCHAPTER_P13, byID map[uint32]db.Ship) map[uint32]db.Ship {
	ships := map[uint32]db.Ship{}
	for _, inChapter := range group.GetShipList() {
		if ship, ok := byID[inChapter.GetId()]; ok && inChapter.GetHpRant() > 0 {
			ships[ship.ID] = ship
		}
	}
	return ships
}

// aidingSubmarines are the submarine fleet's ships in a battle's statistics
// (byID): BattleGateScenario.Exit adds them to the battle when the
// submarines aided it (statistics.submarineAid), sunk ones too
// (getShipsByTeam(Submarine, true)); none when they didn't [client:
// mod/battle/command/gate/battlegatescenario.lua].
func (session *chapterSession) aidingSubmarines(byID map[uint32]db.Ship) map[uint32]db.Ship {
	group := session.submarineGroup()
	if group == nil {
		return nil
	}
	ships := map[uint32]db.Ship{}
	for _, inChapter := range group.GetShipList() {
		if ship, ok := byID[inChapter.GetId()]; ok {
			ships[ship.ID] = ship
		}
	}
	return ships
}

// settleSubmarineAid is writeBack's submarineAid part: the submarine
// fleet's ships keep the hp they ended the battle with and it spends one
// ammo [client: chapterleveldata.lua writeBack]. The strategy that calls it
// out of its range waits for the strategies.
func (session *chapterSession) settleSubmarineAid(stats []*protobuf.STATISTICSINFO, aiding map[uint32]db.Ship) {
	group := session.submarineGroup()
	if group == nil || len(aiding) == 0 {
		return
	}
	for _, stat := range stats {
		for _, inChapter := range group.ShipList {
			if _, ok := aiding[stat.GetShipId()]; ok && inChapter.GetId() == stat.GetShipId() {
				inChapter.HpRant = proto.Uint32(min(stat.GetHpRest(), fullHP))
			}
		}
	}
	group.Bullet = proto.Uint32(group.GetBullet() - min(group.GetBullet(), 1))
}

// supportSubmarineOil is the oil a submarine_support stage adds to the
// sortie with a support fleet (gameset submarine_support_oil_consume,
// TrackingCommand), 0 otherwise.
func supportSubmarineOil(template *chapterTemplate, fleets sortieFleets) uint32 {
	if template.supportNum == 0 || !template.submarineSupport || len(fleets.support) == 0 {
		return 0
	}
	return submarineSupportOil()
}

// submarineSupportOil is gameset submarine_support_oil_consume.
var submarineSupportOil = sync.OnceValue(func() uint32 {
	gameset, err := gamedata.Gameset()
	if err != nil {
		return 0
	}
	return gameset["submarine_support_oil_consume"]
})

// nonEmptyTeams are the teams with ships (an elite fleet comes padded with
// empty ones).
func nonEmptyTeams(teams []*protobuf.TEAM_INFO) []*protobuf.TEAM_INFO {
	var out []*protobuf.TEAM_INFO
	for _, team := range teams {
		if len(team.GetShipList()) > 0 {
			out = append(out, team)
		}
	}
	return out
}

// sortieSupportFleets are a sortie's fleets: the surface teams it already
// checked (main), plus its submarine and support teams. On a CustomFleet
// chapter they come from the elite fleet checkEliteFleet kept (types,
// counts, limits, cats); on a SelectFleet one the submarine teams are
// FleetProxy's (checkSubmarineTeams) and the support team the chapter's
// elite one (checkEliteFleet, which keeps only it there). No ship goes in
// two fleets. Each fleet's ships' ammo is read (withShipAmmo).
func sortieSupportFleets(ctx context.Context, queries *db.Queries, commanderID uint32, template *chapterTemplate, fleet, elite *protobuf.FLEET_INFO, main []*protobuf.TEAM_INFO) (sortieFleets, error) {
	fleets := mainFleets(main)
	if len(template.squad) > 0 { // motor: the ships the stage lends go alone (npcsquads.go)
		fleets.main[0].shipAmmo, fleets.lent = template.squadAmmo(), true
		return fleets, nil
	}
	var submarine, support []*protobuf.TEAM_INFO
	if elite != nil {
		submarine, support = nonEmptyTeams(elite.GetSubmarineTeam()), nonEmptyTeams(elite.GetSupportTeam())
	} else {
		submarine = nonEmptyTeams(fleet.GetSubmarineTeam())
		if err := checkSubmarineTeams(ctx, queries, commanderID, template, submarine); err != nil {
			return fleets, err
		}
		if len(nonEmptyTeams(fleet.GetSupportTeam())) > 0 {
			kept, err := checkEliteFleet(ctx, queries, commanderID, template, &protobuf.FLEET_INFO{SupportTeam: fleet.GetSupportTeam()})
			if err != nil {
				return fleets, err
			}
			support = nonEmptyTeams(kept.GetSupportTeam())
		}
	}
	var ids []uint32
	for _, team := range main {
		ids = append(ids, team.GetShipList()...)
	}
	for _, team := range submarine {
		fleets.submarine = append(fleets.submarine, sortieFleet{team: team})
		ids = append(ids, team.GetShipList()...)
	}
	for _, team := range support {
		fleets.support = append(fleets.support, sortieFleet{team: team})
		ids = append(ids, team.GetShipList()...)
	}
	if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
		return fleets, errRefused
	}
	return fleets.withShipAmmo(ctx, queries, commanderID)
}

// checkSubmarineTeams checks a SelectFleet sortie's submarine teams: at most
// the chapter's submarine_num, owned submarines (team type submarine), their
// cats as checkTeamMeowfficers.
func checkSubmarineTeams(ctx context.Context, queries *db.Queries, commanderID uint32, template *chapterTemplate, teams []*protobuf.TEAM_INFO) error {
	if len(teams) == 0 {
		return nil
	}
	if uint32(len(teams)) > template.submarineNum {
		return errRefused
	}
	var ids []uint32
	for _, team := range teams {
		ids = append(ids, team.GetShipList()...)
	}
	ships, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		ship, ok := ships[id]
		if !ok || shipTeams[shipTemplateOf(ship.TemplateID).Type] != teamSubmarine {
			return errRefused
		}
	}
	return checkTeamMeowfficers(ctx, queries, commanderID, teams, false)
}
