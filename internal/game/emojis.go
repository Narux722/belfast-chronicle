package game

// The chat stickers earned: emoji_template's rows with achieve
// 1 (34 of them) are shown only once the server lists them in
// SC_11602.emoji_list (EmojiInfoRequestCommand keeps the achieve ones);
// the others are everyone's. They come as DROP_TYPE_EMOJI (17) drops, the
// client adding them itself (Drop's AddItem case: EmojiProxy:addNewEmojiID):
// from skins (ship_skin_reward: owning the skin, its stickers), from
// minigames (mini_game.simple_config_data.drop_ids) and from other event
// rewards.
//
// Here: a sticker drop is kept (attire_frames, by its drop type) and
// SC_11602 lists the kept ones and those of the skins owned.

import (
	"context"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// DROP_TYPE_EMOJI (const.lua)
const dropTypeEmoji = 17

// skinEmojis are ship_skin_reward's stickers, by skin.
var skinEmojis = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		Reward [][]uint32 `json:"reward"`
	}]("ship_skin_reward")
	byskin := map[uint32][]uint32{}
	if err != nil {
		return byskin
	}
	for id, row := range rows {
		for _, reward := range row.Reward {
			if len(reward) >= 2 && reward[0] == dropTypeEmoji {
				byskin[id] = append(byskin[id], reward[1])
			}
		}
	}
	return byskin
})

// earnableEmojis are emoji_template's stickers that have to be earned
// (achieve 1): the ones a drop gives. The others are everyone's.
var earnableEmojis = sync.OnceValue(func() map[uint32]bool {
	earnable := map[uint32]bool{}
	rows, err := gamedata.Table[struct {
		Achieve uint32 `json:"achieve"`
	}]("emoji_template")
	if err != nil {
		return earnable
	}
	for id, row := range rows {
		if row.Achieve == 1 {
			earnable[id] = true
		}
	}
	return earnable
})

// earnedEmojis are the stickers the commander has: the ones given and the
// ones of the skins owned.
func earnedEmojis(ctx context.Context, queries *db.Queries, commanderID uint32) ([]uint32, error) {
	frames, err := queries.ListAttireFrames(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	var list []uint32
	for _, frame := range frames {
		if frame.DropType == dropTypeEmoji {
			list = append(list, frame.FrameID)
		}
	}
	skins, err := queries.AdminListSkins(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	for _, skin := range skins {
		list = append(list, skinEmojis()[skin.SkinID]...)
	}
	slices.Sort(list)
	return slices.Compact(list), nil
}

// handleEmojiInfo answers EmojiInfoRequestCommand (CS_11601): the stickers
// earned.
func (game *Game) handleEmojiInfo(client *connection.Client, req *protobuf.CS_11601) error {
	list, err := earnedEmojis(context.Background(), game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11602{EmojiList: list})
}
