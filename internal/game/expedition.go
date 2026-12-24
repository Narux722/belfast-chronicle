package game

// motor: the Manjuu Chronicles of the Manjuu Celebration Plaza (activity type 73,
// EXPEDITION: 30712), seven maps of hexagons to explore.
//
// What the client fixes [client: view/activity/jiujiuexpedition/
// jiujiuexpeditiongameview.lua; mod/battle/command/gate/battlegaterewardperform.lua;
// controller/command/activity/activityoperationcommand.lua (EXPEDITION);
// model/vo/drop.lua (virtual_type 15); activity_event_chequer]:
//   - config_data is the maps: the size of each (chequer_map, rows and columns), the cells
//     it lacks (empty_grid), how many are ordinary, chests and battles, and the battles'
//     expeditions (list_boss);
//   - data1 is the map (0 with all of them explored), data2 the cell the Manjuu is on,
//     data3 the Exploration Points, data4 the battle won whose prize waits, data1_list the
//     cells: 0 unexplored, 1 an ordinary one, 2 a chest, 4 a battle with its expedition
//     from the fifth bit on, and 8 more once its prize was taken;
//   - CS_11202 cmd 1 goes to arg1, an unexplored cell next to one whose prize was taken
//     (any one to begin a map), for a point: number is what it holds. cmd 2 takes the prize
//     of arg1: number is the cell and the map, another one when it was the last cell. cmd 3
//     is a battle over, arg1 its rank and arg2 the cell. cmd 0 asks for the activity, which
//     the page needs when it opens.
//
// The points [client: gametip jiujiu_expedition_help; wiki CN, the event's page: 217 at
// most until the seventh day]: 11 for each of the first seven days, and the missions'.
// With 31 cells a map they are the cells of the seven.
//
// What the cells give [wiki CN: the event's page]: "a little coins, oil, T3 parts" the
// ordinary ones; "a T3 retrofit blueprint, an SR Cat Box, 100 Cognitive Chips" the chests;
// "Series 3 blueprints" the battles, the same with rank S and A.
//
// Inferred: how much of each. The wiki's own estimate of the ordinary ones is some 30 oil
// or 50 to 60 coins a cell, with a third of the cells for each of the three; the chests
// split the same way, and a battle gives one blueprint.

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeExpedition  = 73 // ACTIVITY_TYPE_EXPEDITION
	vitemTypeExploration    = 15
	expeditionDailyPoints   = 11
	expeditionDailyDays     = 7
	expeditionCellOpen      = 1 // ActivityConst.EXPEDITION_TYPE_*
	expeditionCellChest     = 2
	expeditionCellBattle    = 4
	expeditionCellGot       = 8
	expeditionCellStageBits = 4
)

var (
	errExpeditionMap    = refusal{"no activity_event_chequer row", resultFailed}
	errExpeditionCell   = refusal{"not a cell to go to", resultFailed}
	errExpeditionPoints = refusal{"no Exploration Points left", resultFailed}
	errExpeditionPrize  = refusal{"no prize to take in that cell", resultFailed}
)

type expeditionMap struct {
	Size    []uint32   `json:"chequer_map"`
	Empty   [][]uint32 `json:"empty_grid"`
	Normal  int        `json:"chequer_normal"`
	Chests  int        `json:"chequer_box"`
	Battles []uint32   `json:"list_boss"`
}

var expeditionMaps = sync.OnceValue(func() map[uint32]expeditionMap {
	rows, _ := gamedata.Table[expeditionMap]("activity_event_chequer")
	return rows
})

