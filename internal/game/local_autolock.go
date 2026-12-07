//go:build !core

package game

// Auto-lock (local, single-player): one ship of each kind (ship group,
// template_id / 10) stays locked, so it can't be retired or used as fodder by
// mistake; the copies are left as they are.
//   - a ship the commander gets is locked when it has no locked ship of its
//     group yet (AddShip);
//   - at every login, a group without a locked ship gets its best one locked
//     (highest level, then limit break, then the newest), which also covers
//     the dock the commander had before.
//
// server/auto_lock.json: {"enabled": true}

import (
	"context"
	"fmt"
	"sort"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

var autoLockOn bool

func loadAutoLock() error {
	autoLockOn = false
	raw, err := gamedata.ServerFile("auto_lock.json")
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled bool `json:"enabled"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/auto_lock.json: %w", err)
	}
	autoLockOn = config.Enabled
	if autoLockOn {
		logger.WithFields("AutoLock").Info("on: one ship of each kind is kept locked")
	}
	return nil
}

// lockIfFirstOfGroup locks a ship just created when the commander has no
// locked ship of its group, and tells whether it did.
func lockIfFirstOfGroup(ctx context.Context, queries *db.Queries, ship *db.Ship) (bool, error) {
	if !autoLockOn || ship.IsLocked {
		return false, nil
	}
	count, err := queries.CountLockedShipsOfGroup(ctx, ship.CommanderID, ship.TemplateID/10)
	if err != nil || count > 0 {
		return false, err
	}
	if err := queries.SetShipLocked(ctx, db.SetShipLockedParams{IsLocked: true, ID: ship.ID, CommanderID: ship.CommanderID}); err != nil {
		return false, err
	}
	ship.IsLocked = true
	return true, nil
}

// lockOnePerGroup locks the best ship of every group that has none locked,
// in ships (the commander's dock, updated in place). It returns how many it
// locked.
func lockOnePerGroup(ctx context.Context, queries *db.Queries, ships []db.Ship) (int, error) {
	if !autoLockOn {
		return 0, nil
	}
	byGroup := map[uint32][]int{}
	for i, ship := range ships {
		byGroup[ship.TemplateID/10] = append(byGroup[ship.TemplateID/10], i)
	}
	locked := 0
	for _, indexes := range byGroup {
		has := false
		for _, i := range indexes {
			if ships[i].IsLocked {
				has = true
				break
			}
		}
		if has {
			continue
		}
		sort.Slice(indexes, func(a, b int) bool {
			x, y := ships[indexes[a]], ships[indexes[b]]
			if x.Level != y.Level {
				return x.Level > y.Level
			}
			if x.TemplateID != y.TemplateID {
				return x.TemplateID > y.TemplateID // the limit broken star
			}
			return x.ID > y.ID
		})
		best := &ships[indexes[0]]
		if err := queries.SetShipLocked(ctx, db.SetShipLockedParams{IsLocked: true, ID: best.ID, CommanderID: best.CommanderID}); err != nil {
			return locked, err
		}
		best.IsLocked = true
		locked++
	}
	return locked, nil
}

// The layer comes in through the engine's extension points.
func init() {
	newShipLockExt = lockIfFirstOfGroup
}
