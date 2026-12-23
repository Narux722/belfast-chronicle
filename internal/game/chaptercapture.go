package game

// Grand Capture: the Siren transport that may come out once a stage's flagship
// goes down (Ink-Stained Steel Sakura's rerun, and Fallen Wings' before it).
//
// What the client fixes [client: chapter_capture, specialunit_template;
// model/vo/chapterleveldata.lua onOniEnter, existOni, checkOniState,
// calcSquareBarrierCells, CheckChapterWillWin; model/proxy/chapterproxy.lua
// OnBattleFinished; controller/command/stage/chapteroproutine.lua doBarrier;
// view/level/levelstageview.lua SafeCheck]:
//
//   - it comes in SC_13105's ai_list (AttachOni) after the flagship's battle.
//     The client then takes everything else off its map, and the submarines
//     with it, starts counting the rounds again and hands out special_item
//     mines;
//   - from then on the sortie is won, whatever happens: the client withdraws by
//     itself once the transport is shut in on its four sides (a fleet, a cell
//     that isn't sea or a mine) or standing on one of escape_grids, and the
//     player may do it before;
//   - a mine (OpBarrier) goes on, or back from, a free cell next to the fleet,
//     diagonals too. The client keeps the count and turns the cell itself: the
//     answer doesn't name it;
//   - it leaves "Defeat all enemies" uncounted, for the transport still stands.
//
// What the server decides [official notes, JP 2018-10-25 and 2019-03-28, CN the
// same days; W EN: Ink-Stained Steel Sakura Rerun and Fallen Wings Rerun, "Grand
// Capture"; W JP: イベント52 and イベント71, 特殊目標拿捕; medium]:
//
//   - it comes with a chance, special_unit_p of 10000. Withdrawing from it gives
//     nothing, capturing it the flagship's event points again, without the day's
//     first win bonus, and letting it escape half of them. A recording of the
//     official game shows the 50 of C1 for a capture on that map;
//   - it moves a cell every two moves of the player's fleets, ai_move [W JP; and
//     three recordings], after the second one; the mines don't count as moves;
//   - with a fleet nearby (alert_range) it flees from it, and always: in the
//     recordings it goes straight away from the fleet next to it, past the exits
//     that are nearer.
//
// Client 9.4.85 can't show it, five years after the last of these events: the
// cell it draws the transport with has no SetPoolType (view/level/levelgrid.lua
// InitChampion, view/level/cell/onicellview.lua), and the tutorial of the first
// one (NG0010) looks for a button by its old path and never ends. The map stays
// frozen, and again after a login. So it only comes with a game that has the two
// mended (transportDrawnExt).
//
// Inferred: that minimum_guarantee is after how many of that stage's flagships at
// the latest it comes, and that ai_arg's three pairs [chance of 10000, cells] are
// for none, one and two fleets nearby. With none it moves half of the times,
// anywhere; a recording has it moving with both fleets out of its range.

import (
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	attachTransport = 20 // ChapterConst.AttachOni
	opBarrier       = 16 // ChapterConst.OpBarrier
	boxBarrier      = 0  // ChapterConst.BoxBarrier

	captureOdds = 10000 // special_unit_p and ai_arg are of it

	// [markCapture, 1]: the transport comes as the map takes the flagship's battle
	markCapture = markWaves + 9
)

// captureStage is a chapter_capture row.
type captureStage struct {
	Chance    uint32      `json:"special_unit_p"`
	Guarantee uint32      `json:"minimum_guarantee"`
	Mines     uint32      `json:"special_item"`
	Units     []uint32    `json:"special_expedition_list"`
	Born      [][2]uint32 `json:"born_grids"`
	Escape    [][2]uint32 `json:"escape_grids"`
}

// captureUnit is a specialunit_template row.
type captureUnit struct {
	Every uint32      `json:"ai_move"`
	Moves [][2]uint32 `json:"ai_arg"`
	Alert [][2]int    `json:"alert_range"`
}

