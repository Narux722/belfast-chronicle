package game

// The Siren Strongholds' layouts are in the client's tables:
// world_event_data 6102xxx-6107xxx, one family per shape of the stronghold
// templates (the 72 templates 301000-372000 come in 6 shapes). Each family
// has the cell of the final node (X010), of the four Siren nodes (X001-
// X004, the variants 6001000-6004000, one each), of the two allied nodes
// (X020, X021), and of its content: X030 a random container or node, X031
// and X032 Meowfficer search points, X040 islands and resources, and its
// own devices (Blockade Devices, currents and weather, resources). The CN
// wiki (大型作战_作战 §塞壬要塞海域): 2 allied, 4 small Siren and 1 large
// Siren node in every stronghold, and two Meowfficer search points and
// several resource points. A template's family is the one whose nodes all
// stand on walkable cells of it (each fits one shape and no other). The
// engine used to make the layout up (the final node nearest the centre, the
// nodes far apart, four of five variants at random, none of the content).
// The allied nodes stand on X020 and X021 from the start and the retake goes
// for one of them (worldstrongholdallied.go); a Stronghold made before that
// keeps the engine's older retake on a captured node (beginRetake).

import (
	"math/rand/v2"
	"slices"
	"sync"
)

// strongholdLayoutFamilies are the layout families, by shape.
var strongholdLayoutFamilies = []uint32{6102, 6103, 6104, 6105, 6106, 6107}

// strongholdLayoutRoots are a family's roots placed by the engine itself:
// the nodes (X001-X004), the final node (X010) and the allied nodes (X020,
// X021).
func strongholdLayoutRoot(id uint32) bool {
	switch id % 1000 {
	case 1, 2, 3, 4, 10, 20, 21:
		return true
	}
	return false
}

// eventCell is a single-cell event's cell.
func eventCell(id uint32) ([2]uint32, bool) {
	grid := worldEvents[id].Grid
	if len(grid) != 1 || len(grid[0]) < 2 || grid[0][0] < 0 || grid[0][1] < 0 {
		return [2]uint32{}, false
	}
	return [2]uint32{uint32(grid[0][0]), uint32(grid[0][1])}, true
}

var strongholdLayoutCache sync.Map // template id → strongholdLayoutFit

type strongholdLayoutFit struct {
	family uint32
	sites  [][2]uint32
}

// strongholdLayout is a template's layout family and its sites (the final
// node, then the Siren nodes 1 to 4); family 0 when none fits.
func strongholdLayout(templateID uint32, template *worldTemplate) (uint32, [][2]uint32) {
	if fit, ok := strongholdLayoutCache.Load(templateID); ok {
		return fit.(strongholdLayoutFit).family, fit.(strongholdLayoutFit).sites
	}
	fit := strongholdLayoutFit{}
	for _, family := range strongholdLayoutFamilies {
		final, ok := eventCell(family*1000 + 10)
		if !ok || !structureFits(template, final, strongholdFinal) {
			continue
		}
		sites := [][2]uint32{final}
		for i := range 4 {
			cell, ok := eventCell(family*1000 + uint32(i) + 1)
			if !ok || !structureFits(template, cell, strongholdNodes[i]) {
				break
			}
			sites = append(sites, cell)
		}
		if len(sites) == 5 {
			fit = strongholdLayoutFit{family: family, sites: sites}
			break
		}
	}
	strongholdLayoutCache.Store(templateID, fit)
	return fit.family, fit.sites
}

// structureFits tells whether structure root's cells at cell are all
// walkable cells of the template.
func structureFits(template *worldTemplate, cell [2]uint32, root uint32) bool {
	for _, c := range boxCells(cell, structureBox(root), 0) {
		if c[0] < 0 || c[1] < 0 || !template.isWalkable(uint32(c[0]), uint32(c[1])) {
			return false
		}
	}
	return true
}

// placeStrongholdContent puts a layout family's content (what isn't a
// node) on its cells and builds it.
func (op *worldOp) placeStrongholdContent(template *worldTemplate, family uint32, rng *rand.Rand) {
	var ids []uint32
	for id := range worldEvents {
		if id/1000 == family && !strongholdLayoutRoot(id) && !worldSpawnedEvents[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	before := slices.Clone(op.m.Attachments)
	for _, id := range ids {
		spawnWorldEvent(op.m, template, id, nil, rng)
	}
	op.settle(func(a *worldAttachment) bool { return !slices.Contains(before, a) })
	op.m.openGates()
}
