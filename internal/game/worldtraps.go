package game

// Operation Siren's traps and the anomalies they leave on a fleet
// (world_trap_data, world_SLGbuff_data; WorldMapAttachment TypeTrap 23,
// WorldBuff trap types).
//
// A trap is an attachment of the map. The server places it (effect 28:
// [[[rows], [columns], trap], ...] around the event) and takes it away
// (effect 46: [row1, column1, row2, column2, traps...], the traps of those
// ids inside the rectangle: the Sea Fog Control Device's 5203 for the fog's
// traps, the cleared Obscured Zone's 1000035 for its own; wiki JP
// セイレーン作戦/海域攻略: destroying the device or the rally point lifts the
// fog and its traps). The client draws it (WorldMap:CheckDisplay) and lets a
// fleet leave, stop on or pass its cell by its obstacle
// (WorldMapAttachment:CanLeave / CanArrive / CanPass).
//
// A fleet that enters a trap's cell gets the trap's buff_id as a fleet buff
// (GROUPINFOUPDATE.buff_list, WorldMapFleet:UpdateBuffs; wiki EN Operation
// Siren § Traps: "stepping on this tile will add ..."): one more floor up to
// buff_maxfloor, delete_round rounds and delete_move moves to go (BUFF_INFO
// round and step, WorldBuff:GetLost). A trap with repeat_trap 0 triggers
// once and is gone (its EMP traps of obstacle 1 can't be left while there).
// delete_traptype ends the anomalies the new one undoes (fire and cold end
// each other): a trap type, or above 1000 the buff of that trap.
//
// The client does the rest with the buffs: Maelstrom makes a move fail by
// a roll (WSCommand: the fleet asks to move to its own cell, which is a turn
// lost), EMP moves it at random or shortens its range (WorldMapFleet:
// GetSpeed / GetFOVRange), Sheer Cold lowers its firepower and torpedo in
// battle, an EM anomaly hides the radar, any of them stops long moves
// (WorldMap:CanLongMove). The fire is the server's: each step the fleet
// takes burns every ship by trap_parameter/10000 of its current durability
// per floor, never below 1 (wiki JP セイレーン作戦/状態異常: the burning
// sea's damage is a share of each ship's current durability, about 5% per
// stack up to 3, and stops at 1 durability).

import (
	"encoding/json"
	"slices"
)

// worldTrap is a world_trap_data row.
type worldTrap struct {
	ID         uint32   `json:"id"`
	BuffID     uint32   `json:"buff_id"`
	RepeatTrap uint32   `json:"repeat_trap"`
	Obstacle   uint32   `json:"obstacle"`
	TrapRange  []uint32 `json:"trap_range"`
}

// worldSLGBuff is a world_SLGbuff_data row.
type worldSLGBuff struct {
	ID             uint32    `json:"id"`
	TrapType       uint32    `json:"trap_type"`
	DeleteRound    uint32    `json:"delete_round"`
	DeleteMove     uint32    `json:"delete_move"`
	MaxFloor       uint32    `json:"buff_maxfloor"`
	TrapParameter  []float64 `json:"trap_parameter"`
	DeleteTrapType []uint32  `json:"delete_traptype"`
}

var (
	worldTraps    map[uint32]worldTrap
	worldSLGBuffs map[uint32]worldSLGBuff
)

const (
	worldEffectPlaceTraps  = 28
	worldEffectRemoveTraps = 46

	// WorldBuff trap types
	worldTrapVortex = 2
	worldTrapFire   = 3
)

