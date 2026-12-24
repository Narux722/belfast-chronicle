package game

import (
	"context"
	"math"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The submarines' map operations.
//
//   - OpSubTeleport (19): the submarine fleet (id) moves to (act_arg_1,
//     act_arg_2), which becomes its line and its startPos, the cell its
//     hunting range is counted from. It costs ceil(arg[2] of strategy 11 ×
//     its ships afloat × the path's steps - 1e-5) oil (1.1 each), the path
//     the shortest walk over walkable cells from its startPos, where enemies
//     don't block a submarine (findPath without a subject: only unwalkable
//     cells and barriers are obstacles) [client: view/level/
//     levelstageview.lua SwitchSubTeleportBottomStage, view/battle/
//     levelmediator2.lua (OpSubTeleport: Player:consume oil, line and
//     startPos), model/vo/chapterleveldata.lua findPath,
//     considerAsObstacle; support/utils/pathfinding.lua]. On a refusal the
//     client doesn't ask the map again (chapteropcommand.lua).
//   - OPSubStrike (31): the opening battle of the support submarines
//     (misc_arg submarine_support, 16-1 and 16-2) is fought client-side
//     (BattleGateScenarioSubStrike: no CS_40001/40003); its Exit sends
//     act_arg_1 = the score (BattleScore D 0 … S 4), and a stage without the
//     support fleet sends C (TryEnterChapterSupportSubmarineStage). The
//     server answers with the chapter buff misc_arg submarine_support_buff
//     gives that score: [[1, 9741], [2, 9737], [3, 9733], [4, 9729]], the
//     buffs' own values (aimBiasDecaySpeed ∓0.05 for C … ∓0.2 for S,
//     gamecfg/buff/buff_9731…9744) matching the EN wiki's "S → -0.2 / +0.2,
//     A → -0.15" [W EN: Chapter 16]; neither client side reads that misc_arg.
//     buff_list is added to without repeats (UpdateBuffList). Exit also runs
//     writeBack on the active fleet, which takes one of its ammo, and with
//     SYSTEM_SCENARIO_SUB_STRIKE never counts the battle towards the boss
//     (defeatEnemies): the server does the same when the battle was fought
//     (the sortie has its support fleet).
//
//     The battle comes once: the client starts it each time the map comes back
//     until the sortie has the flag StatusSupportSubmarineFinish (levelscene's
//     switchToChapter, NeedSupportSubmarineStage), which only the server
//     gives, in add_flag_list and extra_flag_list. Sinking its boss (S) takes
//     one battle off the ones the stage's boss asks for [W EN: Chapter 16 §
//     Allied Support Submarines, "reduced by one"; W CN: 5 battles with S, 6
//     with A or B].

const (
	opSubTeleport       = 19 // ChapterConst.OpSubTeleport
	opSubStrike         = 31 // ChapterConst.OPSubStrike
	strategySubTeleport = 11 // ChapterConst.StrategySubTeleport
	subTeleportArgPos   = 2  // strategy_data_template[11].arg[2], oil per ship and step

	flagOpeningDone = 104           // ChapterConst.StatusSupportSubmarineFinish
	markOpening     = markWaves + 5 // [markOpening, 1]: the opening battle's boss was sunk
)

// subStrikeBuffs reads misc_arg submarine_support_buff: score -> buff.
func subStrikeBuffs(miscArg [][]any) map[uint32]uint32 {
	for _, arg := range miscArg {
		if len(arg) != 2 || arg[0] != "submarine_support_buff" {
			continue
		}
		pairs, _ := arg[1].([]any)
		buffs := map[uint32]uint32{}
		for _, pair := range pairs {
			entry, _ := pair.([]any)
			if len(entry) != 2 {
				continue
			}
			score, _ := entry[0].(float64)
			buff, _ := entry[1].(float64)
			buffs[uint32(score)] = uint32(buff)
		}
		return buffs
	}
	return nil
}

// submarineGroupByID is the sortie's submarine fleet with that id.
func (session *chapterSession) submarineGroupByID(id uint32) *protobuf.GROUPINCHAPTER_P13 {
	for _, group := range session.info.GetSubmarineGroupList() {
		if group.GetId() == id {
			return group
		}
	}
	return nil
}

// submarineSteps is findPath's cost for a submarine: the fewest steps over
// walkable cells from one cell to another, around what closes the way (the
// ice, a seal, a mine, a fleet nobody can attack: existBarrier), -1 when there
// is no way.
func (session *chapterSession) submarineSteps(from, to [2]uint32) int {
	walkable := map[[2]uint32]bool{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable && !session.blocked(grid.row, grid.column)
	}
	if !session.walkableCell(from[0], from[1]) || !walkable[to] {
		return -1
	}
	steps := map[[2]uint32]int{from: 0}
	queue := [][2]uint32{from}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == to {
			return steps[current]
		}
		for _, delta := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			next := [2]uint32{uint32(int(current[0]) + delta[0]), uint32(int(current[1]) + delta[1])}
			if _, seen := steps[next]; seen || !walkable[next] {
				continue
			}
			steps[next] = steps[current] + 1
			queue = append(queue, next)
		}
	}
	return -1
}

