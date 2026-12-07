package game

import (
	"math"
)

// The submarine fleet's own turn in Attack Mode.
//
// In Attack Mode (CURRENTCHAPTERINFO.is_submarine_auto_attack 1, set by
// OpSubState; "The Submarine Fleet can move on their own and attack enemies
// within their range" [Tabla: gametip.help_shipinfo_hunting]) the server
// moves the submarine and torpedoes the enemies in its hunting range, and
// sends it in SC_13104.submarine_act_list, which the client plays as
// SubAIAction after the fleet's move [cliente: controller/command/stage/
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
	level float64  // their average level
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

// subOverlaps is whether a submarine on cell at would stand on a wreck, an
// enemy it attacked or a surface fleet.
func (session *chapterSession) subOverlaps(at [2]uint32) bool {
	if cell := session.cell(at[0], at[1]); cell != nil {
		switch cell.GetItemType() {
		}
	}
	return session.occupied(at[0], at[1])
}

