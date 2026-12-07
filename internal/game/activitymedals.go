package game

// The event sticker album: the Media Collection's album marks
// a sticker as owned when the player's activityMedalGroupList has it
// (Player:getActivityMedalExist), which the client fills from
// SC_11003.activity_medals ({key: the activity_medal_template id, value: when
// obtained}; Player:updateMedalList) and from a DROP_TYPE_ACTIVITY_MEDAL (33)
// drop (Drop's AddItem case: the medal, at the server time). A sticker comes
// as the virtual item of its medal (activity_medal_template.item, whose
// album_config is {2, medal}: Task.MEDAL_TYPE_ACT) from its task
// (activity_medal_template.task_id); the engine keeps it as that virtual item
// (questmore.go counts them for the 131 tasks).
//
// Here: the login lists the stickers held, and a sticker given shows to the
// client as its medal (type 33), as the album needs it.
//
// Not known: when each sticker was obtained (the engine keeps no date): the
// login sends its own time for every one.

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// DROP_TYPE_ACTIVITY_MEDAL (const.lua)
const dropTypeActivityMedal = 33

// stickerMedals are the stickers (virtual items with album_config {2,
// medal}), by item: their medal.
var stickerMedals = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		AlbumConfig json.RawMessage `json:"album_config"`
	}]("item_virtual_data_statistics")
	medals := map[uint32]uint32{}
	if err != nil {
		return medals
	}
	for id, row := range rows {
		var config []uint32
		if json.Unmarshal(row.AlbumConfig, &config) == nil && len(config) == 2 && config[0] == medalTypeActivity {
			medals[id] = config[1]
		}
	}
	return medals
})

// activityMedals is SC_11003.activity_medals: the stickers held.
func activityMedals(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) ([]*protobuf.KVDATA, error) {
	rows, err := queries.AdminListVirtualItems(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	var list []*protobuf.KVDATA
	for _, row := range rows {
		if medal := stickerMedals()[row.ItemID]; medal != 0 && row.Amount > 0 {
			list = append(list, &protobuf.KVDATA{Key: proto.Uint32(medal), Value: proto.Uint32(uint32(now.Unix()))})
		}
	}
	return list, nil
}

// showStickerAsMedal turns a sticker given into its medal for the client
// (grantDrops, once the virtual item is kept): the reply carrying this drop
// makes the client add the medal to its album.
func showStickerAsMedal(entry *protobuf.DROPINFO) {
	if medal := stickerMedals()[entry.GetId()]; medal != 0 && entry.GetType() == dropTypeVItem {
		entry.Type = proto.Uint32(dropTypeActivityMedal)
		entry.Id = proto.Uint32(medal)
		entry.Number = proto.Uint32(1)
	}
}