// expeditionPrizes are what a cell of a kind gives, one of them at random.
var expeditionPrizes = map[uint32][][]uint32{
	expeditionCellOpen: {
		{dropTypeResource, 1, 55}, {dropTypeResource, 1, 55}, {dropTypeResource, 1, 55}, {dropTypeResource, 1, 55}, {dropTypeResource, 1, 55},
		{dropTypeResource, 2, 30}, {dropTypeResource, 2, 30}, {dropTypeResource, 2, 30}, {dropTypeResource, 2, 30}, {dropTypeResource, 2, 30},
		{dropTypeItem, 17003, 1}, {dropTypeItem, 17013, 1}, {dropTypeItem, 17023, 1}, {dropTypeItem, 17033, 1}, {dropTypeItem, 17043, 1},
	},
	expeditionCellChest: {
		{dropTypeItem, 18003, 1}, {dropTypeItem, 18013, 1}, {dropTypeItem, 18023, 1}, {dropTypeItem, 18033, 1},
		{dropTypeItem, 20013, 1}, {dropTypeItem, 20013, 1}, {dropTypeItem, 20013, 1}, {dropTypeItem, 20013, 1},
		{dropTypeItem, 15008, 100}, {dropTypeItem, 15008, 100}, {dropTypeItem, 15008, 100}, {dropTypeItem, 15008, 100},
	},
	expeditionCellBattle: {{dropTypeItem, 42020, 1}},
}

// expeditionItems are the Exploration Points, by item.
var expeditionItems = sync.OnceValue(func() map[uint32]uint32 {
	items := map[uint32]uint32{}
	rows, _ := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	for id, row := range rows {
		if row.VirtualType == vitemTypeExploration && activityConfigs[row.LinkID].Type == activityTypeExpedition {
			items[id] = row.LinkID
		}
	}
	return items
})

