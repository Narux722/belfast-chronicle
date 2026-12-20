//go:build !core

package game

// The census's guilds on the join page (server content bot_guilds.json): a
// server with one commander has one guild at most, its own, and the page to
// join one is empty. With this on, the guilds of the census
// (bot_census.json) are listed there and found by the page's search, each
// with its members counted, its level and its leader, the strongest of its
// bots.
//
// They are static: nothing happens inside them, and an application to one is
// taken and never answered, as with a leader who doesn't log in. The home
// guild of the census is not one of them: it is the commander's own, whose
// members the guild bots are.
//
//	{"enabled": true}

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	botGuildsFile = "bot_guilds.json"
	// botGuildBase plus a census guild's id is its guild id, far above the
	// ones the guilds table gives
	botGuildBase = 9_000_000
)

type botGuildsConfig struct {
	Comment json.RawMessage `json:"_comment"`
	Enabled bool            `json:"enabled"`
}

// botGuild is a census guild as the join page shows it.
type botGuild struct {
	id     uint32
	config censusGuildConfig
	level  uint32
	count  uint32
	seats  uint32 // the seats its technologies add, for its members to fit
	leader *censusBot
}

// botGuilds are the census's guilds listed on the join page, nil when off.
var botGuilds []botGuild

// loadBotGuilds reads server/bot_guilds.json, after the guild tables. A
// missing file, "enabled": false or an error leaves the guilds off (logged).
func loadBotGuilds() error {
	botGuilds = nil
	raw, err := gamedata.ServerFile(botGuildsFile)
	if err != nil || raw == nil {
		return err
	}
	var config botGuildsConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("%w (a typo?)", err)
	}
	if !config.Enabled {
		return nil
	}
	census := botCensus()
	if census == nil {
		return fmt.Errorf("no usable %s", botCensusFile)
	}
	members := map[uint32][]*censusBot{}
	for _, bot := range census.bots {
		if bot.guild != 0 && bot.guild != census.home {
			members[bot.guild] = append(members[bot.guild], bot)
		}
	}
	for _, entry := range census.guilds {
		roster := members[entry.ID]
		name := strings.TrimSpace(entry.Name)
		if entry.Home || len(roster) == 0 || name == "" {
			continue
		}
		guild := botGuild{id: botGuildBase + entry.ID, config: entry, count: uint32(len(roster))}
		guild.config.Name = name
		guild.level = min(max(entry.Level, 1), uint32(len(guildLevels)))
		guild.leader = slices.MaxFunc(roster, func(a, b *censusBot) int { return cmp.Compare(a.power, b.power) })
		// a guild listed has room: the seats its level lacks are its
		// technologies'
		if capacity := guildLevelAt(guild.level).MemberNum; guild.count >= capacity {
			guild.seats = guild.count + 1 - capacity
		}
		botGuilds = append(botGuilds, guild)
	}
	logger.WithFields("BotGuilds").Info(fmt.Sprintf("on: %d guilds of the census on the join page", len(botGuilds)))
	return nil
}

// isBotGuild tells whether a guild id is one of the census's guilds.
func isBotGuild(id uint32) bool {
	return slices.ContainsFunc(botGuilds, func(guild botGuild) bool { return guild.id == id })
}

// info is the guild as the join page reads it (Guild.New of a
// GUILD_SIMPLE_INFO).
func (guild botGuild) info() *protobuf.GUILD_SIMPLE_INFO {
	leader := guild.leader
	return &protobuf.GUILD_SIMPLE_INFO{
		Base: &protobuf.GUILD_BASE_INFO{
			Id:              proto.Uint32(guild.id),
			Policy:          proto.Uint32(max(guild.config.Policy, 1)),
			Faction:         proto.Uint32(max(guild.config.Faction, 1)),
			Name:            proto.String(guild.config.Name),
			Level:           proto.Uint32(guild.level),
			Announce:        proto.String(""),
			Manifesto:       proto.String(guild.config.Manifesto),
			Exp:             proto.Uint32(0),
			MemberCount:     proto.Uint32(guild.count),
			ChangeFactionCd: proto.Uint32(0),
			KickLeaderCd:    proto.Uint32(0),
		},
		Leader: &protobuf.PLAYER_INFO_P60{
			Id: proto.Uint32(censusRivalID(leader.n)), Name: proto.String(leader.name), Lv: proto.Uint32(leader.level),
			Display: leader.fleets[0].display(),
		},
		TechSeat: proto.Uint32(guild.seats),
	}
}

// localGuildList adds the census's guilds to the join page's list, in any
// order, as many as it has room for (handleGuildList's hook).
func localGuildList(list []*protobuf.GUILD_SIMPLE_INFO, room int) []*protobuf.GUILD_SIMPLE_INFO {
	for _, i := range rand.Perm(len(botGuilds)) {
		if room <= 0 {
			break
		}
		list = append(list, botGuilds[i].info())
		room--
	}
	return list
}

// localGuildSearch are the census's guilds a search finds (handleSearchGuild's
// hook): the one with that id, or those whose name holds the keyword.
func localGuildSearch(id uint32, keyword string) []*protobuf.GUILD_SIMPLE_INFO {
	var found []*protobuf.GUILD_SIMPLE_INFO
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	for _, guild := range botGuilds {
		if id != 0 && guild.id == id || id == 0 && keyword != "" && strings.Contains(strings.ToLower(guild.config.Name), keyword) {
			found = append(found, guild.info())
		}
	}
	return found
}

// localGuildApply answers an application to one of the census's guilds
// (handleGuildApply's hook; handled false for any other guild): it is taken,
// as an application to any guild is, and nobody ever answers it. A commander
// already in a guild, with a message that is not text of the allowed length or
// within a day of leaving another guild is refused as by any guild.
func localGuildApply(game *Game, client *connection.Client, req *protobuf.CS_60005) (bool, error) {
	if !isBotGuild(req.GetId()) {
		return false, nil
	}
	content := req.GetContent()
	_, inGuild, err := guildMembership(context.Background(), game.DB.Queries, client.CommanderID)
	if err != nil {
		return true, err
	}
	if inGuild || !utf8.ValidString(content) || utf8.RuneCountInString(content) > guildTextLength {
		return true, client.Send(&protobuf.SC_60006{Result: result(errRefused)})
	}
	wait, err := guildWaitTime(context.Background(), game.DB.Queries, client.CommanderID)
	if err != nil {
		return true, err
	}
	if uint32(time.Now().Unix()) < wait {
		return true, client.Send(&protobuf.SC_60006{Result: result(errGuildJoinCooldown)})
	}
	logger.WithFields("BotGuilds", logger.FieldValue("guild", req.GetId()), logger.FieldValue("commander", client.CommanderID)).Info("application taken: a guild of bots answers none")
	return true, client.Send(&protobuf.SC_60006{Result: result(nil)})
}

// The layer comes in through the engine's extension points.
func init() {
	guildListExt = localGuildList
	guildSearchExt = localGuildSearch
	guildApplyExt = localGuildApply
}
