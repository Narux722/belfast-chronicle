//go:build !core

package game

import (
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// What a commander holds in a currency nothing reads any more is given at login as the
// one that is, once: holding none of the old is what tells it was done.
//   - What a rotation's missions paid before they paid the one that is read
//     (internal/gamedata local_rotationcurrencies.go): the vouchers of the outfits for
//     rent of other runs, and the points of Divergent Chessboard, which its points page
//     counts like any others.
//   - What is left of a run that no rotation opens (leftCurrencies): it is spent in the
//     shop of the one that stays, which sells the same at the same price. It was earned
//     and counted in its own page, so the other's doesn't count it.

// heldAs is what a currency is given as.
type heldAs struct {
	kind, id uint32
	counts   bool // for the points page of the new one too
}

// leftCurrencies are the ones of a run that left, by resource, besides the ones of the
// runs another stands in for (runCurrencies).
var leftCurrencies = map[uint32]heldAs{
	// Rising of the Ship Heroes!: its second run (March 2024) was in r11, and the
	// first (October 2022) is in r07
	399: {dropTypeResource, 281, false},
	// Turmoil in the Ninja Castle: the UR vouchers of its first run (item 65682),
	// which its missions paid and the shop its rotation opens doesn't take
	542: {dropTypeVItem, 221015, true},
}

// rotationHeld are the currencies nothing reads with the active rotation, each with
// what it is given as; none without a rotation.
var rotationHeld = sync.OnceValue(func() map[uint32]heldAs {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		return nil
	}
	rotation, active := config.Find(config.Active)
	if !active {
		return nil
	}
	return heldCurrencies(config, rotation)
})

func heldCurrencies(config gamedata.RotationConfig, rotation gamedata.RotationEntry) map[uint32]heldAs {
	held := map[uint32]heldAs{}
	retired, err := gamedata.RetiredCurrencies(rotation)
	if err != nil {
		logger.WithFields("Rotation").Warn("its retired currencies: " + err.Error())
	}
	for old, now := range retired {
		held[old] = heldAs{dropTypeResource, now, true}
	}
	for old, now := range runCurrencies(config) {
		if !rotationsUse(config, old) {
			held[old] = heldAs{dropTypeResource, now, false}
		}
	}
	for old, now := range leftCurrencies {
		if !rotationsUse(config, old) {
			held[old] = now
		}
	}
	return held
}

// rotationsUse tells whether something that a rotation of the file opens pays a
// currency, charges it or counts it.
func rotationsUse(config gamedata.RotationConfig, currency uint32) bool {
	is := func(kind, id uint32) bool {
		kind, id = placeholderDrop(kind, id)
		return kind == dropTypeResource && id == currency
	}
	open := map[uint32]bool{}
	for _, rotation := range config.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				open[id] = true
				activity := activityConfigs[id]
				if isPTPage(activity.Type) {
					if eventPages().pts[activity.ConfigID].Pt == currency {
						return true
					}
				}
				for _, task := range checkIDs(activity.ConfigData) {
					if slices.ContainsFunc(taskConfigs[task].awards, func(award []uint32) bool { return len(award) >= 3 && is(award[0], award[1]) }) {
						return true
					}
				}
			}
		}
	}
	for _, goods := range eventPages().goods {
		if open[goods.Activity] && is(goods.ResourceCategory, goods.ResourceType) {
			return true
		}
	}
	return false
}

// exchangeHeld turns what the commander holds in those currencies into what they are
// given as. It returns how many of them it turned.
func (tx *Tx) exchangeHeld(held map[uint32]heldAs) (int, error) {
	if len(held) == 0 {
		return 0, nil
	}
	rows, err := tx.ListResources(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, err
	}
	turned := 0
	for _, row := range rows {
		now, ok := held[row.ResourceID]
		if !ok || row.Amount == 0 {
			continue
		}
		if err := tx.SpendResource(row.ResourceID, row.Amount); err != nil {
			return turned, err
		}
		if now.counts {
			err = tx.grantDrops([]*protobuf.DROPINFO{dropInfo(now.kind, now.id, row.Amount)})
		} else {
			err = tx.AddResource(now.id, row.Amount)
		}
		if err != nil {
			return turned, err
		}
		turned++
		logger.WithFields("Rotation", logger.FieldValue("commander", tx.commanderID), logger.FieldValue("from", row.ResourceID), logger.FieldValue("to", now.id), logger.FieldValue("amount", row.Amount)).Info("held in a currency nothing reads, given as the one that is")
	}
	return turned, nil
}
