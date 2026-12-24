package game

// motor: Manjuu Misadventures, the tower of the Manjuu plaza (mini-game type 4, game 13).
//
// What the client sends (CMD_SPECIAL_GAME) and reads back after every one, its lists
// [client: view/minigame/gamemediator/towerclimbingmediator.lua,
// towerclimbingcollectionmediator.lua, gameview/towerclimbinggameview.lua,
// minigamedatacreator.lua]:
//   - op 3 {height, album}: the best height with the album chosen; list 1, by album,
//     value2;
//   - op 4 {score, map}: the best score of a map; list 2, by map, value;
//   - op 2 {album}: its prize, once the height reaches its last step; list 1, value 1.
//
// The steps and the prize of an album are simple_config_data, [[steps], [prizes]] each;
// a prize the client has no item for isn't given.

import (
	"encoding/json"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	towerAlbums = 1
	towerScores = 2

	towerClaim  = 2
	towerHeight = 3
	towerScore  = 4
)

// towerClimbing keeps what a run of the tower did, or gives the prize of an album.
func (tx *Tx) towerClimbing(config miniGameConfig, args []uint32) ([]*protobuf.DROPINFO, error) {
	op := argAt(args, 1)
	list, key := uint32(towerAlbums), argAt(args, 3)
	switch op {
	case miniGameRequestFetch:
		return nil, nil
	case towerClaim:
		key = argAt(args, 2)
	case towerScore:
		list = towerScores
	case towerHeight:
	default:
		return nil, errRefused
	}
	if key == 0 {
		return nil, errRefused
	}
	row := db.SaveMiniGameValueParams{CommanderID: tx.commanderID, GameID: config.ID, ListKey: list, Key: key}
	values, err := tx.ListMiniGameValues(tx.ctx, db.ListMiniGameValuesParams{CommanderID: tx.commanderID, GameID: config.ID})
	if err != nil {
		return nil, err
	}
	for _, value := range values {
		if value.ListKey == list && value.Key == key {
			row.Value, row.Value2 = value.Value, value.Value2
		}
	}
	var prize []*protobuf.DROPINFO
	switch op {
	case towerHeight:
		row.Value2 = max(row.Value2, args[2])
	case towerScore:
		row.Value = max(row.Value, args[2])
	case towerClaim:
		steps, drops := towerAlbum(config, key)
		if len(steps) == 0 || row.Value != 0 || row.Value2 < steps[len(steps)-1] {
			return nil, errRefused
		}
		row.Value = 1
		prize = configDrops(clientHoldableDrops(drops))
		if err := tx.grantDrops(prize); err != nil {
			return nil, err
		}
	}
	return prize, tx.SaveMiniGameValue(tx.ctx, row)
}

// towerAlbum are the steps of an album (1-based) and what it gives.
func towerAlbum(config miniGameConfig, album uint32) (steps []uint32, drops [][]uint32) {
	var albums [][]json.RawMessage
	if json.Unmarshal(config.SimpleConfigData, &albums) != nil || int(album) > len(albums) || len(albums[album-1]) < 2 {
		return nil, nil
	}
	if json.Unmarshal(albums[album-1][0], &steps) != nil || json.Unmarshal(albums[album-1][1], &drops) != nil {
		return nil, nil
	}
	return steps, drops
}
