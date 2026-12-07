package game

import "encoding/json"

// motor: Operation Siren story maps (2026-11-29). The generator places every
// event of a story map (map id * 100 + n) that no effect spawns
// (placeFamilyEvents). Upstream only counted the spawns of effect type 9, so
// the events spawned by type 10 (EffectEvent "spawn relative": their grid is
// always an offset from the spawning event) were put on the map from the
// start, an offset such as [[0, 0]] read as the cell (0, 0). Their effects
// then ran out of order as soon as the fleet entered the map, the client
// running any event whose next effect has autoactivate > 0
// (WorldMap:CheckInteractive). On map 202 (template 2020) event 20231, meant
// to appear when the "Pawn" fleet 20230 at (4, 6) is beaten (effect 202301),
// spawned the scanning nodes 20250 and 20251 early and started the scanning
// guide WorldG141 with the fleet still at the entrance (0, 10): the guide
// asserts the Hidden Resource Node at (6, 8) is in sight
// (WorldScene:GuideShowScannerEvent) and the game hung in "SCANNING...".
//
// Counting type 10 changes nothing else: no world_chapter_template maps to the
// three controllers (100000, 6030000, 6040000) a type 10 effect also names,
// and the arrival events (worldArrivalEvents) lose only the type 10 ones,
// whose negative offsets made them look like events of another map.

// relativeSpawnCounts tells whether an effect type's events are spawned ones
// (worldSpawnedEvents) besides worldEffectSpawnEvents.
func relativeSpawnCounts(effectType uint32) bool {
	return effectType == worldEffectSpawnRelative
}

// motor: the events a replacement or a choice brings are spawned ones too
// (the audit's mapas-14). worldSpawnedEvents counted the
// effects that add events (9, 10) only, so the events that come in by
// replacing another (39 [a, b], 51 [[a, b], …]: b takes a's place) or by a
// choice (38 [count, [events…]]) were put on their story map from the start
// (placeFamilyEvents) and on arrival (worldArrivalEvents): Memphis' "after"
// sign 26013 at (3, 8) from the beginning on map 260, and the same on the
// families 820, 823, 826, 860, 866, 892, 900 and 951.

// worldEffectChoose and worldEffectReplaceMany are effect types 38 and 51.
const (
	worldEffectChoose      = 38
	worldEffectReplaceMany = 51
)

// addReplacedEvents marks in spawned the events effects of types 38, 39
// and 51 bring onto a map.
func addReplacedEvents(spawned map[uint32]bool) {
	for _, effect:= range worldEffects {
		var raw []json.RawMessage
		if json.Unmarshal(effect.Params, &raw) != nil {
			continue
		}
		var ids []uint32
		switch effect.EffectType {
		case worldEffectReplace:
			if len(raw) == 2 {
				ids = append(ids, rawUint(raw[1]))
			}
		case worldEffectReplaceMany:
			for _, pair:= range raw {
				var ab []uint32
				if json.Unmarshal(pair, &ab) == nil && len(ab) == 2 {
					ids = append(ids, ab[1])
				}
			}
		case worldEffectChoose:
			if len(raw) == 2 {
				var list []uint32
				if json.Unmarshal(raw[1], &list) == nil {
					ids = append(ids, list...)
				}
			}
		}
		for _, id:= range ids {
			if _, ok:= worldEvents[id]; ok && id != 0 {
				spawned[id] = true
			}
		}
	}
}