// captureStages are the stages a transport may come out on, none in a region
// without the tables.
var captureStages = sync.OnceValue(func() map[uint32]captureStage {
	var rows map[uint32]captureStage
	if _, err := gamedata.Feature(gamedata.Load("chapter_capture", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("chapter_capture: " + err.Error())
		return nil
	}
	return rows
})

var captureUnits = sync.OnceValue(func() map[uint32]captureUnit {
	var rows map[uint32]captureUnit
	if _, err := gamedata.Feature(gamedata.Load("specialunit_template", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("specialunit_template: " + err.Error())
		return nil
	}
	return rows
})

// mineBox is the box a mine is on the map.
var mineBox = sync.OnceValue(func() uint32 {
	for id, box := range chapterBoxes() {
		if box.Type == boxBarrier {
			return id
		}
	}
	return 0
})

// captureRoll is the source of the transport's chances.
var captureRoll = func() uint32 { return rand.Uint32N(captureOdds) }

// rollCapture draws whether the flagship just beaten brings the transport.
func (tx *Tx) rollCapture(session *chapterSession) error {
	stage, ok := captureStages()[session.template.id]
	if !ok || len(stage.Units) == 0 || len(stage.Born) == 0 || !transportDrawnExt() {
		return nil
	}
	missed, err := tx.Queries.CaptureMisses(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	if captureRoll() < stage.Chance || missed[session.template.id]+1 >= stage.Guarantee {
		session.setMarker(markCapture, 1)
		if missed[session.template.id] == 0 {
			return nil
		}
		delete(missed, session.template.id)
	} else {
		missed[session.template.id]++
	}
	return tx.Queries.SetCaptureMisses(tx.ctx, tx.commanderID, missed)
}

// transport is the Siren transport on the map, nil without one.
func (session *chapterSession) transport() *protobuf.CHAPTERCELLINFO_P13 {
	for _, champion := range session.info.GetAiList() {
		if champion.GetItemType() == attachTransport && champion.GetItemFlag() != cellFlagDisabled {
			return champion
		}
	}
	return nil
}

// transportOn is whether it stands on (row, column), where no fleet can go.
func (session *chapterSession) transportOn(row, column uint32) bool {
	transport := session.transport()
	return transport != nil && transport.GetPos().GetRow() == row && transport.GetPos().GetColumn() == column
}

// beginCapture brings the transport that is due to the map, which is left with
// it and the player's fleets: whether it did.
func (session *chapterSession) beginCapture() bool {
	if due, _ := session.marker(markCapture); due != 1 {
		return false
	}
	session.setMarker(markCapture, 0)
	stage := captureStages()[session.template.id]
	var free [][2]uint32
	for _, at := range stage.Born {
		if session.walkableCell(at[0], at[1]) && !session.occupied(at[0], at[1]) {
			free = append(free, at)
		}
	}
	if len(free) == 0 {
		return false
	}
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() != attachNone {
			setCell(cell, attachNone, 0, 0)
		}
	}
	at := free[rand.IntN(len(free))]
	transport := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(at[0], at[1])}
	setCell(transport, attachTransport, stage.Units[rand.IntN(len(stage.Units))], cellFlagActive)
	session.info.AiList = []*protobuf.CHAPTERCELLINFO_P13{transport}
	session.info.SubmarineGroupList = nil
	session.info.ModelActCount = proto.Uint32(stage.Mines)
	session.info.Round = proto.Uint32(0)
	return true
}

// mined is whether a mine lies on (row, column).
func (session *chapterSession) mined(row, column uint32) bool {
	cell := session.cell(row, column)
	return cell != nil && cell.GetItemType() == attachBox && cell.GetItemFlag() == cellFlagActive && cell.GetItemId() == mineBox()
}

// layMine lays a mine next to a fleet, or takes it back (OpBarrier).
func (session *chapterSession) layMine(groupID, row, column uint32) *protobuf.SC_13104 {
	group, transport := session.group(groupID), session.transport()
	if group == nil || transport == nil || !session.walkableCell(row, column) ||
		farther(group.GetPos().GetRow(), row, 1) || farther(group.GetPos().GetColumn(), column, 1) {
		return opReply(errRefused)
	}
	cell := session.cell(row, column)
	if cell == nil {
		return opReply(errRefused)
	}
	mines := session.info.GetModelActCount()
	switch {
	case session.mined(row, column):
		cell.ItemFlag = proto.Uint32(cellFlagDisabled)
		mines++
	case mines == 0, session.occupied(row, column), session.champion(row, column) != nil:
		return opReply(errRefused)
	default:
		setCell(cell, attachBox, mineBox(), cellFlagActive)
		mines--
	}
	session.info.ModelActCount = proto.Uint32(mines)
	return opReply(nil)
}

// farther is whether a and b are more than most apart.
func farther(a, b, most uint32) bool {
	return max(a, b)-min(a, b) > most
}

// wayOut are the cells next to at the transport can go to.
func (session *chapterSession) wayOut(at [2]uint32) [][2]uint32 {
	var ways [][2]uint32
	for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		row, column := int(at[0])+delta[0], int(at[1])+delta[1]
		if row < 0 || column < 0 {
			continue
		}
		next := [2]uint32{uint32(row), uint32(column)}
		if session.walkableCell(next[0], next[1]) && !session.occupied(next[0], next[1]) && !session.mined(next[0], next[1]) {
			ways = append(ways, next)
		}
	}
	return ways
}

