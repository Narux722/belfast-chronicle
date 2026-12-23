package game

import (
	"context"
	"math"
	"math/rand/v2"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The submarine fleet's own turn in Attack Mode.
//
// In Attack Mode (CURRENTCHAPTERINFO.is_submarine_auto_attack 1, set by
// OpSubState; "The Submarine Fleet can move on their own and attack enemies
// within their range" [Table: gametip.help_shipinfo_hunting]) the server
// moves the submarine and torpedoes the enemies in its hunting range, and
// sends it in SC_13104.submarine_act_list, which the client plays as
// SubAIAction after the fleet's move [client: controller/command/stage/
// chapteropcommand.lua (OpMove: doCollectAI), chapteroproutine.lua
// doCollectAI, view/level/chapteractions/subaiaction.lua, view/battle/
// levelmediator2.lua (OpMove: playAIActions)]:
//   - a move: ai_pos the submarine's line, move_path walkable cells (the
//     last one its new line), target_pos (9999, 9999): the client reads an
//     unset target_pos as (0, 0) (protoc-gen-lua builds the default message,
//     framework/tolua/protobuf/protobuf.lua) and would take it for a strike;
//   - a strike: ai_pos its line, target_pos the enemy, map_update that cell
//     with item_data raised by the HP it took (ten-thousandths: the client
//     shows "-(new - old)/100 %", and the battle starts the enemy at
//     1 - data/10000, Chapter:getRepressInfo); it spends one ammo (restAmmo).
// The rules are the CN wiki's [CN: 潜艇狩猎索敌机制]: with ammo and an enemy
// that is not a flagship and wasn't attacked in its range (searched in
// getHuntingRange's order: hunting_range[1] row by row, then the cells each
// level adds), it moves 2 cells toward it, vertical first, and attacks the
// enemy it stops on; otherwise it stays, unless it stands on a wreck, an
// attacked enemy or a surface fleet: then it moves one cell, at random, to
// one that is none of them. The HP it takes is the EN wiki's 0.15 × √(fleet
// power) + 0.25 × (average level − enemy level) %, within 3 % and 20 %
// [W EN: Combat § Attack Mode]; the fleet power is its ships' combat power
// without gear (shipCombatPower), the cats that raise the cap to 25 %
// (FleetSkill.TypeTorpedoPowerUp) aren't modeled, and an enemy already hurt
// by a strike of the support fleet (item_data > 0) counts as attacked.
// Which reply the official server puts the turn in is not known (no
// capture): OpMove's, which the client plays right after the fleet's move.

const (
	subTurnSteps     = 2    // cells a submarine moves a turn
	subNoTarget      = 9999 // SubAIAction: target_pos row or column >= 9999 is no target
	subStrikeMinRate = 300  // 3 %, in item_data's ten-thousandths
	subStrikeMaxRate = 2000 // 20 %
	// motor: with a cat's torpedo_power_up, 25 % (fleetcatskills.go)
	subStrikeCatMaxRate = 2500
)

// subHunter is what the submarine fleet's turn reads of its ships.
type subHunter struct {
	cells [][2]int // its hunting range, in getHuntingRange's order
	power float64  // the combat power of its ships afloat
	// motor: the cats' torpedo_power_up (fleetcatskills.go)
	torpedo float64
	level   float64 // their average level
}

// readSubHunter reads the submarine fleet's range, power and level.
func readSubHunter(ctx context.Context, queries *db.Queries, commanderID uint32, sub *protobuf.GROUPINCHAPTER_P13) (subHunter, error) {
	var hunter subHunter
	cells, err := subHuntingCells(ctx, queries, commanderID, sub)
	if err != nil {
		return hunter, err
	}
	hunter.cells = cells
	var ids []uint32
	for _, ship := range sub.GetShipList() {
		ids = append(ids, ship.GetId())
	}
	ships, err := shipsByID(ctx, queries, commanderID, ids)
	if err != nil {
		return hunter, err
	}
	afloat := 0
	for _, member := range sub.GetShipList() {
		ship, ok := ships[member.GetId()]
		if !ok || member.GetHpRant() == 0 {
			continue
		}
		hunter.power += shipCombatPower(db.GuildOperationShip{TemplateID: ship.TemplateID, Level: ship.Level})
		hunter.level += float64(ship.Level)
		afloat++
	}
	if afloat > 0 {
		hunter.level /= float64(afloat)
	}
	cats, err := readFleetCats(ctx, queries, commanderID, sub, true) // motor: the cats' torpedo_power_up (fleetcatskills.go)
	if err != nil {
		return hunter, err
	}
	hunter.torpedo = (*chapterSession)(nil).catBest(cats, catSkillTorpedoPowerUp)
	return hunter, nil
}

// subStrikeRate is the HP a strike takes from an enemy of enemyLevel, in
// item_data's ten-thousandths.
func subStrikeRate(hunter subHunter, enemyLevel uint32) uint32 {
	percent := 0.15*math.Sqrt(hunter.power) + 0.25*(hunter.level-float64(enemyLevel))
	maxRate := float64(subStrikeMaxRate)
	if hunter.torpedo > 0 { // motor: the cats' torpedo_power_up, up to 25 % (fleetcatskills.go)
		percent, maxRate = percent*(1+hunter.torpedo), subStrikeCatMaxRate
	}
	return uint32(min(max(math.Round(percent*100), subStrikeMinRate), maxRate))
}

// subHuntable is an enemy the submarine hunts: standing, not a flagship,
// not attacked yet.
func subHuntable(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	return strikable(cell) && cell.GetItemData() == 0
}

// subOverlaps is whether a submarine on cell at would stand on a wreck, an
// enemy it attacked or a surface fleet.
func (session *chapterSession) subOverlaps(at [2]uint32) bool {
	if cell := session.fleetAt(at[0], at[1]); cell != nil {
		switch cell.GetItemType() {
		case attachEnemy, attachElite, attachBoss, attachAmbush, attachChampion:
			if cell.GetItemFlag() == cellFlagDisabled || (strikable(cell) && cell.GetItemData() > 0) {
				return true
			}
		}
	}
	return session.occupied(at[0], at[1])
}

// submarinePath is a shortest walk of a submarine over walkable cells (an
// enemy doesn't block it), vertical steps first, without the start cell;
// nil when there is none.
func (session *chapterSession) submarinePath(from, to [2]uint32) [][2]uint32 {
	return session.submarinePathIn(from, to, nil)
}

// submarinePathIn is submarinePath over the cells of within only (all when
// nil).
func (session *chapterSession) submarinePathIn(from, to [2]uint32, within map[[2]uint32]bool) [][2]uint32 {
	previous := map[[2]uint32][2]uint32{from: from}
	queue := [][2]uint32{from}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == to {
			var path [][2]uint32
			for step := to; step != from; step = previous[step] {
				path = append([][2]uint32{step}, path...)
			}
			return path
		}
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			next := [2]uint32{uint32(int(current[0]) + delta[0]), uint32(int(current[1]) + delta[1])}
			if _, seen := previous[next]; seen || !session.walkableCell(next[0], next[1]) || within != nil && !within[next] {
				continue
			}
			previous[next] = current
			queue = append(queue, next)
		}
	}
	return nil
}

