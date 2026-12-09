package game

// The world repair packs by value (201-204, usage_world_healing_value):
// WorldMapShip:RegenerateValue heals floor(value / Durability × 10000) of
// hp_rant, with Durability from getProperties(nil, true, false): base and
// growth at the ship's level, its enhancement, affinity and retrofits
// (shipBaseProperty) and its gear's durability, with no meowfficers, Fleet
// Technology or world buffs. The engine used to divide by the base and
// growth alone, so it healed more than the client showed and the hp jumped
// at the next load.

import (
	"github.com/ggmolly/belfast/internal/db"
)

// worldShipDurability is a ship's getProperties(nil, true, false)
// durability.
func (tx *Tx) worldShipDurability(id uint32) (float64, error) {
	ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: id, CommanderID: tx.commanderID})
	if err != nil {
		return 0, err
	}
	strengths, err := tx.ListShipStrengths(tx.ctx, ship.ID)
	if err != nil {
		return 0, err
	}
	retrofits, err := tx.ListShipTransforms(tx.ctx, ship.ID)
	if err != nil {
		return 0, err
	}
	rows, err := tx.ListShipEquipments(tx.ctx, ship.ID)
	if err != nil {
		return 0, err
	}
	slots := make([]uint32, shipEquipSlots)
	for _, row := range rows {
		if row.Pos >= 1 && row.Pos <= shipEquipSlots {
			slots[row.Pos-1] = row.EquipID
		}
	}
	gear := 0.0
	for _, equip := range activeEquipments(slots) {
		gear += equipEvasions[equip].durability
	}
	meta, err := metaAttrAdditions(tx.ctx, tx.Queries, ship) // motor: a META ship's repair milestones may add durability (chapterrecon.go)
	if err != nil {
		return 0, err
	}
	base := shipBaseProperty(reconShip{ship: ship, strengths: strengths, retrofits: retrofits, slots: slots, meta: meta}, propertyDurability, attributeDurability)
	return calcFloor(base) + gear, nil
}
