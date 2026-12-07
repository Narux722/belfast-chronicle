package game

// motor: World Within the Painting (activity type 79, WORLDINPICTURE):
// 4667, the Lunar New Year board of 2023.
//
// What the client fixes [cliente: view/activity/worldinpicture/data/
// worldinpictureactiviydata.lua; controller/command/activity/
// activityworldinpicturecommand.lua; model/vo/drop.lua (virtual_type 15);
// activity_event_grid; gametip worldinpicture_help]:
//   - data1 names the board (activity_event_grid, config_data[1]): its size,
//     its treasure chests {row, column, drop} and its landmarks {row, column,
//     row, column}; data2 are the Exploration Points and data3 the Landmark
//     Points, which come as drops of the board's ticket_item and explore_item;
//   - CS_11202 cmd 1 reveals a tile (arg1 the row, arg2 the column) for an
//     Exploration Point: the first anywhere, the others next to a revealed
//     one; the client adds its number ((row - 1) * columns + column) to
//     data1_list. cmd 2 places a landmark (arg1 which) for a Landmark Point,
//     with its tiles revealed: it joins data2_list;
//   - "You may come across treasure chests on the way. Finding these will
//     reward you with Red Envelopes... Spending all available Exploration
//     Points will award you with the new shipgirl Hai Chi... spending all
//     available Landmark Points will also award you with another new
//     shipgirl, Hai Tien" (the help; the wiki's Happy Lunar New Year 2023
//     says the same).
//
// A chest gives one Red Envelope of the envelopes' activity running (the
// chests' drop is a table of the official server; the help names what it is,
// not how many). What a landmark gives by itself ("grant you rewards") no
// source says: nothing but the ship of the last one.

import (
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	activityTypeWorldInPicture = 79 // ACTIVITY_TYPE_WORLDINPICTURE

	worldPictureTurn = 1 // ActivityConst.WORLDINPICTURE_OP_TURN
	worldPictureDraw = 2 // WORLDINPICTURE_OP_DRAW

	worldPictureDrawn = 0xB0FF4F02 // data2_list: landmark -> 1 (a key-value list, the row has no such column)
)

// worldPictureShips are the ships of a board, by board: for every tile
// revealed and for every landmark placed (Hai Chi and Hai Tien, the board of
// 2023).
var worldPictureShips = map[uint32][2]uint32{
	2: {502081, 502071},
}

var (
	errWorldPictureTile     = refusal{"not a tile to reveal, or no Exploration Points", resultFailed}
	errWorldPictureLandmark = refusal{"not a landmark to place, or no Landmark Points", resultFailed}
)

type worldPictureGrid struct {
	Map         []uint32   `json:"map"`
	Zone        [][]uint32 `json:"zone"`
	Box         [][]uint32 `json:"box"`
	TicketItem  uint32     `json:"ticket_item"`
	ExploreItem uint32     `json:"explore_item"`
}

var worldPictureGrids = sync.OnceValue(func() map[uint32]worldPictureGrid {
	rows, _ := gamedata.Table[worldPictureGrid]("activity_event_grid")
	return rows
})

// worldPictureGridOf is the board of an activity (config_data[1]) and its id.
func worldPictureGridOf(config activityConfig) (uint32, worldPictureGrid) {
	ids := gamedata.IDs(config.ConfigData)
	if len(ids) == 0 {
		return 0, worldPictureGrid{}
	}
	return ids[0], worldPictureGrids()[ids[0]]
}

// worldPicturePoint is what an item of a board gives: the activity, and
// whether it is a Landmark Point.
type worldPicturePoint struct {
	activity uint32
	landmark bool
}

// worldPictureItems are the boards' items, by item.
var worldPictureItems = sync.OnceValue(func() map[uint32]worldPicturePoint {
	items := map[uint32]worldPicturePoint{}
	for id, config := range activityConfigs {
		if config.Type != activityTypeWorldInPicture {
			continue
		}
		_, grid := worldPictureGridOf(config)
		if grid.TicketItem != 0 {
			items[grid.TicketItem] = worldPicturePoint{activity: id}
		}
		if grid.ExploreItem != 0 {
			items[grid.ExploreItem] = worldPicturePoint{activity: id, landmark: true}
		}
	}
	return items
})

// addWorldPicturePoints is a drop of a board's item: its points while the
// board runs (the client adds them itself), any other virtual item otherwise.
func (tx *Tx) addWorldPicturePoints(id, count uint32, now time.Time) error {
	point := worldPictureItems()[id]
	config, open := openActivity(point.activity, now)
	if !open {
		return tx.AddVirtualItem(id, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if point.landmark {
		state.Data3 += count
	} else {
		state.Data2 += count
	}
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// worldPictureInfo is the board as the client reads it: data1 the board and
// data2_list the landmarks placed.
func worldPictureInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	id, _ := worldPictureGridOf(config)
	info.Data1 = proto.Uint32(id)
	info.Data2List = slices.Sorted(slices.Values(keyValueKeys(lists[worldPictureDrawn])))
}