// subTeleportOil is the oil a teleport of steps costs a fleet with afloat
// ships afloat.
func subTeleportOil(afloat, steps int) uint32 {
	return uint32(math.Ceil(strategyArg(strategySubTeleport, subTeleportArgPos)*float64(afloat)*float64(steps) - 1e-05))
}

// subTeleport is OpSubTeleport (19).
func (game *Game) subTeleport(ctx context.Context, client *connection.Client, session *chapterSession, req *protobuf.CS_13103) (*protobuf.SC_13104, error) {
	group := session.submarineGroupByID(req.GetGroupId())
	if group == nil {
		return opReply(errRefused), nil
	}
	from := [2]uint32{group.GetStartPos().GetRow(), group.GetStartPos().GetColumn()}
	to := [2]uint32{req.GetActArg_1(), req.GetActArg_2()}
	steps := session.submarineSteps(from, to)
	if from == to || steps <= 0 {
		return opReply(errRefused), nil
	}
	afloat := 0
	for _, ship := range group.GetShipList() {
		if ship.GetHpRant() > 0 {
			afloat++
		}
	}
	oil := subTeleportOil(afloat, steps)
	if err := game.tx(ctx, client, func(tx *Tx) error { return tx.SpendResource(ResourceOil, oil) }); refused(err) {
		return opReply(err), nil
	} else if err != nil {
		return nil, err
	}
	if event := session.portal(to[0], to[1]); event != nil && event.jumpSub != nil { // a portal takes it further (chapterevents.go)
		to = *event.jumpSub
	}
	group.Pos = cellPos(to[0], to[1])
	group.StartPos = cellPos(to[0], to[1])
	return opReply(nil), nil
}

// subStrike is OPSubStrike (31) with the opening battle's score.
func (session *chapterSession) subStrike(score uint32) *protobuf.SC_13104 {
	reply := opReply(nil)
	if buff := session.template.subStrikeBuffs[score]; buff != 0 && !slices.Contains(session.info.GetBuffList(), buff) {
		session.info.BuffList = append(session.info.BuffList, buff)
	}
	reply.BuffList = session.info.GetBuffList()
	fought := len(session.info.GetSupportGroupList()) > 0 && len(session.info.GetMainGroupList()) > 0
	if !slices.Contains(session.info.GetExtraFlagList(), flagOpeningDone) {
		session.info.ExtraFlagList = append(session.info.ExtraFlagList, flagOpeningDone)
		reply.AddFlagList = []uint32{flagOpeningDone}
		if fought && score >= scoreS {
			session.setMarker(markOpening, 1)
		}
	}
	if fought {
		fleet := session.info.MainGroupList[0]
		fleet.Bullet = proto.Uint32(max(fleet.GetBullet(), 1) - 1)
		// writeBack's UpdateComboHistory: the battle's score and the combo
		// (chapterstars.go)
		session.recordBattleScore(score)
		if score <= scoreC {
			session.info.ContinuousKillCount = proto.Uint32(0)
		} else {
			session.info.ContinuousKillCount = proto.Uint32(session.info.GetContinuousKillCount() + 1)
		}
	}
	return reply
}