// placeTraps is effect 28: the traps at offsets from the event's cell
// ([rows] × [columns]), on the map's walkable cells.
func (op *worldOp) placeTraps(ev *worldAttachment, params []json.RawMessage) {
	if noWorldTrapsExt() { // motor: an extension point (motor_ext.go)
		return
	}
	template := worldTemplates[op.m.TemplateID]
	if template == nil {
		return
	}
	for _, raw := range params {
		var entry []json.RawMessage
		if json.Unmarshal(raw, &entry) != nil || len(entry) != 3 {
			continue
		}
		var rows, columns []int32
		if json.Unmarshal(entry[0], &rows) != nil || json.Unmarshal(entry[1], &columns) != nil {
			continue
		}
		id := rawUint(entry[2])
		if _, ok := worldTraps[id]; !ok {
			continue
		}
		for _, dr := range rows {
			for _, dc := range columns {
				r, c := int32(ev.Row)+dr, int32(ev.Column)+dc
				if r < 0 || c < 0 || !template.isWalkable(uint32(r), uint32(c)) {
					continue
				}
				if op.m.addAttachment(&worldAttachment{Row: uint32(r), Column: uint32(c), Type: worldAttachTrap, ID: id}) {
					op.mark([2]uint32{uint32(r), uint32(c)})
				}
			}
		}
	}
}

// removeTraps is effect 46: the traps of the ids given inside the
// rectangle (its corners can be 0, which paramUints would drop).
func (op *worldOp) removeTraps(raw []json.RawMessage) {
	params := make([]uint32, 0, len(raw))
	for _, value := range raw {
		params = append(params, rawUint(value))
	}
	if len(params) < 5 {
		return
	}
	r1, c1, r2, c2 := min(params[0], params[2]), min(params[1], params[3]), max(params[0], params[2]), max(params[1], params[3])
	ids := params[4:]
	for _, a := range slices.Clone(op.m.Attachments) {
		if a.Type == worldAttachTrap && slices.Contains(ids, a.ID) && a.Row >= r1 && a.Row <= r2 && a.Column >= c1 && a.Column <= c2 {
			op.m.removeAttachment(a)
			op.mark([2]uint32{a.Row, a.Column})
		}
	}
}

// trapAllows is a trap's obstacle (WorldConst.GetObstacleConfig).
func trapAllows(id, key uint32) bool {
	trap, ok := worldTraps[id]
	if !ok {
		return true
	}
	return worldObstacleMasks[trap.Obstacle]&key != 0
}

func (op *worldOp) markGroup(fleet *worldFleet) {
	if !slices.Contains(op.groups, fleet.ID) {
		op.groups = append(op.groups, fleet.ID)
	}
}

// applyFleetBuff adds a floor of a world_SLGbuff_data buff to a fleet (up to
// its buff_maxfloor) and starts its rounds and moves again; the buffs its
// delete_traptype names go.
func (op *worldOp) applyFleetBuff(fleet *worldFleet, id uint32) {
	config, ok := worldSLGBuffs[id]
	if !ok {
		fleet.Buffs = addWorldBuff(fleet.Buffs, id, 1)
		op.markGroup(fleet)
		return
	}
	fleet.Buffs = slices.DeleteFunc(fleet.Buffs, func(buff worldBuff) bool {
		other := worldSLGBuffs[buff.ID]
		for _, kind := range config.DeleteTrapType {
			if kind < 1000 && kind != 0 && other.TrapType == kind {
				return true
			}
			if trap, ok := worldTraps[kind]; ok && kind >= 1000 && trap.BuffID == buff.ID {
				return true
			}
		}
		return false
	})
	i := slices.IndexFunc(fleet.Buffs, func(buff worldBuff) bool { return buff.ID == id })
	if i < 0 {
		fleet.Buffs = append(fleet.Buffs, worldBuff{ID: id})
		i = len(fleet.Buffs) - 1
	}
	buff := &fleet.Buffs[i]
	buff.Stack = min(buff.Stack+1, max(config.MaxFloor, 1))
	buff.Round, buff.Step = config.DeleteRound, config.DeleteMove
	op.markGroup(fleet)
}

// fleetTrapFloors is how many floors of buffs of a trap type a fleet has.
func fleetTrapFloors(fleet *worldFleet, kind uint32) uint32 {
	floors := uint32(0)
	for _, buff := range fleet.Buffs {
		if config, ok := worldSLGBuffs[buff.ID]; ok && config.TrapType == kind {
			floors += buff.Stack
		}
	}
	return floors
}

