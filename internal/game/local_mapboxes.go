//go:build !core

package game

// The map's boxes, what the official server decides without a source (local):
// which box a "?" holds and what
// a chest gives. The engine places them (chaptercells.go: box cells,
// box_refresh) and opens them; this layer:
//   - draws each box at random, evenly, from the cell's own box_list when it
//     has one, else from the stage's random_box_list, keeping only the boxes
//     the engine opens (chests, strategies, ammo): the treasure fleet's box
//     (4001, BoxEnemy) has no battle yet;
//   - fills the chests: a Supply Chest n gives supply_chest_gold × n gold; a
//     Snack Chest one food of its tier; a Gear Chest one Tech Pack of its
//     tier, of a nation drawn at random.
// Off, no box shows up. Read the first time a map spawns its
// boxes.
//
// data/<region>/server/map_boxes.json:
//
//	{"enabled": true, "supply_chest_gold": 100,
//	 "supply_chests": [1, 2, ...], "snack_chests": {"21": 50001, ...},
//	 "gear_chests": {"101": [30011, 30021, 30031, 30041], ...}}

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type mapBoxesConfig struct {
	Enabled         bool                `json:"enabled"`
	SupplyChestGold uint32              `json:"supply_chest_gold"`
	SupplyChests    []uint32            `json:"supply_chests"`
	SnackChests     map[string]uint32   `json:"snack_chests"`
	GearChests      map[string][]uint32 `json:"gear_chests"`
}

// mapBoxes is map_boxes.json, nil when off (no file, enabled false or an
// error in it: logged).
var mapBoxes = sync.OnceValue(func() *mapBoxesConfig {
	raw, err := gamedata.ServerFile("map_boxes.json")
	if err != nil || raw == nil {
		return nil
	}
	var config mapBoxesConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("MapBoxes").Warn(fmt.Sprintf("map_boxes.json: %v (no boxes on the maps)", err))
		return nil
	}
	logger.WithFields("MapBoxes").Info(fmt.Sprintf("boxes on the maps: %v", config.Enabled))
	if !config.Enabled {
		return nil
	}
	return &config
})

// localMapBox draws the box of a box cell from its own list, else the
// stage's, 0 when the option is off or no box the engine opens is listed.
func localMapBox(cellList, stageList []uint32) uint32 {
	if mapBoxes() == nil {
		return 0
	}
	list := cellList
	if len(list) == 0 {
		list = stageList
	}
	var boxes []uint32
	for _, id := range list {
		if box, ok := chapterBoxes()[id]; ok && slices.Contains([]uint32{boxDrop, boxStrategy, boxSupply}, box.Type) {
			boxes = append(boxes, id)
		}
	}
	if len(boxes) == 0 {
		return 0
	}
	return boxes[rand.IntN(len(boxes))]
}

// localBoxDrops is what a chest (BoxDrop) gives, nil when off or unknown.
func localBoxDrops(box uint32) []*protobuf.DROPINFO {
	config := mapBoxes()
	if config == nil {
		return nil
	}
	key := strconv.FormatUint(uint64(box), 10)
	switch {
	case slices.Contains(config.SupplyChests, box):
		return []*protobuf.DROPINFO{dropInfo(dropTypeResource, ResourceGold, config.SupplyChestGold*box)}
	case config.SnackChests[key] != 0:
		return []*protobuf.DROPINFO{dropInfo(dropTypeItem, config.SnackChests[key], 1)}
	case len(config.GearChests[key]) > 0:
		packs := config.GearChests[key]
		return []*protobuf.DROPINFO{dropInfo(dropTypeItem, packs[rand.IntN(len(packs))], 1)}
	}
	return nil
}

// The layer comes in through the engine's extension points.
func init() {
	mapBoxExt = localMapBox
	mapBoxDropsExt = localBoxDrops
}