// addExplorationPoints adds the points a mission gives.
func (tx *Tx) addExplorationPoints(id, count uint32, now time.Time) error {
	config, open := openActivity(expeditionItems()[id], now)
	if !open {
		return tx.AddVirtualItem(id, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	state.Data3 += count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// expedition is where a commander's exploration stands. The row keeps the map in data1
// (0 not begun, one more than the maps with all explored), the points of the missions in
// data3 and the rest as the client reads it.
type expedition struct {
	*db.CommanderActivity
	maps []uint32
	expeditionMap
}

func expeditionOf(config activityConfig, state *db.CommanderActivity) (expedition, error) {
	run := expedition{CommanderActivity: state}
	_ = json.Unmarshal(config.ConfigData, &run.maps)
	state.Data1 = max(state.Data1, 1)
	if run.explored() {
		return run, nil
	}
	run.expeditionMap = expeditionMaps()[run.maps[state.Data1-1]]
	if len(run.Size) < 2 {
		return run, errExpeditionMap
	}
	state.Data1List = padded(state.Data1List, int(run.Size[0]*run.Size[1]))
	return run, nil
}

func (run expedition) explored() bool { return int(run.Data1) > len(run.maps) }

// cells are the ones a map has.
func (row expeditionMap) cells() int { return row.Normal + row.Chests + len(row.Battles) }

// exists tells whether the map has the cell, by place (from 1).
func (row expeditionMap) exists(cell uint32) bool {
	return cell >= 1 && cell <= row.Size[0]*row.Size[1] && !slices.ContainsFunc(row.Empty, func(at []uint32) bool {
		return len(at) >= 2 && (at[0]-1)*row.Size[1]+at[1] == cell
	})
}

// beside tells whether two cells of a map touch: getGridSideOpen's rule, where the odd
// columns sit half a cell lower.
func (row expeditionMap) beside(a, b uint32) bool {
	width := int(row.Size[1])
	av, ah, bv, bh := (int(a)-1)/width, (int(a)-1)%width+1, (int(b)-1)/width, (int(b)-1)%width+1
	switch down, side := bv-av, bh-ah; {
	case side == 0:
		return down == 1 || down == -1
	case side != 1 && side != -1:
		return false
	case ah%2 == 1:
		return down == 0 || down == 1
	default:
		return down == 0 || down == -1
	}
}

// points are the ones left: each cell explored took one.
func (run expedition) points(config activityConfig, now time.Time) uint32 {
	earned := run.Data3 + expeditionDailyPoints*uint32(min(max(activityDayIndex(config, now), 1), expeditionDailyDays))
	used := 0
	for i := range min(int(run.Data1)-1, len(run.maps)) {
		used += expeditionMaps()[run.maps[i]].cells()
	}
	for _, cell := range run.Data1List {
		if cell != 0 {
			used++
		}
	}
	return earned - min(uint32(used), earned)
}

// open is what a cell holds, of what the map has left.
func (run expedition) open() uint32 {
	normal, chests, battles := run.Normal, run.Chests, slices.Clone(run.Battles)
	for _, cell := range run.Data1List {
		switch {
		case cell&expeditionCellBattle != 0:
			battles = slices.DeleteFunc(battles, func(stage uint32) bool { return stage == cell>>expeditionCellStageBits })
		case cell&expeditionCellChest != 0:
			chests--
		case cell != 0:
			normal--
		}
	}
	switch at := rand.IntN(max(normal+chests+len(battles), 1)); {
	case at < len(battles):
		return expeditionCellBattle | battles[at]<<expeditionCellStageBits
	case at < len(battles)+chests:
		return expeditionCellChest
	}
	return expeditionCellOpen
}

// expeditionInfo is the activity as the client reads it.
func expeditionInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, now time.Time) {
	run, err := expeditionOf(config, &state)
	if err != nil {
		return
	}
	info.Data1, info.Data2, info.Data4 = proto.Uint32(run.Data1), proto.Uint32(run.Data2), proto.Uint32(run.Data4)
	info.Data1List = run.Data1List
	if run.explored() {
		info.Data1, info.Data1List = proto.Uint32(0), nil
	}
	info.Data3 = proto.Uint32(run.points(config, now))
}

// expeditionOperation is the page's CS_11202.
func (game *Game) expeditionOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		run, err := expeditionOf(config, &state)
		if err != nil {
			return err
		}
		stop := uint32(0)
		if !config.Time.End.IsZero() {
			stop = uint32(config.Time.End.Unix())
		}
		if req.GetCmd() == 0 {
			return tx.tellActivityUntil(config, state, stop, now)
		}
		cell := req.GetArg1()
		if req.GetCmd() == 3 {
			cell = req.GetArg2()
		}
		if run.explored() || !run.exists(cell) {
			return errExpeditionCell
		}
		held := &run.Data1List[cell-1]
		switch req.GetCmd() {
		case 1:
			if *held != 0 || run.Data2 != 0 && !run.reaches(cell) {
				return errExpeditionCell
			}
			if run.points(config, now) == 0 {
				return errExpeditionPoints
			}
			*held, state.Data2 = run.open(), cell
			reply.Number = []uint32{*held}
			// The client keeps the battle won last (data4) once its prize is
			// taken: one on that same cell of the next map it would take for won,
			// ask for its prize and, refused, answer to nothing until the page is
			// opened again. It reads the activity before it gets there.
			if *held&expeditionCellBattle != 0 {
				if err := tx.tellActivityUntil(config, state, stop, now); err != nil {
					return err
				}
			}
		case 2:
			kind := *held & (expeditionCellOpen | expeditionCellChest | expeditionCellBattle)
			if kind == 0 || *held&expeditionCellGot != 0 || kind == expeditionCellBattle && state.Data4 != cell {
				return errExpeditionPrize
			}
			if kind == expeditionCellBattle {
				state.Data4 = 0
			}
			*held |= expeditionCellGot
			prizes := expeditionPrizes[kind]
			reply.Number = []uint32{*held, state.Data1}
			reply.AwardList = configDrops([][]uint32{prizes[rand.IntN(len(prizes))]})
			if run.taken() == run.cells() { // the next map
				state.Data1++
				state.Data2, state.Data4, state.Data1List = 0, 0, nil
				reply.Number[1] = state.Data1
			}
			if err := tx.grantDrops(reply.AwardList); err != nil {
				return err
			}
		case 3:
			if *held&expeditionCellBattle == 0 || *held&expeditionCellGot != 0 {
				return errExpeditionCell
			}
			if req.GetArg1() > scoreC {
				state.Data4 = cell
			}
			// the client doesn't note the win: it reads it from the activity
			if err := tx.tellActivityUntil(config, state, stop, now); err != nil {
				return err
			}
		default:
			return errActivityUnhandled
		}
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// reaches tells whether a cell is next to one whose prize was taken.
func (run expedition) reaches(cell uint32) bool {
	for at, held := range run.Data1List {
		if held&expeditionCellGot != 0 && run.beside(cell, uint32(at)+1) {
			return true
		}
	}
	return false
}

// taken is how many cells of the map gave their prize.
func (run expedition) taken() int {
	taken := 0
	for _, held := range run.Data1List {
		if held&expeditionCellGot != 0 {
			taken++
		}
	}
	return taken
}
