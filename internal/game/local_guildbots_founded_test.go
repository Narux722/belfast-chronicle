//go:build !core

package game

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	queue "gopkg.in/eapache/queue.v1"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_GuildBots_FoundedGuild: a commander founds a guild with the game
// open. Its client builds the guild from the answer and never asks for it
// again, so the bots join in front of it: right after the answer it gets
// them all as new members (SC_60031), and what they do later too, without
// logging in again.
func TestLocal_GuildBots_FoundedGuild(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView, theSeen := guildBotsConf, guildBots.view.Load(), guildBots.seen.Load()
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView); guildBots.seen.Store(theSeen) })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := *old
	config.CommanderID = c.ID
	guildBotsConf = &config
	guildBots.view.Store(nil)
	guildBots.seen.Store(nil)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost) })
	client := fakeClient(c.ID)
	game.online.clients = map[uint32]*connection.Client{c.ID: client}

	if err := game.handleCreateGuild(client, &protobuf.CS_60001{
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("Founders"), Manifesto: proto.String(""),
	}); err != nil {
		t.Fatal(err)
	}
	sent := sentPackets(t, client)
	founded := false
	joined := map[uint32]bool{}
	for _, one := range sent {
		switch msg := one.Msg.(type) {
		case *protobuf.SC_60002:
			founded = msg.GetResult() == 0
		case *protobuf.SC_60031:
			if !founded {
				t.Fatal("members before the guild they join: the client has none yet")
			}
			for _, member := range msg.GetMemberList() {
				joined[member.GetId()] = true
			}
		}
	}
	bots := guildBotsIn(1)
	if view := guildBots.view.Load(); view != nil {
		bots = guildBotsIn(view.guildID)
	}
	if !founded || len(bots) == 0 || len(joined) != len(bots) {
		t.Fatalf("founded %v, %d bots in the guild, %d told to the client (sent %v)", founded, len(bots), len(joined), idsSent(t, client))
	}

	// a day later they donated: the same client hears of it
	before := len(sentPackets(t, client))
	if _, err := game.advanceGuildBots(context.Background(), serverNow().AddDate(0, 0, 1), client); err != nil {
		t.Fatal(err)
	}
	donated := false
	for _, one := range sentPackets(t, client)[before:] {
		donated = donated || one.ID == 62019
	}
	if !donated {
		t.Fatalf("the bots' day did not reach the client (sent %v)", idsSent(t, client)[before:])
	}
}

// reachableClient is a fakeClient other goroutines can reach: what they Run on
// it waits for takeQueued, as it would for the end of the request under way.
func reachableClient(t *testing.T, commanderID uint32) *connection.Client {
	t.Helper()
	client := fakeClient(commanderID)
	v := reflect.ValueOf(client).Elem()
	for name, value := range map[string]any{"packetQueue": queue.New(), "queueCond": sync.NewCond(&sync.Mutex{})} {
		field := v.FieldByName(name)
		if !field.IsValid() {
			t.Fatalf("connection.Client no longer has %s: update reachableClient", name)
		}
		reflect.NewAt(field.Type(), field.Addr().UnsafePointer()).Elem().Set(reflect.ValueOf(value))
	}
	return client
}

