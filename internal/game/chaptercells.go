package game

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The map's ammo nodes and boxes.
//
// Where they stand: chapter_template.grids gives each cell a kind (its 4th
// value), which the client doesn't read (its cells' attachments are the
// server's cell_list), and the server places by: 6 enemies, 4 elites, 8 the
// boss (spawnWave), 2 a box ("?", AttachBox), 3 an ammo node
// (AttachSupply). The CN wiki's stage pages (问号补给点, 弹药补给点) give
// the same cells as kinds 2 and 3 for chapters 1 to 8 (26 of 27 "?" cells,
// every ammo node), and 6-1's "four cells, two appear at random" matches its
// 4 box cells and box_refresh's 2 [W CN: 1-2…8-4]. A stage with box_refresh
// and no box cell (1-1, 1-4…) has no "?", as the wiki says.
//
//   - Ammo node: it starts with 3 ammo [W EN: Combat § Recovering
//     Ammo, "Ammo Node restores 3 Ammo"; W CN: 1-4, 3-4 "1个提供3弹药的弹药
//     补给点"], the cell's attachment id the ammo left. OpSupply (7) takes
//     min(left, max - rest) into the fleet [client: chapteroproutine.lua
//     doSupply; chapterleveldata.lua getFleetAmmo: ammo_total + getShipAmmo,
//     the fleet's restAmmo]. The client does the same on its side, so the
//     reply carries no map_update (merging it would take the ammo twice).
//   - Boxes: each wave puts box_refresh[wave] boxes on free box cells
//     (box_refresh isn't read by the client). Which box comes out and what
//     a chest gives have no source (drawMapBox, mapBoxDrops). OpBox (2)
//     opens the one the fleet stands on as doOpenBox does [client:
//     chapteroproutine.lua doOpenBox, AddBoxAction]: a strategy box (BoxStrategy) gives effect_arg of the
//     strategy effect_id (achievedStrategy, box_strategy_list), an ammo box
//     (BoxSupply) min(effect_id, max - rest) ammo, a chest (BoxDrop) its
//     contents (sent in drop_list); the cell is cleared
//     (clearChapterCell).

// ChapterConst attachments
const (
	attachBox    = 2 // AttachBox
	attachSupply = 3 // AttachSupply
)

// ChapterConst ops
const (
	opBox    = 2 // OpBox
	opSupply = 7 // OpSupply
)

// supplyAmmo is the ammo an ammo node starts with (W EN + W CN).
const supplyAmmo = 3

// box_data_template types (ChapterConst.Box*)
const (
	boxDrop     = 1
	boxStrategy = 2
	boxSupply   = 6
)

// chapterBox is a box_data_template row.
type chapterBox struct {
	Type      uint32 `json:"type"`
	EffectID  uint32 `json:"effect_id"`
	EffectArg uint32 `json:"effect_arg"`
}

var chapterBoxes = sync.OnceValue(func() map[uint32]chapterBox {
	rows, err := gamedata.Table[chapterBox]("box_data_template")
	if err != nil {
		logger.WithFields("Chapter").Warn("box_data_template: " + err.Error())
		return map[uint32]chapterBox{}
	}
	return rows
})

// chapterBoxRules are a stage's box data: how many per wave (box_refresh),
// the stage's list (random_box_list) and the cells with their own list
// (box_list), all the server's.
type chapterBoxRules struct {
	refresh []int
	random  []uint32
	byCell  map[[2]uint32][]uint32
}

func newChapterBoxRules(row chapterConfig) chapterBoxRules {
	rules := chapterBoxRules{refresh: row.BoxRefresh, random: row.RandomBoxList}
	var entries [][]json.RawMessage
	if json.Unmarshal(row.BoxList, &entries) == nil {
		for _, entry := range entries {
			var cellRow, cellColumn uint32
			var boxes []uint32
			if len(entry) == 3 && json.Unmarshal(entry[0], &cellRow) == nil && json.Unmarshal(entry[1], &cellColumn) == nil && json.Unmarshal(entry[2], &boxes) == nil {
				if rules.byCell == nil {
					rules.byCell = map[[2]uint32][]uint32{}
				}
				rules.byCell[[2]uint32{cellRow, cellColumn}] = boxes
			}
		}
	}
	return rules
}