// spendMove is a move of the fleet for its buffs counted in moves (step):
// the move it is making spends one. A buff is over when a counter it has
// runs out (WorldBuff:GetLost, what is left, is the smaller one).
func (op *worldOp) spendMove(fleet *worldFleet) {
	if spendBuffs(fleet, func(buff *worldBuff) *uint32 { return &buff.Step }) {
		op.markGroup(fleet)
	}
}

// spendRound is a round for the buffs counted in rounds of every fleet.
func (op *worldOp) spendRound() {
	for _, fleet := range op.state.Fleets {
		if spendBuffs(fleet, func(buff *worldBuff) *uint32 { return &buff.Round }) {
			op.markGroup(fleet)
		}
	}
}

// spendBuffs takes one from a counter of the fleet's buffs that have it and
// drops those that run out; it tells whether any changed.
func spendBuffs(fleet *worldFleet, counter func(*worldBuff) *uint32) bool {
	changed := false
	kept := fleet.Buffs[:0]
	for _, buff := range fleet.Buffs {
		if n := counter(&buff); *n > 0 {
			*n--
			changed = true
			if *n == 0 {
				continue
			}
		}
		kept = append(kept, buff)
	}
	fleet.Buffs = kept
	return changed
}

// trapSteps runs a fleet's path over the traps: each cell's alive traps
// give their buffs (and those that trigger once go), then the fire burns.
func (op *worldOp) trapSteps(fleet *worldFleet, path [][2]uint32) {
	for _, cell := range path {
		for _, a := range op.m.cellAttachments(cell[0], cell[1]) {
			if a.Type != worldAttachTrap || !a.alive() {
				continue
			}
			trap := worldTraps[a.ID]
			op.applyFleetBuff(fleet, trap.BuffID)
			if trap.RepeatTrap == 0 {
				op.m.removeAttachment(a)
				op.mark(cell)
			}
		}
		op.burn(fleet)
	}
}

// burn is a step of a burning fleet: every afloat ship loses
// trap_parameter/10000 of its durability per floor, keeping 1.
func (op *worldOp) burn(fleet *worldFleet) {
	share := float64(0)
	for _, buff := range fleet.Buffs {
		config, ok := worldSLGBuffs[buff.ID]
		if ok && config.TrapType == worldTrapFire && len(config.TrapParameter) > 0 {
			share += config.TrapParameter[0] * float64(buff.Stack)
		}
	}
	if share <= 0 {
		return
	}
	for i := range fleet.Ships {
		ship := &fleet.Ships[i]
		if ship.HPRant <= 1 {
			continue
		}
		damage := uint32(float64(ship.HPRant) * min(share, 10000) / 10000)
		ship.HPRant = max(ship.HPRant-min(damage, ship.HPRant), 1)
		op.markShip(ship.ID)
	}
}

// lostMove is OpReqMoveFleet to the fleet's own cell under a Maelstrom: the
// move failed (the client rolled it, WSCommand OpReqMoveFleet with the trap
// TrapVortex, and plays the whirl, BuildFleetMove), a turn without a path.
func (op *worldOp) lostMove(fleet *worldFleet) error {
	if fleetTrapFloors(fleet, worldTrapVortex) == 0 {
		return errRefused
	}
	op.spendMove(fleet)
	op.state.Round++
	op.salvageStep()
	return nil
}

// attachmentsAllow tells whether every alive attachment on cell allows key
// (the cell's terrain aside): a slide stops on a cell it can't pass
// (worldMap.slide).
func (m *worldMap) attachmentsAllow(cell [2]uint32, key uint32) bool {
	for _, a := range m.cellAttachments(cell[0], cell[1]) {
		if a.alive() && !a.allows(key) {
			return false
		}
	}
	return true
}
