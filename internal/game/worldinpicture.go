package game

// motor: World Within the Painting (activity type 79, WORLDINPICTURE):
// 4230 and 4667, the Lunar New Year boards of 2022 and 2023.
//
// What the client fixes [client: view/activity/worldinpicture/data/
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
	"context"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeWorldInPicture = 79 // ACTIVITY_TYPE_WORLDINPICTURE

	worldPictureTurn = 1 // ActivityConst.WORLDINPICTURE_OP_TURN
	worldPictureDraw = 2 // WORLDINPICTURE_OP_DRAW

	worldPictureDrawn = 0xB0FF4F02 // data2_list: landmark -> 1 (a key-value list, the row has no such column)
)

// worldPictureShips are the ships of a board, by board: for every tile
// revealed and for every landmark placed (Hai Chi and Hai Tien, the boards of
// 2022 and 2023) [wiki EN, each year's page, "World Within the Painting"].
var worldPictureShips = map[uint32][2]uint32{
	1: {502081, 502071},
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

// worldPictureOperation is the board's CS_11202.
func (game *Game) worldPictureOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		id, grid := worldPictureGridOf(config)
		if len(grid.Map) < 2 {
			return errActivityUnhandled
		}
		rows, columns := grid.Map[0], grid.Map[1]
		tile := func(row, column uint32) uint32 { return (row-1)*columns + column }
		revealed := func(row, column uint32) bool {
			return row >= 1 && column >= 1 && row <= rows && column <= columns && slices.Contains(state.Data1List, tile(row, column))
		}
		var drops []*protobuf.DROPINFO
		switch req.GetCmd() {
		case worldPictureTurn:
			row, column := req.GetArg1(), req.GetArg2()
			if row < 1 || column < 1 || row > rows || column > columns || state.Data2 == 0 || revealed(row, column) {
				return errWorldPictureTile
			}
			// WorldInPictureActiviyData:CanSelect
			if len(state.Data1List) > 0 && !revealed(row+1, column) && !revealed(row, column+1) && !revealed(row-1, column) && !revealed(row, column-1) {
				return errWorldPictureTile
			}
			state.Data2--
			state.Data1List = append(state.Data1List, tile(row, column))
			for _, box := range grid.Box {
				if len(box) >= 2 && box[0] == row && box[1] == column {
					if envelope := openRedPacketItem(now); envelope != 0 {
						drops = mergeDrop(drops, dropTypeVItem, envelope, 1)
					}
				}
			}
			if uint32(len(state.Data1List)) == rows*columns && worldPictureShips[id][0] != 0 {
				drops = mergeDrop(drops, dropTypeShip, worldPictureShips[id][0], 1)
			}
		case worldPictureDraw:
			all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
			if err != nil {
				return err
			}
			drawn := keyValueKeys(all[config.ID][worldPictureDrawn])
			landmark := req.GetArg1()
			if landmark < 1 || int(landmark) > len(grid.Zone) || state.Data3 == 0 || slices.Contains(drawn, landmark) || len(grid.Zone[landmark-1]) < 4 {
				return errWorldPictureLandmark
			}
			zone := grid.Zone[landmark-1]
			for row := zone[0]; row <= zone[2]; row++ {
				for column := zone[1]; column <= zone[3]; column++ {
					if !revealed(row, column) {
						return errWorldPictureLandmark
					}
				}
			}
			state.Data3--
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, worldPictureDrawn, landmark, 1); err != nil {
				return err
			}
			if len(drawn)+1 == len(grid.Zone) && worldPictureShips[id][1] != 0 {
				drops = mergeDrop(drops, dropTypeShip, worldPictureShips[id][1], 1)
			}
		default:
			return errActivityUnhandled
		}
		// the state first: a Red Envelope's drop reads and saves its own activity
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.AwardList = drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// openRedPacketItem is the Red Envelope of the envelopes' activity running at
// now, 0 when none runs.
func openRedPacketItem(now time.Time) uint32 {
	var item uint32
	for id, activity := range redPacketItems() {
		if _, open := openActivity(activity, now); open && (item == 0 || id < item) {
			item = id
		}
	}
	return item
}