// placeSupplies puts an ammo node with supplyAmmo on each supply cell.
func placeSupplies(info *protobuf.CURRENTCHAPTERINFO, template *chapterTemplate) {
	for _, grid := range template.grids {
		if grid.kind != gridSupply {
			continue
		}
		for _, cell := range info.CellList {
			if cell.GetPos().GetRow() == grid.row && cell.GetPos().GetColumn() == grid.column {
				setCell(cell, attachSupply, supplyAmmo, cellFlagActive)
			}
		}
	}
}

// spawnBoxes puts wave's boxes on free box cells, one drawn for each.
func (session *chapterSession) spawnBoxes(wave int) []*protobuf.CHAPTERCELLINFO_P13 {
	rules := session.template.boxes
	if wave >= len(rules.refresh) || rules.refresh[wave] <= 0 {
		return nil
	}
	var cells []*protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.freeCells(gridBox) {
		if len(cells) >= rules.refresh[wave] {
			break
		}
		row, column := cell.GetPos().GetRow(), cell.GetPos().GetColumn()
		box := drawMapBox(rules.byCell[[2]uint32{row, column}], rules.random)
		if box == 0 {
			break
		}
		setCell(cell, attachBox, box, cellFlagActive)
		cells = append(cells, cell)
	}
	return cells
}

// groupAmmoMax is getFleetAmmo's total for a surface fleet: ammo_total plus
// getShipAmmo (the most of its ships').
func groupAmmoMax(ctx context.Context, queries *db.Queries, commanderID uint32, template *chapterTemplate, group *protobuf.GROUPINCHAPTER_P13) (uint32, error) {
	if len(template.squad) > 0 { // motor: the ships the stage lends (npcsquads.go)
		return template.ammoTotal + template.squadAmmo(), nil
	}
	team := &protobuf.TEAM_INFO{}
	for _, ship := range group.GetShipList() {
		team.ShipList = append(team.ShipList, ship.GetId())
	}
	ships, err := teamShipAmmo(ctx, queries, commanderID, team, false)
	return template.ammoTotal + ships, err
}

// refill gives the fleet up to amount ammo, never past its total, and tells
// how much it took.
func refill(group *protobuf.GROUPINCHAPTER_P13, amount, total uint32) uint32 {
	room := uint32(0)
	if total > group.GetBullet() {
		room = total - group.GetBullet()
	}
	took := min(amount, room)
	group.Bullet = proto.Uint32(group.GetBullet() + took)
	return took
}

// standingCell is the cell group stands on.
func (session *chapterSession) standingCell(group *protobuf.GROUPINCHAPTER_P13) *protobuf.CHAPTERCELLINFO_P13 {
	return session.cell(group.GetPos().GetRow(), group.GetPos().GetColumn())
}

// takeSupply is OpSupply (7).
func (game *Game) takeSupply(ctx context.Context, client *connection.Client, session *chapterSession, groupID uint32) (*protobuf.SC_13104, error) {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused), nil
	}
	cell := session.standingCell(group)
	if cell == nil || cell.GetItemType() != attachSupply || cell.GetItemId() == 0 {
		return opReply(errRefused), nil
	}
	total, err := groupAmmoMax(ctx, game.DB.Queries, client.CommanderID, session.template, group)
	if err != nil {
		return nil, err
	}
	cell.ItemId = proto.Uint32(cell.GetItemId() - refill(group, cell.GetItemId(), total))
	return opReply(nil), nil
}

