//go:build !core

package game

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestLocal_GuildBots_Operation: at night (03:00 server time, before
// active_from_hour) no bot is online and, without operation_anytime, none
// joins the operation or fights the boss; with operation_anytime they all
// join on the first tick and fight, without taking the boss below
// boss_leave_hp_percent. In both cases no bot starts a mission (with
// operation_anytime it never starts one).
func TestLocal_GuildBots_Operation(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	for _, anytime := range []bool{false, true} {
		t.Run(fmt.Sprint("anytime=", anytime), func(t *testing.T) {
			old, theView := guildBotsConf, guildBots.view.Load()
			t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView) })
			game := newGame(t)
			ctx := context.Background()
			start := startOfDay(date(2026, 12, 1, 12, 0)).Add(13 * time.Hour)
			c := newTestCommander(t, game.DB, start)
			config := *old
			config.CommanderID, config.OperationAnytime = c.ID, anytime
			guildBotsConf = &config
			var guildID uint32
			err := game.DB.InTx(ctx, func(q *db.Queries) error {
				var err error
				if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(start.Unix())}); err != nil {
					return err
				}
				return q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: guildID, Duty: guildDutyCommander, JoinTime: uint32(start.Unix())})
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := game.advanceGuildBots(ctx, start, nil); err != nil { // the bots join the guild
				t.Fatal(err)
			}
			bots := len(guildBotsIn(guildID))
			if bots == 0 {
				t.Fatal("no bot joined the guild")
			}
			night := startOfDay(start).AddDate(0, 0, 2).Add(3 * time.Hour)
			var opID uint32
			err = game.DB.InTx(ctx, func(q *db.Queries) error {
				if err := createGuildOperation(ctx, q, guildID, 1, night.Add(-5*time.Minute)); err != nil {
					return err
				}
				op, err := q.GetOpenGuildOperation(ctx, db.GetOpenGuildOperationParams{GuildID: guildID, Now: uint32(night.Unix())})
				if err != nil {
					return err
				}
				opID = op.ID
				return q.ActivateGuildBoss(ctx, op.ID)
			})
			if err != nil {
				t.Fatal(err)
			}
			done, err := game.advanceGuildBots(ctx, night, nil)
			if err != nil {
				t.Fatal(err)
			}
			if done["fleets dispatched"] != 0 {
				t.Fatalf("the bots started %d missions", done["fleets dispatched"])
			}
			if !anytime {
				if done["operation joins"] != 0 || done["boss fights"] != 0 {
					t.Fatalf("at night, without operation_anytime: %v", done)
				}
				return
			}
			if done["operation joins"] != bots {
				t.Fatalf("%d of %d bots joined: %v", done["operation joins"], bots, done)
			}
			if done["boss fights"] == 0 {
				t.Fatalf("no bot fought the boss: %v", done)
			}
			members, err := game.DB.ListGuildOperationMembers(ctx, opID)
			if err != nil {
				t.Fatal(err)
			}
			if len(members) != bots {
				t.Fatalf("%d members in the operation, %d bots", len(members), bots)
			}
			op, err := game.DB.GetOpenGuildOperation(ctx, db.GetOpenGuildOperationParams{GuildID: guildID, Now: uint32(night.Unix())})
			if err != nil {
				t.Fatal(err)
			}
			if uint64(op.BossHp-op.BossDamage)*100 < uint64(op.BossHp)*uint64(config.BossLeaveHPPercent) {
				t.Fatalf("the bots took the boss to %d of %d", op.BossHp-op.BossDamage, op.BossHp)
			}
		})
	}
}
