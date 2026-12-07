package game

// World items bought that open by themselves: world_item_data_template
// open_directly 1 is set on exactly the 21 usage_drop items the ports sell
// (Coordinate Loggers R2-R6 and Siren R4-R6, containers, reports, the T4
// Random Gear Part, prototype parts and materials). The client never reads
// the field for world items, so it is the server's; the JP wiki: what is
// bought in a port is used at once (セイレーン作戦/アイテム一覧). The
// purchase gives what opening it gives, not the item. It used to give the
// item: an extra step in the bag, and what wasn't opened before the reset
// was lost (they turn into nothing).

import (
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// worldOpenDirectly are the world items with open_directly 1.
var worldOpenDirectly = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		OpenDirectly uint32 `json:"open_directly"`
	}]("world_item_data_template")
	open := map[uint32]bool{}
	if err != nil {
		return open
	}
	for id, row := range rows {
		if row.OpenDirectly == 1 {
			open[id] = true
		}
	}
	return open
})

// openDirectly replaces the world items of drops that open by themselves
// with what opening them gives.
func openDirectly(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var opened []*protobuf.DROPINFO
	for _, drop := range drops {
		item, ok := worldItems[drop.GetId()]
		if drop.GetType() != dropTypeWorldItem || !ok || !worldOpenDirectly()[drop.GetId()] || item.Usage != worldUsageDrop {
			opened = append(opened, drop)
			continue
		}
		if inside := worldItemDrops(drop.GetId(), item, drop.GetNumber()); len(inside) > 0 {
			opened = append(opened, inside...)
		} else {
			opened = append(opened, drop)
		}
	}
	return opened
}