// openBox is OpBox (2).
func (game *Game) openBox(ctx context.Context, client *connection.Client, session *chapterSession, groupID uint32) (*protobuf.SC_13104, error) {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused), nil
	}
	cell := session.standingCell(group)
	if cell == nil || cell.GetItemType() != attachBox || cell.GetItemFlag() != cellFlagActive {
		return opReply(errRefused), nil
	}
	box, ok := chapterBoxes()[cell.GetItemId()]
	if !ok {
		return opReply(errRefused), nil
	}
	reply := opReply(nil)
	switch box.Type {
	case boxStrategy:
		pickStrategy(group, box.EffectID, box.EffectArg)
	case boxSupply:
		total, err := groupAmmoMax(ctx, game.DB.Queries, client.CommanderID, session.template, group)
		if err != nil {
			return nil, err
		}
		refill(group, box.EffectID, total)
	case boxAirStrike:
		// motor: the cats' airfight_doge may evade it (fleetcatskills.go)
		cats, err := readFleetCats(ctx, game.DB.Queries, client.CommanderID, group, false)
		if err != nil {
			return nil, err
		}
		if !session.catAirStrikeDodged(cats, catRandom) {
			airStrike(group, reply) // the encounter's airstrike (chapterrecon.go)
		}
	case boxAlarmStrike, boxLava: // motor: a marked cell's (chaptermarked.go)
		airStrike(group, reply)
	case boxDrop:
		drops := puzzleClueDrops(cell.GetItemId()) // motor: a puzzle's clue box (puzzleclues.go)
		if drops == nil {
			drops = session.gatheringDrops(cell.GetItemId()) // motor: a gathering site (chaptergathering.go)
		}
		if drops == nil {
			drops = mapBoxDrops(cell.GetItemId())
		}
		if len(drops) > 0 {
			if err := game.tx(ctx, client, func(tx *Tx) error { return tx.grantDrops(drops) }); err != nil {
				return nil, err
			}
			reply.DropList = drops
		}
	}
	setCell(cell, attachNone, 0, cellFlagActive)
	return reply, nil
}

// What a chest gives.
//
// Inferred: Supply Chest n (boxes 1 to 10), 100 × n gold; a Snack Chest, one
// food of its tier; a Gear Chest, one Tech Pack of its tier, of any nation.
const supplyChestGold = 100

var (
	supplyChests = [2]uint32{1, 10}
	snackChests  = map[uint32]uint32{21: 50001, 22: 50002, 23: 50003}
	gearChests   = map[uint32][]uint32{
		101: {30011, 30021, 30031, 30041},
		102: {30012, 30022, 30032, 30042},
		103: {30013, 30023, 30033, 30043},
	}
)

// drawMapBox is the box of a box cell, from its own box_list when it has one,
// else the stage's random_box_list; 0 when none of them is one the engine
// opens (a chest, a strategy, ammo): the treasure fleet's (4001, BoxEnemy) has
// no battle yet.
//
// Inferred: that each of the list is as likely.
func drawMapBox(cellList, stageList []uint32) uint32 {
	list := cellList
	if len(list) == 0 {
		list = stageList
	}
	var boxes []uint32
	for _, id := range list {
		if box, ok := chapterBoxes()[id]; ok && (box.Type == boxDrop || box.Type == boxStrategy || box.Type == boxSupply) {
			boxes = append(boxes, id)
		}
	}
	if len(boxes) == 0 {
		return 0
	}
	return boxes[rand.IntN(len(boxes))]
}

// mapBoxDrops is what a chest gives, nil for a box that isn't one.
func mapBoxDrops(box uint32) []*protobuf.DROPINFO {
	switch {
	case box >= supplyChests[0] && box <= supplyChests[1]:
		return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, supplyChestGold*box)}
	case snackChests[box] != 0:
		return []*protobuf.DROPINFO{dropInfo(dropTypeItem, snackChests[box], 1)}
	case len(gearChests[box]) > 0:
		packs := gearChests[box]
		return []*protobuf.DROPINFO{dropInfo(dropTypeItem, packs[rand.IntN(len(packs))], 1)}
	}
	return nil
}
