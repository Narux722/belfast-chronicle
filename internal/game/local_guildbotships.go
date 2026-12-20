//go:build !core

package game

// The support ships of the bot members (guild_bots.json "census"): each bot
// the census seats in the commander's guild lends two ships for the guild's
// boss, as a member's assault fleet does: the flagship and the first ship of
// the vanguard of its first fleet, the same ships it has as an exercise
// rival. The game lists them beside the members' own, borrows them in its boss
// fleet, and an administrator can recommend them; which ones are recommended
// is all that is kept.

import (
	"context"
	"encoding/json"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildBotRecommendedKey is the settings value with the bots' ships the
// administrators recommend.
const guildBotRecommendedKey = "local_guild_bot_recommended"

// guildBotRecommended is guildBotRecommendedKey's value.
type guildBotRecommended struct {
	GuildID uint32               `json:"guild_id"`
	Ships   []guildBotRecommends `json:"ships"`
}

type guildBotRecommends struct {
	MemberID uint32 `json:"member_id"`
	ShipID   uint32 `json:"ship_id"`
}

// guildBotLent are the ships each bot member of the guild lends, by member:
// none without the census, or for a bot that took the place of a fired one.
func guildBotLent(guildID uint32) []*protobuf.TEAM_CHUNK {
	if guildBotsConf == nil || !guildBotsConf.Census {
		return nil
	}
	members := guildBotsIn(guildID)
	if len(members) == 0 {
		return nil
	}
	census := botCensus()
	if census == nil {
		return nil
	}
	seats := census.homeBots()
	var lent []*protobuf.TEAM_CHUNK
	for _, member := range members {
		bot := seats[member.Slot]
		if bot == nil || member.Gen != 0 {
			continue
		}
		vanguard, main := bot.fleets[0].shipsFor(censusRivalOffset + bot.n)
		lent = append(lent, &protobuf.TEAM_CHUNK{UserId: proto.Uint32(member.id()), Ships: []*protobuf.SHIPINFO{main[0], vanguard[0]}})
	}
	return lent
}

// guildBotSupportShip is a ship a bot member of the guild lends, nil for any
// other (guildSupportShip's hook).
func guildBotSupportShip(guildID, ownerID, shipID uint32) *protobuf.SHIPINFO {
	if !isGuildBotID(ownerID) {
		return nil
	}
	for _, chunk := range guildBotLent(guildID) {
		if chunk.GetUserId() != ownerID {
			continue
		}
		for _, ship := range chunk.Ships {
			if ship.GetId() == shipID {
				return ship
			}
		}
	}
	return nil
}

// readGuildBotRecommended is what is recommended of the guild's bots, nothing
// when the value is another guild's or can't be read.
func readGuildBotRecommended(ctx context.Context, queries *db.Queries, guildID uint32) (guildBotRecommended, error) {
	value := guildBotRecommended{GuildID: guildID}
	raw, err := queries.GetLocalSetting(ctx, guildBotRecommendedKey)
	if err != nil || len(raw) == 0 {
		return value, err
	}
	var kept guildBotRecommended
	if json.Unmarshal(raw, &kept) == nil && kept.GuildID == guildID {
		value.Ships = kept.Ships
	}
	return value, nil
}

// guildBotRecommendedShips are the recommended ships still lent
// (guildRecommendedShips' hook).
func guildBotRecommendedShips(ctx context.Context, queries *db.Queries, guildID uint32) ([]*protobuf.TEAM_CELL, error) {
	if guildBotsConf == nil || !guildBotsConf.Census {
		return nil, nil
	}
	value, err := readGuildBotRecommended(ctx, queries, guildID)
	if err != nil {
		return nil, err
	}
	var cells []*protobuf.TEAM_CELL
	for _, entry := range value.Ships {
		if guildBotSupportShip(guildID, entry.MemberID, entry.ShipID) != nil {
			cells = append(cells, &protobuf.TEAM_CELL{UserId: proto.Uint32(entry.MemberID), ShipId: proto.Uint32(entry.ShipID)})
		}
	}
	return cells, nil
}

// guildBotRecommend recommends a ship a bot member lends, or stops
// recommending it (handleGuildRecommendAssaultShip's hook), under the same
// limit as the members' own.
func guildBotRecommend(tx *Tx, guildID, ownerID, shipID uint32, recommend bool) (bool, error) {
	if !isGuildBotID(ownerID) || guildBotsConf == nil || !guildBotsConf.Census {
		return false, nil
	}
	if guildBotSupportShip(guildID, ownerID, shipID) == nil {
		return true, errRefused
	}
	value, err := readGuildBotRecommended(tx.ctx, tx.Queries, guildID)
	if err != nil {
		return true, err
	}
	entry := guildBotRecommends{MemberID: ownerID, ShipID: shipID}
	if slices.Contains(value.Ships, entry) == recommend {
		return true, nil
	}
	// the ones no longer lent are forgotten on the way
	value.Ships = slices.DeleteFunc(value.Ships, func(one guildBotRecommends) bool {
		return one == entry || guildBotSupportShip(guildID, one.MemberID, one.ShipID) == nil
	})
	if recommend {
		all, err := guildRecommendedShips(tx.ctx, tx.Queries, guildID)
		if err != nil {
			return true, err
		}
		if len(all) >= guildRecommendMax {
			return true, errRefused
		}
		value.Ships = append(value.Ships, entry)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return true, err
	}
	return true, tx.SetLocalSetting(tx.ctx, guildBotRecommendedKey, raw)
}

// The layer comes in through the engine's extension points.
func init() {
	guildAssaultFleetsExt = guildBotLent
	guildSupportShipExt = guildBotSupportShip
	guildRecommendedExt = guildBotRecommendedShips
	guildRecommendExt = guildBotRecommend
}
