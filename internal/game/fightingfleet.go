package game

// The fleet of a campaign battle. Both fleets of a sortie can stand on an enemy at the
// same time: a Siren fleet catches one of them while the other attacks. Which one fights is
// the player's choice, and changing fleets on the map is never told to the server; the
// battle's own messages tell it, with its ships: ship_id_list as it begins (CS_40001) and
// the statistics as it ends (CS_40003) [client: controller/command/stage/
// chapteropcommand.lua (OpSwitch returns before sending), beginstagecommand.lua,
// finishstagecommand.lua].

import (
	"slices"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// fightingGroup is the fleet that has any of those ships, else the active one.
func (session *chapterSession) fightingGroup(ships []uint32) *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.GetMainGroupList() {
		for _, ship := range group.GetShipList() {
			if slices.Contains(ships, ship.GetId()) {
				return group
			}
		}
	}
	return session.activeGroup()
}

// shipsFought are the ships of a battle's statistics.
func shipsFought(statistics []*protobuf.STATISTICSINFO) []uint32 {
	ships := make([]uint32, len(statistics))
	for i, stat := range statistics {
		ships[i] = stat.GetShipId()
	}
	return ships
}
