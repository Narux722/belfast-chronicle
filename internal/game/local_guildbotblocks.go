//go:build !core

package game

// The guild's bots on the commander's blacklists (local).
//
// A bot's line in the guild chat opens its profile, with the button that
// blocks a player, and the island's Friends page adds a member of the guild to
// the island's own white or black list. A bot is not a commander: the first
// was refused ("Player Does Not Exist."), and the second kept a list whose
// page showed nobody, so nobody could be taken off it. Now a bot is blocked
// and unblocked as any player, the client hiding its lines itself, and the
// lists show it. A bot that left the guild stays on the list it is on, as a
// player would.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildBotBlocksKey is the settings key of the bots a commander blocked, their
// ids in the order they were.
const guildBotBlocksKey = "local_guild_bot_blocks_%d"

// guildBotByID is the bot of an id: the guild's, or one that left, made again
// from its id. ok is false for an id no bot can have.
func guildBotByID(id uint32, now time.Time) (guildBotData, bool) {
	if bot, ok := guildBotLookup(id); ok {
		return bot, true
	}
	if guildBotsConf == nil || !isGuildBotID(id) {
		return guildBotData{}, false
	}
	key := id - guildBotBase
	slot, gen := key%1000, key/1000
	if slot == 0 || slot > guildBotMaxSlot {
		return guildBotData{}, false
	}
	bot := guildBotsConf.newGuildBot(&guildBotsState{}, slot, gen, 0, now)
	bot.LeftAt = now.Unix()
	return *bot, true
}

// guildBotBlocks are the ids of the bots a commander blocked.
func guildBotBlocks(ctx context.Context, queries *db.Queries, commanderID uint32) ([]uint32, error) {
	raw, err := queries.GetLocalSetting(ctx, fmt.Sprintf(guildBotBlocksKey, commanderID))
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	var ids []uint32
	if err := json.Unmarshal(raw, &ids); err != nil {
		guildBotsWarning("the blocked bots are unreadable (%v): the list starts over", err)
		return nil, nil
	}
	return ids, nil
}

// blockGuildBot blocks or unblocks a bot, telling whether the id was one's.
func blockGuildBot(tx *Tx, id uint32, blocked bool) (bool, error) {
	if _, ok := guildBotByID(id, serverNow()); !ok {
		return false, nil
	}
	ids, err := guildBotBlocks(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return true, err
	}
	at := slices.Index(ids, id)
	switch {
	case blocked && at >= 0:
		return true, nil
	case blocked:
		players, err := tx.CountBlacklist(tx.ctx, tx.commanderID)
		if err != nil {
			return true, err
		}
		if int(players)+len(ids) >= maxBlacklist {
			return true, errLimitReached
		}
		ids = append(ids, id)
	case at < 0:
		return true, errRefused
	default:
		ids = slices.Delete(ids, at, at+1)
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return true, err
	}
	return true, tx.SetLocalSetting(tx.ctx, fmt.Sprintf(guildBotBlocksKey, tx.commanderID), raw)
}

// guildBotBlacklist are the bots a commander blocked, for its blacklist.
func guildBotBlacklist(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.PLAYER_INFO_P50, error) {
	if guildBotsConf == nil {
		return nil, nil
	}
	ids, err := guildBotBlocks(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	var list []*protobuf.PLAYER_INFO_P50
	for _, id := range ids {
		if bot, ok := guildBotByID(id, serverNow()); ok {
			list = append(list, &protobuf.PLAYER_INFO_P50{Id: proto.Uint32(id), Name: proto.String(bot.Name), Lv: proto.Uint32(bot.Level), Display: bot.display()})
		}
	}
	return list, nil
}

// guildBotPlayers are the bots among ids, for the island's white and black
// lists.
func guildBotPlayers(ids []uint32, now time.Time) []*protobuf.FRIEND_INFO {
	var list []*protobuf.FRIEND_INFO
	for _, id := range ids {
		bot, ok := guildBotByID(id, now)
		if !ok {
			continue
		}
		info := guildBotMemberInfo(&bot, now)
		list = append(list, &protobuf.FRIEND_INFO{
			Id: info.Id, Name: info.Name, Lv: info.Lv, Adv: info.Adv,
			Online: info.Online, PreOnlineTime: info.PreOnlineTime, Display: info.Display,
		})
	}
	return list
}

func init() {
	blockPlayerExt = blockGuildBot
	blacklistExt = guildBotBlacklist
	otherPlayersExt = guildBotPlayers
}
