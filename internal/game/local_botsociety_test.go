//go:build !core

package game

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// seatedGuildBots puts three bot members in the commander's guild, at the
// census's first three seats, and takes them out at the end of the test.
func seatedGuildBots(t *testing.T, census *census) []guildBotData {
	t.Helper()
	seats := census.homeBots()
	var members []guildBotData
	for seat := uint32(1); seat <= 3; seat++ {
		bot := seats[seat]
		if bot == nil {
			t.Fatalf("the census seats nobody at %d", seat)
		}
		members = append(members, guildBotData{Slot: seat, Name: bot.name, Level: bot.level, Duty: guildDutyOrdinary, JoinTime: 1})
	}
	conf, view := guildBotsConf, guildBots.view.Load()
	config := defaultGuildBotsConfig()
	guildBotsConf = &config
	guildBots.view.Store(&guildBotsView{guildID: 100001, bots: members})
	t.Cleanup(func() {
		guildBotsConf = conf
		guildBots.view.Store(view)
	})
	return members
}

// withCensusBosses turns on the bosses of bots with the census.
func withCensusBosses(t *testing.T, world, guild int) {
	t.Helper()
	old := worldBossPlus
	t.Cleanup(func() { worldBossPlus = old })
	worldBossPlus.Enabled, worldBossPlus.Census = true, true
	worldBossPlus.BotBosses = worldBossBotBossesConfig{Enabled: true, Count: world, GuildCount: guild, RefreshMinutes: 30, LevelMin: 8, LevelMax: 15, HPPercentMin: 40, HPPercentMax: 100}
	worldBossPlus.BotSupport = worldBossBotSupportConfig{Enabled: true, MinBots: 2, MaxBots: 2, DamagePercentMin: 5, DamagePercentMax: 5}
}

// TestLocal_GuildBots_NamedByTheCensus: with census on, each slot of the
// guild takes the name, level and flagship of the bot the census seats
// there, and a slot the file names keeps its own.
func TestLocal_GuildBots_NamedByTheCensus(t *testing.T) {
	census := shippedCensus(t)
	seats := census.homeBots()
	config := defaultGuildBotsConfig()
	config.Census, config.Count = true, guildBotMaxSlot
	config.Bots = []guildBotEntry{{Name: "Kept"}}
	config.check()
	if config.Bots[0].Name != "Kept" {
		t.Errorf("the slot the file names became %q", config.Bots[0].Name)
	}
	state := &guildBotsState{}
	for seat, bot := range seats {
		if seat == 1 {
			continue
		}
		member := config.newGuildBot(state, seat, 0, guildDutyOrdinary, time.Unix(1_800_000_000, 0))
		if member.Name != bot.name || member.Level != min(bot.level, max(commanderMaxLevel, 1)) || member.Icon == 0 {
			t.Fatalf("seat %d is %q Lv.%d icon %d, the census has %q Lv.%d", seat, member.Name, member.Level, member.Icon, bot.name, bot.level)
		}
		state.Bots = append(state.Bots, member)
	}
	if len(seats) < 50 {
		t.Errorf("the census seats %d bots in the home guild", len(seats))
	}
}

