package game

// What an Operation Siren battle can drop is what the client shows before
// it: world_expedition_data award_display_world, by the zone's difficulty
// (WorldPreCombatLayer). A "Pawn" shows the three containers, the Emergency
// Repair Pack and coins; a Promoted "Pawn" META Coordinates, Special Item
// Tokens, containers, the repair pack and coins (some also prototypes,
// reports and plans); none shows the T4 Random Gear Part or the Coordinate
// Loggers, which world_item_data_origin only gives from the port shop, the
// zone control reward, the voucher shop and missions. The engine's loot
// (its amounts and chances have no source) is kept to what is shown: it
// used to give the gear part and loggers from Promoted "Pawns".

import (
	"encoding/json"
	"slices"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// worldDisplayedLoot keeps of drops what enemy's award_display_world shows
// for difficulty; all of it when the enemy shows nothing for it.
func worldDisplayedLoot(drops []*protobuf.DROPINFO, enemy, difficulty uint32) []*protobuf.DROPINFO {
	var shown [][2]uint32
	for _, raw := range worldExpeditions[enemy].AwardDisplayWorld {
		var entry []json.RawMessage
		if json.Unmarshal(raw, &entry) != nil || len(entry) < 2 || rawUint(entry[0]) != difficulty {
			continue
		}
		var items [][]uint32
		if json.Unmarshal(entry[1], &items) != nil {
			continue
		}
		for _, item := range items {
			if len(item) >= 2 {
				shown = append(shown, [2]uint32{item[0], item[1]})
			}
		}
	}
	if len(shown) == 0 {
		return drops
	}
	if slices.Contains(shown, [2]uint32{dropTypeVItem, vitemMetaCoords}) { // the Dossier's come with them, unannounced (withDossierCoordinates)
		shown = append(shown, [2]uint32{dropTypeVItem, vitemWorldBossPastPt})
	}
	return slices.DeleteFunc(slices.Clone(drops), func(drop *protobuf.DROPINFO) bool {
		return !slices.Contains(shown, [2]uint32{drop.GetType(), drop.GetId()})
	})
}
