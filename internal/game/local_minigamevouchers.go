//go:build !core

package game

// The UR vouchers of an event minigame's rounds in a rotation
// (layer). A rotation may run an event's original shop with the minigame of
// its rerun, or the other way round (r10: the shop of Substellar Crepuscule's
// first run, Manjuu Curling from the second), and each run has vouchers of
// its own: the rounds then gave vouchers the open shop doesn't take. With a
// rotation active they give those of the UR exchange page of the minigame's
// own event.

import (
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

func init() {
	official := miniGameVoucherPageExt
	miniGameVoucherPageExt = func(hub miniGameHubConfig, listed uint32, now time.Time) uint32 {
		if page := rotationVoucherPage(hub.ActID, now); page != 0 {
			return page
		}
		return official(hub, listed, now)
	}
}

// rotationVoucherPage is the open UR exchange page of an activity's event in
// the active rotation, 0 without one.
func rotationVoucherPage(activity uint32, now time.Time) uint32 {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return 0
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return 0
	}
	for _, event := range rotation.Events {
		if !slices.Contains(event.Activities, activity) {
			continue
		}
		for _, id := range event.Activities {
			if page, open := openActivity(id, now); open && page.Type == activityTypeURExchange {
				return id
			}
		}
	}
	return 0
}