// subTurn is the submarine fleet's turn in Attack Mode, the acts the client
// plays (submarine_act_list); pick draws the cell it moves off to.
func (session *chapterSession) subTurn(hunter subHunter, pick func(n int) int) []*protobuf.AI_ACT_P13 {
	sub := session.submarineGroup()
	if sub == nil || session.info.GetIsSubmarineAutoAttack() != 1 {
		return nil
	}
	at := [2]uint32{sub.GetPos().GetRow(), sub.GetPos().GetColumn()}
	// motor: it keeps to its hunting range, the one the client draws around
	// start_pos (ChapterFleet:getHuntingRange): the path to a target goes
	// over its cells when they connect (the target is always inside), and the
	// step off a wreck or an attacked enemy stays inside
	inRange := map[[2]uint32]bool{}
	for _, c := range hunter.cells {
		if c[0] >= 0 && c[1] >= 0 {
			inRange[[2]uint32{uint32(c[0]), uint32(c[1])}] = true
		}
	}
	var path [][2]uint32
	hunting := false
	if sub.GetBullet() > 0 {
		for _, c := range hunter.cells {
			target := [2]uint32{uint32(c[0]), uint32(c[1])}
			if c[0] < 0 || c[1] < 0 || !subHuntable(session.fleetAt(target[0], target[1])) {
				continue
			}
			walk := session.submarinePathIn(at, target, inRange) // motor: inside its range when it can
			if walk == nil {
				walk = session.submarinePath(at, target)
			}
			if walk != nil || target == at {
				path, hunting = walk[:min(len(walk), subTurnSteps)], true
				break
			}
		}
	}
	if !hunting && session.subOverlaps(at) {
		var free [][2]uint32
		for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			next := [2]uint32{uint32(int(at[0]) + delta[0]), uint32(int(at[1]) + delta[1])}
			if session.walkableCell(next[0], next[1]) && !session.subOverlaps(next) && inRange[next] { // motor: inside its range
				free = append(free, next)
			}
		}
		if len(free) > 0 {
			path = [][2]uint32{free[pick(len(free))]}
		}
	}
	var acts []*protobuf.AI_ACT_P13
	if len(path) > 0 {
		act := &protobuf.AI_ACT_P13{AiPos: cellPos(at[0], at[1]), TargetPos: cellPos(subNoTarget, subNoTarget)}
		for _, step := range path {
			act.MovePath = append(act.MovePath, cellPos(step[0], step[1]))
		}
		acts = append(acts, act)
		at = path[len(path)-1]
		sub.Pos = cellPos(at[0], at[1])
	}
	if cell := session.fleetAt(at[0], at[1]); sub.GetBullet() > 0 && subHuntable(cell) {
		damageEnemy(cell, subStrikeRate(hunter, expeditionTemplates[cell.GetItemId()].Level))
		sub.Bullet = proto.Uint32(sub.GetBullet() - 1)
		acts = append(acts, &protobuf.AI_ACT_P13{
			AiPos:     cellPos(at[0], at[1]),
			TargetPos: cellPos(at[0], at[1]),
			MapUpdate: []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(cell)},
		})
	}
	return acts
}

// submarineTurn adds the submarine fleet's turn in Attack Mode to an
// accepted OpMove's reply.
func (game *Game) submarineTurn(ctx context.Context, commanderID uint32, session *chapterSession, reply *protobuf.SC_13104) error {
	sub := session.submarineGroup()
	if reply.GetResult() != 0 || sub == nil || session.info.GetIsSubmarineAutoAttack() != 1 {
		return nil
	}
	hunter, err := readSubHunter(ctx, game.DB.Queries, commanderID, sub)
	if err != nil {
		return err
	}
	reply.SubmarineActList = session.subTurn(hunter, rand.IntN)
	return nil
}
