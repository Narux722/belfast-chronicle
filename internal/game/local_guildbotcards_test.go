//go:build !core

package game

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_GuildBots_IslandCard: a bot of the guild in the island's friend
// list answers what the game has for another player: a card with its name,
// one like a day and one rating a week, which the card shows afterwards; its
// island doesn't permit visitors; a friend request is sent. An id that is
// nobody's is refused as before.
func TestLocal_GuildBots_IslandCard(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView := guildBotsConf, guildBots.view.Load()
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView) })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := *old
	config.CommanderID = c.ID
	guildBotsConf = &config
	guildBots.view.Store(nil)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost) })
	if err := game.handleCreateGuild(fakeClient(c.ID), &protobuf.CS_60001{
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("Cards"), Manifesto: proto.String(""),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := game.advanceGuildBots(context.Background(), serverNow(), nil); err != nil {
		t.Fatal(err)
	}
	view := guildBots.view.Load()
	if view == nil || len(view.bots) < 2 {
		t.Fatal("no bots in the guild")
	}
	bot, other := view.bots[0], view.bots[1]

	card := func(id uint32) *protobuf.SC_21327 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleIslandCard(client, &protobuf.CS_21326{UserId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21327](t, client, 21327)
	}
	like := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleIslandCardLike(client, &protobuf.CS_21334{UserId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21335](t, client, 21335).GetResult()
	}
	rate := func(id, label uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleIslandCardLabel(client, &protobuf.CS_21336{UserId: proto.Uint32(id), LabelId: proto.Uint32(label)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21337](t, client, 21337).GetResult()
	}
	name := bot.commander().Name
	if got := card(bot.id()); !strings.HasPrefix(got.GetName(), name) || got.GetGoodNum() != 0 || got.GetGoodFlag() != 0 || len(got.GetLabelList()) != 0 {
		t.Fatalf("the card of %s: %v", name, got)
	}
	label := sortedKeys(islandSocialConfig.labelIDs)[0]
	if got := like(bot.id()); got != 0 {
		t.Fatalf("a like: result %d", got)
	}
	if got := like(bot.id()); got == 0 {
		t.Fatal("two likes in a day")
	}
	if got := rate(bot.id(), label); got != 0 {
		t.Fatalf("a rating: result %d", got)
	}
	if got := rate(bot.id(), label); got == 0 {
		t.Fatal("two ratings in a week")
	}
	got := card(bot.id())
	if got.GetGoodNum() != 1 || got.GetGoodFlag() != 1 || got.GetLabelFlag() != 1 || len(got.GetLabelList()) != 1 || got.GetLabelList()[0].GetId() != label || got.GetLabelList()[0].GetNum() != 1 {
		t.Fatalf("the card after a like and a rating: %v", got)
	}
	if got := card(other.id()); got.GetGoodNum() != 0 || got.GetGoodFlag() != 0 {
		t.Fatalf("another bot's card: %v", got)
	}

	client := fakeClient(c.ID)
	if err := game.handleIslandEnter(client, &protobuf.CS_21202{IslandId: proto.Uint32(bot.id()), Code: proto.String("0")}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_21203](t, client, 21203).GetResult(); got != islandVisitClosed {
		t.Fatalf("a visit: result %d, want %d", got, islandVisitClosed)
	}
	request := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleSendFriendRequest(client, &protobuf.CS_50003{Id: proto.Uint32(id), Content: proto.String("")}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_50004](t, client, 50004).GetResult()
	}
	if got := request(bot.id()); got != 0 {
		t.Fatalf("a friend request: result %d", got)
	}
	nobody := uint32(guildBotBase + guildBotSpan - 1)
	if like(nobody) == 0 || request(nobody) == 0 {
		t.Fatal("a like or a friend request to nobody went through")
	}
}
