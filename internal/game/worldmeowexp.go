package game

// Meowfficer EXP in Operation Siren's battles (battle_cost_template 51:
// cat_exp_award 1, so BattleGateWorld reads commander_exp for the cats of
// the fleet and of the submarine fleet). The CN wiki's formula (公式合集):
// in Operation Siren the enemy's term is 0, there is only the map's, which
// is world_expedition_data exp_commander_world for the zone's corrosion
// (1 for 1-2, 2 for 3-4, 3 for 5-6, 4 for 7; 大型作战/奖励 lists the
// same), with each cat's Rising Star talent as in the campaign. The engine
// gave none.

import (
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// worldCatExp is exp_commander_world by enemy: {difficulty, exp}.
var worldCatExp = sync.OnceValue(func() map[uint32][][2]uint32 {
	rows, err := gamedata.Table[struct {
		ExpCommanderWorld [][2]uint32 `json:"exp_commander_world"`
	}]("world_expedition_data")
	exps := map[uint32][][2]uint32{}
	if err != nil {
		return exps
	}
	for id, row := range rows {
		exps[id] = row.ExpCommanderWorld
	}
	return exps
})

// worldBattleCatExp gives the cats of the fleets that fought a won battle
// against enemy on a zone of difficulty their EXP, SC_40004.commander_exp.
func (tx *Tx) worldBattleCatExp(fleets []*worldFleet, enemy, difficulty uint32) ([]*protobuf.COMMANDER_EXP, error) {
	base := uint32(0)
	for _, entry := range worldCatExp()[enemy] {
		if entry[0] == difficulty {
			base = entry[1]
		}
	}
	if base == 0 {
		return nil, nil
	}
	owned, err := ownedMeowfficers(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	var list []*protobuf.COMMANDER_EXP
	for _, fleet := range fleets {
		for _, slot := range fleet.Commanders {
			cat, ok := owned[slot.ID]
			if !ok {
				continue
			}
			ratio := talentBonus(cat, talentAdditionRatio, talentAttrBattleExp, 0, 0)
			exp := uint32(calcFloor(float64(base) * (1 + ratio/10000)))
			list = append(list, &protobuf.COMMANDER_EXP{CommanderId: proto.Uint32(cat.ID), Exp: proto.Uint32(exp)})
			level, rest := addMeowfficerExp(cat, exp)
			if level == cat.Level && rest == cat.Exp {
				continue
			}
			if err := tx.SetMeowfficerLevel(tx.ctx, db.SetMeowfficerLevelParams{Level: level, Exp: rest, CommanderID: tx.commanderID, ID: cat.ID}); err != nil {
				return nil, err
			}
		}
	}
	return list, nil
}
