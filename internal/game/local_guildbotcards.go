//go:build !core

package game

// The guild's bots in the island's friend list and as friends (local).
//
// The island's Friends page lists the members of the commander's guild from
// what the client already has of them, bots included, and each opens its card,
// can be visited, liked, rated and asked to be friends. A bot is not a
// commander, so all of it was refused with "Invalid Input". Each one gets what
// the game already has for another player:
//   - its card is a new island's, with the bot's name; a like (once a day) and
//     a rating (once a week) are kept and shown as on any other's. They are
//     stored in the commander's own island, under guildBotCardsKey;
//   - its island is closed to visits (result 20, "The island does not permit
//     visitors.");
//   - a friend request is sent and waits: a bot never answers one, as the
//     guilds of bots don't answer an application.

import (
	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// guildBotCardsKey is where the commander's own island keeps what it did on
// the bots' cards.
const guildBotCardsKey = "guild_bot_cards"

// guildBotCards are the bots' cards the commander liked or rated, by bot id.
func guildBotCards(own *islandState) (map[uint32]*islandSocial, error) {
	cards := map[uint32]*islandSocial{}
	_, err := own.getExtra(guildBotCardsKey, &cards)
	return cards, err
}

// guildBotIsland is the island a bot of the commander's guild shows: a new
// one with its name, closed to visits.
func guildBotIsland(tx *Tx, id uint32) (*islandState, error) {
	bot, ok := guildBotLookup(id)
	if !ok {
		return nil, nil
	}
	own, err := tx.island()
	if err != nil {
		return nil, err
	}
	cards, err := guildBotCards(own)
	if err != nil {
		return nil, err
	}
	state := newIsland(id, uint32(serverNow().Unix()))
	state.public().Name = proto.String(islandDefaultName(bot.commander().Name))
	state.public().FlagList = nil
	if card := cards[id]; card != nil {
		if err := state.setSocial(card); err != nil {
			return nil, err
		}
	}
	return state, nil
}

// saveGuildBotIsland keeps what the commander did on a bot's card.
func saveGuildBotIsland(tx *Tx, state *islandState) (bool, error) {
	if !isGuildBotID(state.commanderID) {
		return false, nil
	}
	own, err := tx.island()
	if err != nil {
		return true, err
	}
	cards, err := guildBotCards(own)
	if err != nil {
		return true, err
	}
	if cards[state.commanderID], err = state.social(); err != nil {
		return true, err
	}
	return true, own.setExtra(guildBotCardsKey, cards)
}

// guildBotFriendRequest answers a friend request to a bot of the commander's
// guild: sent, and never answered.
func (game *Game) guildBotFriendRequest(client *connection.Client, req *protobuf.CS_50003) (bool, error) {
	if _, ok := guildBotLookup(req.GetId()); !ok {
		return false, nil
	}
	return true, client.Send(&protobuf.SC_50004{Result: result(nil)})
}

func init() {
	otherIslandExt = guildBotIsland
	saveOtherIslandExt = saveGuildBotIsland
	friendRequestExt = (*Game).guildBotFriendRequest
}
