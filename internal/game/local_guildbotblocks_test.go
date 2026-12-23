//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildWithBots is a new commander's guild with its bots in.
func guildWithBots(t *testing.T) (*Game, uint32, []guildBotData) {
	t.Helper()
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
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("Blocks"), Manifesto: proto.String(""),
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
	return game, c.ID, view.bots
}

// TestLocal_GuildBots_Blocked: a bot of the guild is blocked and unblocked as
// any player: it is on the blacklist at the next login too, blocking it twice
// changes nothing, taking off one that isn't there is refused, and the full
// list says so. Nobody's id is refused as before.
func TestLocal_GuildBots_Blocked(t *testing.T) {
	game, commander, bots := guildWithBots(t)
	block := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleBlockPlayer(client, &protobuf.CS_50109{Id: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_50110](t, client, 50110).GetResult()
	}
	unblock := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleUnblockPlayer(client, &protobuf.CS_50107{Id: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_50108](t, client, 50108).GetResult()
	}
	blacklist := func() map[uint32]string {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleBlacklist(client, &protobuf.CS_50016{Type: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		names := map[uint32]string{}
		for _, player := range firstOne[*protobuf.SC_50017](t, client, 50017).BlackList {
			names[player.GetId()] = player.GetName()
		}
		return names
	}
	bot, other := bots[0], bots[1]
	for range 2 {
		if got := block(bot.id()); got != 0 {
			t.Fatalf("blocking %s: result %d", bot.Name, got)
		}
	}
	if got := blacklist(); len(got) != 1 || got[bot.id()] != bot.Name {
		t.Fatalf("the blacklist: %v, want %s alone", got, bot.Name)
	}
	if unblock(other.id()) == 0 {
		t.Fatal("a bot that wasn't blocked was taken off the list")
	}
	if got := unblock(bot.id()); got != 0 {
		t.Fatalf("unblocking %s: result %d", bot.Name, got)
	}
	if got := blacklist(); len(got) != 0 {
		t.Fatalf("the blacklist after unblocking: %v", got)
	}
	nobody := uint32(guildBotBase + guildBotSpan - 1)
	if block(nobody) == 0 || unblock(nobody) == 0 {
		t.Fatal("nobody's id was blocked or unblocked")
	}

	blocked := 0
	for gen := uint32(0); gen < 2; gen++ {
		for slot := uint32(1); slot <= guildBotMaxSlot; slot++ {
			switch got := block(guildBotBase + gen*1000 + slot); {
			case blocked < maxBlacklist && got != 0:
				t.Fatalf("block %d: result %d", blocked+1, got)
			case blocked >= maxBlacklist && got != *result(errLimitReached):
				t.Fatalf("block %d of %d: result %d", blocked+1, maxBlacklist, got)
			}
			blocked++
		}
	}
	if got := len(blacklist()); got != maxBlacklist {
		t.Fatalf("%d on the full blacklist, want %d", got, maxBlacklist)
	}
}

// TestLocal_GuildBots_IslandLists: the island's white and black lists show the
// bots on them, one that left the guild included, so they can be taken off.
func TestLocal_GuildBots_IslandLists(t *testing.T) {
	game, commander, bots := guildWithBots(t)
	left := uint32(guildBotBase + 7*1000 + 5) // a fifth seat's eighth bot
	client := fakeClient(commander)
	ids := []uint32{commander, bots[0].id(), left, guildBotBase + guildBotSpan - 1}
	if err := game.handleBatchGetPlayers(client, &protobuf.CS_50018{UserIdList: ids}); err != nil {
		t.Fatal(err)
	}
	names := map[uint32]string{}
	for _, player := range firstOne[*protobuf.SC_50019](t, client, 50019).UserList {
		names[player.GetId()] = player.GetName()
	}
	if len(names) != 3 || names[bots[0].id()] != bots[0].Name || names[left] == "" {
		t.Fatalf("the players of %v: %v", ids, names)
	}
}