// TestLocal_BossesOfBots_OfTheGuildAndTheWorld: with the census, guild_count
// of the bosses are of bot members of the commander's guild, owned under
// their member ids (the game files them as the guild's), the rest of the
// world's bots; without guild bots, all are the world's.
func TestLocal_BossesOfBots_OfTheGuildAndTheWorld(t *testing.T) {
	census := shippedCensus(t)
	now := serverNow()
	if currentWorldBoss(now) == 0 {
		t.Skip("no META Showdown season")
	}
	withCensusBosses(t, 3, 2)

	alone := &botBossState{}
	alone.refresh(now)
	for _, boss := range alone.Bosses {
		if boss.kind() != worldBossTypeWorld || boss.info().GetOwner() != boss.ID {
			t.Errorf("without guild bots, boss %d is of kind %d, owner %d", boss.ID, boss.kind(), boss.info().GetOwner())
		}
	}
	if len(alone.Bosses) != 3 {
		t.Fatalf("without guild bots there are %d bosses, not the world's 3", len(alone.Bosses))
	}

	members := seatedGuildBots(t, census)
	ids := map[uint32]string{}
	for i := range members {
		ids[members[i].id()] = members[i].Name
	}
	state := &botBossState{}
	state.refresh(now)
	guild, world := 0, 0
	for _, boss := range state.Bosses {
		info, owner := boss.info(), boss.owner()
		switch boss.kind() {
		case worldBossTypeGuild:
			guild++
			if ids[boss.OwnerID] != boss.Owner || info.GetOwner() != boss.OwnerID || owner.GetId() != boss.OwnerID || boss.Ranks[0].ID != boss.OwnerID {
				t.Errorf("guild boss %d: owner %q %d, info owner %d, card id %d, first rank %d", boss.ID, boss.Owner, boss.OwnerID, info.GetOwner(), owner.GetId(), boss.Ranks[0].ID)
			}
			if !isBotBoss(info.GetId()) {
				t.Errorf("guild boss id %d is not a bot boss's", info.GetId())
			}
			if len(worldBossBotFormation(boss.Ranks[0])) == 0 {
				t.Errorf("guild boss %d: its owner has no fleet to show", boss.ID)
			}
		case worldBossTypeWorld:
			world++
			if info.GetOwner() != boss.ID || ids[info.GetOwner()] != "" {
				t.Errorf("world boss %d is owned by %d", boss.ID, info.GetOwner())
			}
		}
	}
	if guild != 2 || world != 3 {
		t.Fatalf("%d guild bosses and %d world bosses, not 2 and 3", guild, world)
	}
}

// TestLocal_BossSupport_ByWhoIsAsked: with the census, asking the guild for
// support brings bot members of the guild, asking the world brings the
// world's bots, and asking friends brings nobody.
func TestLocal_BossSupport_ByWhoIsAsked(t *testing.T) {
	census := shippedCensus(t)
	now := serverNow()
	season := currentWorldBoss(now)
	if season == 0 {
		t.Skip("no META Showdown season")
	}
	withCensusBosses(t, 3, 2)
	members := seatedGuildBots(t, census)
	store := newBase(t)
	ctx := context.Background()
	ask := func(commander uint32, set func(*worldBoss, int64)) (ranks []worldBossBotRank, lost uint32) {
		t.Helper()
		hp := worldBossLevel(season, 5).HP
		boss := &worldBoss{db.WorldBoss{CommanderID: commander, BossTemplateID: season, SelfBossTemplateID: season, BossLv: 5, BossHp: hp}}
		set(boss, now.Unix()+10)
		var err error
		if ranks, err = applyWorldBossBotSupport(ctx, store.Queries, boss); err != nil {
			t.Fatal(err)
		}
		return ranks, hp - boss.BossHp
	}
	guild, lost := ask(1, func(boss *worldBoss, until int64) { boss.WorldSupport, boss.GuildSupport = until-100, until })
	if len(guild) != 2 || lost == 0 {
		t.Fatalf("asking the guild: %d helpers, %d damage", len(guild), lost)
	}
	for _, rank := range guild {
		if !isGuildBotID(rank.ID) {
			t.Errorf("a helper of the guild's support has id %d, no guild member's", rank.ID)
		}
	}
	world, lost := ask(2, func(boss *worldBoss, until int64) { boss.GuildSupport, boss.WorldSupport = until-100, until })
	if len(world) != 2 || lost == 0 {
		t.Fatalf("asking the world: %d helpers, %d damage", len(world), lost)
	}
	for _, rank := range world {
		if isGuildBotID(rank.ID) || len(worldBossBotFormation(rank)) == 0 {
			t.Errorf("a helper of the world's support has id %d (a guild member's?) or no fleet", rank.ID)
		}
	}
	friends, lost := ask(3, func(boss *worldBoss, until int64) { boss.FriendSupport = until })
	if len(friends) != 0 || lost != 0 {
		t.Fatalf("asking friends: %d helpers, %d damage", len(friends), lost)
	}
	_ = members
}