// takeQueued runs what waits in a reachableClient's queue.
func takeQueued(t *testing.T, client *connection.Client) {
	t.Helper()
	field := reflect.ValueOf(client).Elem().FieldByName("packetQueue")
	waiting := reflect.NewAt(field.Type(), field.Addr().UnsafePointer()).Elem().Interface().(*queue.Queue)
	for waiting.Length() > 0 {
		if err := waiting.Remove().(func(*connection.Client) error)(client); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLocal_GuildBots_FoundedDuringTick: a guild founded while the bots' ticks
// run, dissolved and founded again in the same session: every time the client
// hears of every bot, behind the answer that gives it its guild, whether
// the founding or a tick brought them.
func TestLocal_GuildBots_FoundedDuringTick(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView, theSeen := guildBotsConf, guildBots.view.Load(), guildBots.seen.Load()
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView); guildBots.seen.Store(theSeen) })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := *old
	config.CommanderID = c.ID
	guildBotsConf = &config
	guildBots.view.Store(nil)
	guildBots.seen.Store(nil)
	const rounds = 12
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost*rounds) })
	client := reachableClient(t, c.ID)
	game.online.clients = map[uint32]*connection.Client{c.ID: client}
	read := 0
	for round := range rounds {
		var ticks sync.WaitGroup
		stop := make(chan struct{})
		ticks.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					game.runGuildBots("tick", nil)
				}
			}
		})
		if err := game.handleCreateGuild(client, &protobuf.CS_60001{
			Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String(fmt.Sprintf("Founders %d", round)), Manifesto: proto.String(""),
		}); err != nil {
			t.Fatal(err)
		}
		close(stop)
		ticks.Wait()
		takeQueued(t, client)
		sent := sentPackets(t, client)
		var guild uint32
		told := map[uint32]int{}
		for _, one := range sent[read:] {
			switch msg := one.Msg.(type) {
			case *protobuf.SC_60002:
				if msg.GetResult() != 0 {
					t.Fatalf("round %d: not founded, result %d", round, msg.GetResult())
				}
				guild = msg.GetId()
			case *protobuf.SC_60031:
				if guild == 0 {
					t.Fatalf("round %d: members before the guild they join", round)
				}
				for _, member := range msg.GetMemberList() {
					told[member.GetId()]++
				}
			}
		}
		bots := guildBotsIn(guild)
		if len(bots) == 0 || len(told) != len(bots) {
			t.Fatalf("round %d: %d bots in guild %d, %d told to the client", round, len(bots), guild, len(told))
		}
		if err := game.handleDissolveGuild(client, &protobuf.CS_60010{Id: proto.Uint32(guild)}); err != nil {
			t.Fatal(err)
		}
		if round%2 == 1 { // with and without a tick between the two guilds
			game.runGuildBots("tick", nil)
		}
		takeQueued(t, client)
		read = len(sentPackets(t, client))
	}
}

// TestLocal_GuildBots_FiredIsNotCounted: as with a commander, the client takes a
// bot it fires out on the answer and only counts its members again on
// SC_60031, which has to come behind it with the log's line.
func TestLocal_GuildBots_FiredIsNotCounted(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView, theSeen := guildBotsConf, guildBots.view.Load(), guildBots.seen.Load()
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView); guildBots.seen.Store(theSeen) })
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := *old
	config.CommanderID = c.ID
	guildBotsConf = &config
	guildBots.view.Store(nil)
	guildBots.seen.Store(nil)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost) })
	client := fakeClient(c.ID)
	game.online.clients = map[uint32]*connection.Client{c.ID: client}
	if err := game.handleCreateGuild(client, &protobuf.CS_60001{
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("Founders"), Manifesto: proto.String(""),
	}); err != nil {
		t.Fatal(err)
	}
	view := guildBots.view.Load()
	if view == nil || len(guildBotsIn(view.guildID)) == 0 {
		t.Fatal("no bots in the guild")
	}
	members := map[uint32]bool{c.ID: true}
	for _, bot := range guildBotsIn(view.guildID) {
		members[bot.id()] = true
	}
	fired := guildBotsIn(view.guildID)[0].id()
	client = fakeClient(c.ID)
	game.online.clients[c.ID] = client
	if err := game.handleFireGuildMember(client, &protobuf.CS_60014{PlayerId: proto.Uint32(fired)}); err != nil {
		t.Fatal(err)
	}
	want, count := len(members)-1, len(members)
	for _, sent := range sentPackets(t, client) {
		switch msg := sent.Msg.(type) {
		case *protobuf.SC_60015:
			if msg.GetResult() != 0 {
				t.Fatalf("not fired: result %d", msg.GetResult())
			}
			delete(members, fired)
		case *protobuf.SC_60031:
			if len(msg.GetMemberList()) != 0 || len(msg.GetLogList()) != 1 || msg.GetLogList()[0].GetUserId() != fired {
				t.Fatalf("SC_60031 %v, want the line of %d alone", msg, fired)
			}
			count = len(members)
		}
	}
	if count != want {
		t.Fatalf("the client counts %d members, the guild has %d (sent %v)", count, want, idsSent(t, client))
	}
}