// fleetsNear are how many of the player's fleets the transport sees.
func (session *chapterSession) fleetsNear(at [2]uint32, unit captureUnit) int {
	near := 0
	for _, group := range session.info.GetMainGroupList() {
		delta := [2]int{int(group.GetPos().GetRow()) - int(at[0]), int(group.GetPos().GetColumn()) - int(at[1])}
		if slices.Contains(unit.Alert, delta) {
			near++
		}
	}
	return near
}

// flee is the way that takes the transport farthest from the nearest fleet, and
// of two as good the one nearer an exit.
func (session *chapterSession) flee(ways [][2]uint32) [2]uint32 {
	square := func(a, b [2]uint32) int {
		row, column := int(a[0])-int(b[0]), int(a[1])-int(b[1])
		return row*row + column*column
	}
	score := func(way [2]uint32) (fleet, exit int) {
		fleet, exit = 1<<30, 1<<30
		for _, group := range session.info.GetMainGroupList() {
			fleet = min(fleet, square(way, [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}))
		}
		for _, out := range captureStages()[session.template.id].Escape {
			exit = min(exit, square(way, out))
		}
		return fleet, exit
	}
	best := ways[rand.IntN(len(ways))]
	bestFleet, bestExit := score(best)
	for _, way := range ways {
		if fleet, exit := score(way); fleet > bestFleet || fleet == bestFleet && exit < bestExit {
			best, bestFleet, bestExit = way, fleet, exit
		}
	}
	return best
}

// moveTransport moves the transport after a friendly move (reply is its
// SC_13104), when it is its turn.
func (session *chapterSession) moveTransport(reply *protobuf.SC_13104) {
	transport := session.transport()
	if reply.GetResult() != 0 || transport == nil || session.escaped() {
		return
	}
	unit := captureUnits()[transport.GetItemId()]
	moves := session.friendlyMoves()
	if unit.Every == 0 || len(unit.Moves) == 0 || moves == 0 || moves%unit.Every != 0 {
		return
	}
	at := [2]uint32{transport.GetPos().GetRow(), transport.GetPos().GetColumn()}
	near := session.fleetsNear(at, unit)
	move := unit.Moves[min(near, len(unit.Moves)-1)]
	if captureRoll() >= move[0] {
		return
	}
	act := &protobuf.AI_ACT_P13{AiPos: cellPos(at[0], at[1])}
	for range move[1] {
		ways := session.wayOut(at)
		if len(ways) == 0 {
			break
		}
		if near > 0 {
			at = session.flee(ways)
		} else {
			at = ways[rand.IntN(len(ways))]
		}
		act.MovePath = append(act.MovePath, cellPos(at[0], at[1]))
	}
	if len(act.GetMovePath()) == 0 {
		return
	}
	transport.Pos = cellPos(at[0], at[1])
	reply.AiActList = append(reply.AiActList, act)
}

// captured is whether the transport is shut in on its four sides.
func (session *chapterSession) captured() bool {
	transport := session.transport()
	return transport != nil && len(session.wayOut([2]uint32{transport.GetPos().GetRow(), transport.GetPos().GetColumn()})) == 0
}

// escaped is whether the transport got to an edge of the map.
func (session *chapterSession) escaped() bool {
	transport := session.transport()
	return transport != nil && slices.Contains(captureStages()[session.template.id].Escape, [2]uint32{transport.GetPos().GetRow(), transport.GetPos().GetColumn()})
}

// capturePrize is what the transport gives as the sortie ends: the flagship's
// event points when it was captured, half of them when it escaped.
func (session *chapterSession) capturePrize(now time.Time) []*protobuf.DROPINFO {
	captured := session.captured()
	if !captured && !session.escaped() || len(session.template.bosses) == 0 {
		return nil
	}
	prize := eventPTBattleDrops(session.template, session.template.bosses[0], true, now)
	if captured {
		return prize
	}
	var half []*protobuf.DROPINFO
	for _, drop := range prize {
		if count := drop.GetNumber() / 2; count > 0 {
			half = append(half, dropInfo(drop.GetType(), drop.GetId(), count))
		}
	}
	return half
}