// TestLocal_BotGuilds_OnTheJoinPage: with bot_guilds.json on, the census's
// guilds are on the join page's list (never the home guild, never more than
// the list holds) with room for a member, and its search finds them by id
// and by name; an application to one is taken, and refused to a commander
// with a message that is too long.
func TestLocal_BotGuilds_OnTheJoinPage(t *testing.T) {
	census := shippedCensus(t)
	if err := withConfig(t, botGuildsFile, text(`{"enabled": true}`), loadBotGuilds); err != nil {
		t.Fatal(err)
	}
	if len(botGuilds) < 5 {
		t.Fatalf("%d guilds of the census listed", len(botGuilds))
	}
	list := localGuildList(nil, guildListCount)
	if len(list) != len(botGuilds) {
		t.Fatalf("the list has %d guilds of %d", len(list), len(botGuilds))
	}
	for _, guild := range list {
		base := guild.GetBase()
		capacity := guildLevelAt(base.GetLevel()).MemberNum + guild.GetTechSeat()
		if base.GetId() == botGuildBase+census.home || base.GetName() == "" || base.GetMemberCount() == 0 || base.GetMemberCount() >= capacity {
			t.Errorf("guild %d %q: %d members of %d", base.GetId(), base.GetName(), base.GetMemberCount(), capacity)
		}
		if guild.GetLeader().GetName() == "" || guild.GetLeader().GetDisplay().GetIcon() == 0 {
			t.Errorf("guild %q has no leader to show", base.GetName())
		}
	}
	if got := localGuildList(nil, 3); len(got) != 3 {
		t.Errorf("with room for 3, %d guilds were added", len(got))
	}
	first := botGuilds[0]
	if found := localGuildSearch(first.id, ""); len(found) != 1 || found[0].GetBase().GetName() != first.config.Name {
		t.Errorf("the search by id %d finds %d guilds", first.id, len(found))
	}
	word := strings.ToUpper(strings.Fields(first.config.Name)[0])
	if found := localGuildSearch(0, word); len(found) == 0 {
		t.Errorf("the search by name %q finds nothing", word)
	}
	if found := localGuildSearch(0, "no guild is called this"); len(found) != 0 {
		t.Errorf("a search for nothing finds %d guilds", len(found))
	}

	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	apply := func(id uint32, content string) (bool, uint32) {
		t.Helper()
		client := fakeClient(commander.ID)
		handled, err := localGuildApply(game, client, &protobuf.CS_60005{Id: proto.Uint32(id), Content: proto.String(content)})
		if err != nil {
			t.Fatal(err)
		}
		if !handled {
			return false, 0
		}
		reply, ok := find[*protobuf.SC_60006](sentPackets(t, client), 60006)
		if !ok {
			t.Fatal("no SC_60006")
		}
		return true, reply.GetResult()
	}
	if handled, result := apply(first.id, "hello"); !handled || result != 0 {
		t.Errorf("an application to a guild of bots: handled %v, result %d", handled, result)
	}
	if handled, result := apply(first.id, strings.Repeat("x", guildTextLength+1)); !handled || result == 0 {
		t.Errorf("an application with a message too long: handled %v, result %d", handled, result)
	}
	if err := game.DB.SetGuildWaitTime(context.Background(), db.SetGuildWaitTimeParams{CommanderID: commander.ID, Until: uint32(time.Now().Unix()) + 60}); err != nil {
		t.Fatal(err)
	}
	if handled, result := apply(first.id, "hello"); !handled || result != errGuildJoinCooldown.(refusal).code {
		t.Errorf("an application the day after leaving a guild: handled %v, result %d", handled, result)
	}
	if handled, _ := apply(100001, "hello"); handled {
		t.Error("an application to a guild of the database was answered here")
	}
}

