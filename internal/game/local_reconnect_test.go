//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Reconnect_BotsGoOn: a game that reconnects doesn't ask for its
// guild nor for its exercise season again. What the guild's bots do and the
// standings of the exercise's keep coming on the new connection, from where
// the old one left them.
func TestLocal_Reconnect_BotsGoOn(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView, theSeen := guildBotsConf, guildBots.view.Load(), guildBots.seen.Load()
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView); guildBots.seen.Store(theSeen) })
	game := newGame(t)
	ctx, now := context.Background(), time.Now()
	c := newTestCommander(t, game.DB, now)
	config := *old
	config.CommanderID = c.ID
	guildBotsConf = &config
	guildBots.view.Store(nil)
	guildBots.seen.Store(nil)
	if err := game.DB.InTx(ctx, func(q *db.Queries) error {
		id, err := q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())})
		if err != nil {
			return err
		}
		return q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: id, Duty: guildDutyCommander, JoinTime: uint32(now.Unix())})
	}); err != nil {
		t.Fatal(err)
	}
	// a client of the tests has no queue for a timer to reach
	t.Cleanup(func() {
		exerciseWatches.Range(func(client, watch any) bool {
			if client.(*connection.Client).CommanderID == c.ID {
				watch.(*exerciseWatch).timer.Stop()
				exerciseWatches.Delete(client)
			}
			return true
		})
	})
	client, _ := entered(t, game, c.ID, 0)
	if err := game.handleGuildInfo(client, &protobuf.CS_60037{}); err != nil {
		t.Fatal(err)
	}
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{}); err != nil {
		t.Fatal(err)
	}
	game.disconnect(client, c.ID)

	client, sent := entered(t, game, c.ID, 1)
	if exerciseLadder.Load() != nil {
		if _, watched := exerciseWatches.Load(client); !watched {
			t.Error("the standings of the exercises stopped with the old connection")
		}
	}
	// a day later they donated: the game hears of it
	if _, err := game.advanceGuildBots(ctx, serverNow().AddDate(0, 0, 1), client); err != nil {
		t.Fatal(err)
	}
	if ids := sentIDs(sentPackets(t, client)[len(sent):]); !slices.Contains(ids, 62019) {
		t.Fatalf("the bots' day tells the game %v", ids)
	}
}
