package game

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The fleets' map strategies. The client works out what a
// fleet can use as [client: model/vo/chaptercell/chapterfleet.lua
// getStrategies, getOwnStrategies, achievedStrategy, consumeOneStrategy]:
//   - its own: each ship's ship_data_statistics strategy_list, every ship of
//     the fleet, sunk ones too (getShips(true)), plus its cats' "strategy"
//     skills;
//   - plus the ones picked from boxes (GROUPINCHAPTER box_strategy_list,
//     stgPicked);
//   - less the own ones used (ship_strategy_list, stgUsed);
//   - using one takes it from its own while it has some, from the picked
//     ones otherwise.
// The server keeps the two lists the same way, so a resync or a login gives
// back what the client counted (before, it sent neither: a used strategy came
// back after a login, and the boxes' never showed up).
//
// The cats' strategy skills aren't in the engine's data:
// commander_skill_effect_template has two, rows 3 and 100113, both Exchange
// location (9) with conditions on the fleet and the map [client: sharecfg/
// commander_skill_effect_template.lua, effect_type "strategy", args {9, 1}].
// No box and no ship gives 9, so it is never counted against the fleet (as
// before) and always comes out of its own.

// strategy_data_template types (ChapterConst.StgType*)
const (
	stgTypeForm                 = 1
	stgTypeConsume              = 2
	stgTypeFleetPassive         = 6 // StgTypeBindFleetPassive: the Flare Shells of the night maps
	stgTypeBindSupportConsume   = 7
	strategyCatOnly             = strategyExchange // the cats' only strategy
	strategyRepairPercentArgPos = 2                // arg {[2] = 10}: "Restore 10% HP"
)

// strategyTemplate is a strategy_data_template row: its type and its arg (a
// Lua table, a list or a {position: value} map).
type strategyTemplate struct {
	Type uint32          `json:"type"`
	Arg  json.RawMessage `json:"arg"`
}

var strategyTemplates = sync.OnceValue(func() map[uint32]strategyTemplate {
	rows, err := gamedata.Table[strategyTemplate]("strategy_data_template")
	if err != nil {
		logger.WithFields("Chapter").Warn("strategy_data_template: " + err.Error())
		return map[uint32]strategyTemplate{}
	}
	return rows
})

// strategyArg is the strategy's arg at position pos (from 1), 0 if missing.
func strategyArg(id uint32, pos int) float64 {
	raw := strategyTemplates()[id].Arg
	var list []float64
	if json.Unmarshal(raw, &list) == nil {
		if pos >= 1 && pos <= len(list) {
			return list[pos-1]
		}
		return 0
	}
	var table map[string]float64
	if json.Unmarshal(raw, &table) == nil {
		return table[strconv.Itoa(pos)]
	}
	return 0
}

// strategyList reads a STRATEGYINFO list as id -> count.
func strategyList(list []*protobuf.STRATEGYINFO_P13) map[uint32]uint32 {
	counts := map[uint32]uint32{}
	for _, info := range list {
		counts[info.GetId()] += info.GetCount()
	}
	return counts
}

// setStrategy sets id's count in a STRATEGYINFO list.
func setStrategy(list *[]*protobuf.STRATEGYINFO_P13, id, count uint32) {
	for _, info := range *list {
		if info.GetId() == id {
			info.Count = proto.Uint32(count)
			return
		}
	}
	*list = append(*list, &protobuf.STRATEGYINFO_P13{Id: proto.Uint32(id), Count: proto.Uint32(count)})
}

// ownStrategies is getOwnStrategies without the cats: the strategy_list of
// every ship of group (sunk ones too).
func ownStrategies(group *protobuf.GROUPINCHAPTER_P13, byID map[uint32]db.Ship) map[uint32]uint32 {
	own := map[uint32]uint32{}
	for _, member := range group.GetShipList() {
		ship, ok := byID[member.GetId()]
		if !ok {
			continue
		}
		for _, entry := range shipStatistics[ship.TemplateID].StrategyList {
			own[entry[0]] += entry[1]
		}
	}
	return own
}

// groupShips reads the ships of group.
func groupShips(ctx context.Context, queries *db.Queries, commanderID uint32, group *protobuf.GROUPINCHAPTER_P13) (map[uint32]db.Ship, error) {
	var ids []uint32
	for _, ship := range group.GetShipList() {
		ids = append(ids, ship.GetId())
	}
	return shipsByID(ctx, queries, commanderID, ids)
}

// strategyCount is getStrategies' count of id for group: own + picked - used.
func strategyCount(group *protobuf.GROUPINCHAPTER_P13, own map[uint32]uint32, id uint32) uint32 {
	count := own[id] + strategyList(group.GetBoxStrategyList())[id]
	used := strategyList(group.GetShipStrategyList())[id]
	if used >= count {
		return 0
	}
	return count - used
}

// consumeStrategy is consumeOneStrategy: one more used of its own while it
// has some (the cats' strategy counts as its own), one picked less otherwise.
func consumeStrategy(group *protobuf.GROUPINCHAPTER_P13, own map[uint32]uint32, id uint32) {
	if own[id] > 0 || id == strategyCatOnly {
		setStrategy(&group.ShipStrategyList, id, strategyList(group.GetShipStrategyList())[id]+1)
		return
	}
	if picked := strategyList(group.GetBoxStrategyList())[id]; picked > 0 {
		setStrategy(&group.BoxStrategyList, id, picked-1)
	}
}

// spendPassiveStrategies takes one of each that works by itself in the fleet's battles
// ("during the next $1 battle(s)"), won or lost [client: ChapterLevelData:writeBack].
func spendPassiveStrategies(group *protobuf.GROUPINCHAPTER_P13) {
	for id, count := range strategyList(group.GetBoxStrategyList()) {
		if count > 0 && strategyTemplates()[id].Type == stgTypeFleetPassive {
			setStrategy(&group.BoxStrategyList, id, count-1)
		}
	}
}

// pickStrategy is achievedStrategy: count more of id picked from a box.
func pickStrategy(group *protobuf.GROUPINCHAPTER_P13, id, count uint32) {
	setStrategy(&group.BoxStrategyList, id, strategyList(group.GetBoxStrategyList())[id]+count)
}

// emergencyRepair is StrategyRepair (4): "Restore 10% HP to all ships in
// your current fleet", arg [2] = 10, to the ships afloat; the client won't
// use it when every ship is sunk or at full HP (canUseStrategy), and
// neither does the server.
func (session *chapterSession) emergencyRepair(group *protobuf.GROUPINCHAPTER_P13) *protobuf.SC_13104 {
	if !slices.ContainsFunc(group.GetShipList(), func(ship *protobuf.SHIPINCHAPTER_P13) bool {
		return ship.GetHpRant() > 0 && ship.GetHpRant() < fullHP
	}) {
		return opReply(errRefused)
	}
	heal := uint32(strategyArg(strategyRepair, strategyRepairPercentArgPos) * fullHP / 100)
	reply := opReply(nil)
	for _, ship := range group.ShipList {
		if ship.GetHpRant() == 0 {
			continue
		}
		ship.HpRant = proto.Uint32(min(ship.GetHpRant()+heal, fullHP))
		reply.ShipUpdate = append(reply.ShipUpdate, &protobuf.SHIPINCHAPTER_P13{Id: ship.Id, HpRant: ship.HpRant})
	}
	return reply
}