// TestLocal_GuildBots_LendShips: each bot member the census seats lends two
// ships for the guild's boss, its own as an exercise rival; the game can
// borrow them, only from its own guild, and an administrator can recommend up
// to the limit, which stays.
func TestLocal_GuildBots_LendShips(t *testing.T) {
	census := shippedCensus(t)
	members := seatedGuildBots(t, census)
	const guild = 100001
	if lent := guildAssaultFleetsExt(guild); len(lent) != 0 {
		t.Fatalf("without the census %d bots lend ships", len(lent))
	}
	guildBotsConf.Census = true
	lent := guildAssaultFleetsExt(guild)
	if len(lent) != len(members) {
		t.Fatalf("%d of %d bot members lend ships", len(lent), len(members))
	}
	game, ids := newGame(t), map[uint32]bool{}
	ctx := context.Background()
	for i, chunk := range lent {
		if chunk.GetUserId() != members[i].id() || len(chunk.Ships) != guildAssaultPositions {
			t.Fatalf("member %d lends %d ships as %d", members[i].id(), len(chunk.Ships), chunk.GetUserId())
		}
		for _, ship := range chunk.Ships {
			if ids[ship.GetId()] || ship.GetLevel() == 0 {
				t.Errorf("ship %d of %q: repeated id or no level", ship.GetId(), members[i].Name)
			}
			ids[ship.GetId()] = true
			if info, ok, err := game.guildSupportShip(ctx, game.DB.Queries, guild, chunk.GetUserId(), ship.GetId()); err != nil || !ok || info.GetTemplateId() != ship.GetTemplateId() {
				t.Errorf("ship %d can't be borrowed: %v %v", ship.GetId(), ok, err)
			}
			if _, ok, _ := game.guildSupportShip(ctx, game.DB.Queries, guild+1, chunk.GetUserId(), ship.GetId()); ok {
				t.Errorf("ship %d is lent to another guild", ship.GetId())
			}
		}
	}
	if _, ok, _ := game.guildSupportShip(ctx, game.DB.Queries, guild, members[0].id(), lent[1].Ships[0].GetId()); ok {
		t.Error("a bot lends another's ship")
	}

	com := newTestCommander(t, game.DB, time.Now())
	recommend := func(owner, ship uint32, on bool) error {
		return game.tx(ctx, fakeClient(com.ID), func(tx *Tx) error {
			handled, err := guildRecommendExt(tx, guild, owner, ship, on)
			if !handled {
				t.Errorf("ship %d of %d isn't one of a bot", ship, owner)
			}
			return err
		})
	}
	listed := func() int {
		cells, err := guildRecommendedShips(ctx, game.DB.Queries, guild)
		if err != nil {
			t.Fatal(err)
		}
		return len(cells)
	}
	first := lent[0].Ships[0].GetId()
	for range 2 { // the second time changes nothing
		if err := recommend(members[0].id(), first, true); err != nil {
			t.Fatal(err)
		}
	}
	if n := listed(); n != 1 {
		t.Errorf("%d ships recommended, not 1", n)
	}
	if err := recommend(members[0].id(), first+9, true); !refused(err) {
		t.Errorf("a ship nobody lends was recommended: %v", err)
	}
	if err := recommend(members[0].id(), first, false); err != nil || listed() != 0 {
		t.Errorf("the recommendation stays: %d, %v", listed(), err)
	}
}

// TestLocal_GuildBots_LentShipsFitOneMessage: the ships of a whole guild of
// bots go in one message to the game, which has a size limit.
func TestLocal_GuildBots_LentShipsFitOneMessage(t *testing.T) {
	census := shippedCensus(t)
	reply := &protobuf.SC_61012{Result: proto.Uint32(0)}
	for _, bot := range census.homeBots() {
		vanguard, main := bot.fleets[0].shipsFor(censusRivalOffset + bot.n)
		reply.Ships = append(reply.Ships, &protobuf.TEAM_CHUNK{UserId: proto.Uint32(bot.n), Ships: []*protobuf.SHIPINFO{main[0], vanguard[0]}})
	}
	if size := proto.Size(reply); len(reply.Ships) < 50 || size > 60_000 {
		t.Errorf("%d bots lend ships in %d bytes", len(reply.Ships), size)
	} else {
		t.Logf("%d bots, %d bytes", len(reply.Ships), size)
	}
}
