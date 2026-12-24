package game

// The stages played with ships the game lends: the four fights of the skirmish
// of Approaching Storm, 1250031 to 1250034 ("The event will use NPC ships
// instead of your own" [W EN: Approaching Storm]). Their chapter_template
// npc_data names the npc_squad_template rows.
//
// What the client fixes [client: model/vo/chapter.lua getNpcShipByType; model/
// vo/chapterleveldata.lua update; model/vo/chaptercell/chapterfleet.lua
// fetchShipVO; model/vo/npcship.lua; view/battle/levelscene.lua
// OnLevelInfoPanelConfirm; controller/command/stage/trackingcommand.lua]:
//   - a squad of type 1 is the whole fleet: the stage opens with no window to
//     pick one, and CS_13101 carries the fleets of the last sortie, if there
//     was one. They aren't the ones that go: whatever comes there is left alone;
//   - each ship of a fleet on the map is looked for among the squads' first, by
//     its number, that is its ship_data_template id, and then in the dock. The
//     map has to come with those numbers;
//   - they earn no EXP and no affinity and spend no morale (NpcShip), and wear
//     what the ship comes with (equip_id_1 to 3). A battle's answer can't name
//     one in ship_exp_list: the client looks for each of those in the dock alone
//     (FinishStageCommand.addShipsExp). The MVP is told, as any battle's: the
//     results take it from the fleet on the map.
//
// So nothing of the commander's ships changes with them, and a ship of the dock
// that had one of their numbers wouldn't be it.
//
// The number and the order the official server gives the fleet aren't known (no
// capture). Inferred: the first fleet, that every commander has (the client
// keeps the fleets of a sortie for the next one, GetRegularFleetIds), the main
// ships before the vanguard as Fleet:ChangeToElite puts them. Inferred too: the
// commander's own EXP of these battles, by how many ships fight, as any other's.
//
// The squads of type 2 go along with the commander's fleet while a mission,
// task_id, is open (LevelFleetView:onConfirm): no stage has one, and they aren't
// read.

import (
	"encoding/json"
	"maps"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// npcSquadFleet is npc_squad_template's type of a squad that is the whole
// fleet (getNpcShipByType(1)).
const npcSquadFleet = 1

// npcSquad is an npc_squad_template row, its ships by [ship, level].
type npcSquad struct {
	Type     uint32      `json:"type"`
	Vanguard [][2]uint32 `json:"vanguard_list"`
	Main     [][2]uint32 `json:"main_list"`
}

// npcSquads are the squads, none in a region without the table.
var npcSquads = sync.OnceValue(func() map[uint32]npcSquad {
	var rows map[uint32]npcSquad
	if _, err := gamedata.Feature(gamedata.Load("npc_squad_template", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("npc_squad_template: " + err.Error())
		return nil
	}
	return rows
})

// stageSquad are the ships a stage is played with, by its npc_data; none when
// they are the commander's.
func stageSquad(npcData json.RawMessage) []db.Ship {
	var ships []db.Ship
	for _, id := range gamedata.IDs(npcData) {
		squad := npcSquads()[id]
		if squad.Type != npcSquadFleet {
			continue
		}
		for _, ship := range slices.Concat(squad.Main, squad.Vanguard) {
			ships = append(ships, db.Ship{ID: ship[0], TemplateID: ship[0], Level: ship[1]})
		}
	}
	return ships
}

// squadTeams is the fleet of a stage played with lent ships.
func (template *chapterTemplate) squadTeams() []*protobuf.TEAM_INFO {
	team := &protobuf.TEAM_INFO{Id: proto.Uint32(1)}
	for _, ship := range template.squad {
		team.ShipList = append(team.ShipList, ship.ID)
	}
	return []*protobuf.TEAM_INFO{team}
}

// squadAmmo is ChapterFleet:getShipAmmo of the stage's lent ships.
func (template *chapterTemplate) squadAmmo() uint32 {
	teams := map[string]int{}
	for _, ship := range template.squad {
		teams[shipTeams[shipTemplateOf(ship.TemplateID).Type]]++
	}
	ammo := uint32(0)
	for _, ship := range template.squad {
		stats := shipTemplateOf(ship.TemplateID)
		equips := stats.equips()
		slots := make([]uint32, shipEquipSlots)
		copy(slots, equips[:])
		ammo = max(ammo, shipAmmo(ship, nil, slots, teams[shipTeams[stats.Type]]))
	}
	return ammo
}

// squadShips are lent ships by id.
type squadShips map[uint32]db.Ship

// squadShips are the ships on the map that the stage lends, none on a sortie
// of the commander's own.
func (session *chapterSession) squadShips() squadShips {
	if session == nil || len(session.template.squad) == 0 {
		return nil
	}
	squad := squadShips{}
	for _, ship := range session.template.squad {
		for _, group := range session.info.GetMainGroupList() {
			if slices.ContainsFunc(group.GetShipList(), func(member *protobuf.SHIPINCHAPTER_P13) bool { return member.GetId() == ship.ID }) {
				squad[ship.ID] = ship
			}
		}
	}
	return squad
}

// own are the ids that aren't of a lent ship: the ones to look for in the dock.
func (squad squadShips) own(ids []uint32) []uint32 {
	if len(squad) == 0 {
		return ids
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id uint32) bool {
		_, lent := squad[id]
		return lent
	})
}

// with are the commander's ships and the lent ones: a whole fleet.
func (squad squadShips) with(own map[uint32]db.Ship) map[uint32]db.Ship {
	if len(squad) == 0 {
		return own
	}
	fleet := maps.Clone(own)
	if fleet == nil {
		fleet = map[uint32]db.Ship{}
	}
	maps.Copy(fleet, squad)
	return fleet
}

// in counts the lent ships of a battle's statistics.
func (squad squadShips) in(stats []*protobuf.STATISTICSINFO) int {
	count := 0
	for _, stat := range stats {
		if _, lent := squad[stat.GetShipId()]; lent {
			count++
		}
	}
	return count
}
