package game

import (
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Guild_BossPoints: what a battle counts, of every boss: 150 points
// for taking part (a CN guide) and 301 for the whole million (the JP and CN
// wikis).
func TestOracle_Guild_BossPoints(t *testing.T) {
	if len(guildBosses) == 0 {
		t.Fatal("no bosses")
	}
	for id, boss := range guildBosses {
		if boss.hp != 1_000_000 {
			t.Errorf("boss %d is fought with %d HP", id, boss.hp)
		}
		last := uint32(0)
		for _, c := range []struct {
			damage uint64
			want   uint32
		}{{0, 150}, {100_000, 162}, {500_000, 220}, {900_000, 284}, {1_000_000, 301}, {4_000_000, 301}} {
			got := boss.formula.points(c.damage, boss.hp)
			if got != c.want || got < last {
				t.Errorf("boss %d, %d of damage: %d points, want %d", id, c.damage, got, c.want)
			}
			last = got
		}
	}
}

// TestOracle_Guild_BossBar: the bars players reported, as the client writes
// what is left of them (GuildMissionBossPage:UpdateBossInfo), and longer with
// each member more.
func TestOracle_Guild_BossBar(t *testing.T) {
	left := func(members int, points uint32) float64 {
		bar := float64(guildBossBar(members))
		percent := (bar - float64(points)) / bar * 100
		return percent - math.Mod(percent, .1)
	}
	if got := left(1, 301); math.Abs(got-56.9) > .01 {
		t.Errorf("a guild of one after 301 points: %.2f %% left, 56.9 reported", got)
	}
	if got := 100 - left(10, 301); got < 9 || got > 10 {
		t.Errorf("a guild of 10: 301 points take %.2f %%, about 10 or 9 reported", got)
	}
	if got := 100 - left(40, 300); got < .75 || got > .9 {
		t.Errorf("40 members: 300 points take %.2f %%, about 0.8 reported", got)
	}
	if got := 100 - left(46, 300); got < .5 || got >= 2 {
		t.Errorf("46 members: 300 points take %.2f %%, 1 reported", got)
	}
	for members := 1; members < 60; members++ {
		if guildBossBar(members+1) <= guildBossBar(members) {
			t.Errorf("%d members: %d; %d: %d", members, guildBossBar(members), members+1, guildBossBar(members+1))
		}
	}
	if guildBossBar(0) != guildBossBar(1) {
		t.Errorf("nobody: a bar of %d", guildBossBar(0))
	}
}

// bossUp has the boss of the operation up, with fleets of that many members
// on its missions.
func (g *guildAtWork) bossUp(members uint32) db.GuildOperation {
	g.t.Helper()
	var op db.GuildOperation
	g.at(0, func(tx *Tx, state *guildOperationState) {
		for i := range members {
			whom := g.commander
			if i > 0 {
				whom = 9_000_000 + i
			}
			g.send(tx, state, 0, whom, 1, 1)
			g.send(tx, state, 0, whom, 2, 1)
		}
		for i := range state.missions { // all of them done
			state.missions[i].StartTime, state.missions[i].FinishedAt = uint32(g.start.Unix()), uint32(g.start.Unix())
			if err := saveGuildMission(tx.ctx, tx.Queries, state.missions[i]); err != nil {
				g.t.Fatal(err)
			}
		}
	})
	g.at(0, func(tx *Tx, state *guildOperationState) {
		if !state.op.BossActive {
			g.t.Fatal("every mission done and no boss")
		}
		op = state.op
	})
	return op
}

// bossBattle is a battle of the commander that dealt damage, from beginning to
// end: its answer.
func (g *guildAtWork) bossBattle(op db.GuildOperation, damage uint32) *protobuf.SC_40004 {
	g.t.Helper()
	ships, err := g.game.DB.ListShipsByCommander(g.t.Context(), g.commander)
	if err != nil || len(ships) == 0 {
		g.t.Fatal(ships, err)
	}
	stage := guildBosses[op.BossID].stage
	client := fakeClient(g.commander)
	if err := g.game.beginGuildBoss(client, &protobuf.CS_40001{System: proto.Uint32(systemGuild), Data: proto.Uint32(stage), ShipIdList: []uint32{ships[0].ID}}); err != nil {
		g.t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_40002](g.t, client, 40002).GetResult(); got != 0 {
		g.t.Fatalf("beginning the battle: %d", got)
	}
	client = fakeClient(g.commander)
	if err := g.game.finishGuildBoss(client, &protobuf.CS_40003{
		System: proto.Uint32(systemGuild), Data: proto.Uint32(stage), Score: proto.Uint32(1),
		Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(ships[0].ID), HpRest: proto.Uint32(fullHP)}},
		EnemyInfo:  []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(stage), DamageTaken: proto.Uint32(damage), TotalHp: proto.Uint32(1_000_000)}},
	}); err != nil {
		g.t.Fatal(err)
	}
	return firstOne[*protobuf.SC_40004](g.t, client, 40004)
}

// newDay gives the commander the boss fight of another day.
func (g *guildAtWork) newDay() {
	g.t.Helper()
	inTx(g.t, g.game, g.commander, func(tx *Tx) error {
		state, _, err := openGuildOperation(tx.ctx, tx.Queries, g.guild, serverNow())
		if err != nil {
			return err
		}
		member, err := tx.GetGuildOperationMember(tx.ctx, db.GetGuildOperationMemberParams{OperationID: state.op.ID, CommanderID: g.commander})
		if err != nil {
			return err
		}
		return tx.SaveGuildBossFight(tx.ctx, db.SaveGuildBossFightParams{
			BossDay: uint32(startOfDay(serverNow().Add(-24 * time.Hour)).Unix()), BossCount: 1, BossDamage: member.BossDamage,
			OperationID: state.op.ID, CommanderID: g.commander,
		})
	})
}

// TestEngine_Guild_BossBarByTheMembersWhoTookPart: the bar grows with the
// members who sent a fleet, a battle takes its points off it and shows them as
// the contribution, and the boss falls with its last point.
func TestEngine_Guild_BossBarByTheMembersWhoTookPart(t *testing.T) {
	if op := newGuildAtWork(t, 1).bossUp(10); op.BossHp != 3200 || op.BossDamage != 0 {
		t.Fatalf("ten members: a bar of %d with %d off it", op.BossHp, op.BossDamage)
	}
	g := newGuildAtWork(t, 1)
	op := g.bossUp(1)
	if op.BossHp != 700 {
		t.Fatalf("one member: a bar of %d", op.BossHp)
	}
	taken, battles := uint32(0), 0
	for taken < op.BossHp {
		reply := g.bossBattle(op, 1_000_000)
		if reply.GetResult() != 0 || len(reply.GetDropInfo()) != 1 {
			t.Fatalf("battle %d: %v", battles+1, reply)
		}
		got := reply.GetDropInfo()[0].GetNumber()
		if want := min(301, op.BossHp-taken); got != want {
			t.Fatalf("battle %d counts %d points, want %d", battles+1, got, want)
		}
		taken, battles = taken+got, battles+1
		if taken < op.BossHp {
			g.newDay()
		}
	}
	if _, err := g.game.DB.GetOpenGuildOperation(t.Context(), db.GetOpenGuildOperationParams{GuildID: g.guild, Now: uint32(serverNow().Unix())}); err == nil {
		t.Fatalf("after %d battles and %d points the operation is still open", battles, taken)
	}
}

// TestEngine_Guild_BossBarStays: the bar is the one the boss appeared with,
// whoever sends a fleet to a mission still running after.
func TestEngine_Guild_BossBarStays(t *testing.T) {
	g := newGuildAtWork(t, 1)
	op := g.bossUp(3)
	g.at(0, func(tx *Tx, state *guildOperationState) {
		for i := range uint32(8) {
			g.send(tx, state, 0, 9_100_000+i, 1, 1)
		}
	})
	g.at(time.Hour, func(tx *Tx, state *guildOperationState) {
		if state.participants() != 11 {
			t.Fatalf("%d members with a fleet, want 11", state.participants())
		}
		if state.op.BossHp != op.BossHp || state.op.BossHp != guildBossBar(3) {
			t.Fatalf("the bar went from %d to %d", op.BossHp, state.op.BossHp)
		}
	})
}

// TestEngine_Guild_BossAlmostBeatenBefore: a boss of before with next to
// nothing left neither comes back to life nor falls by itself, and one untouched
// stays whole.
func TestEngine_Guild_BossAlmostBeatenBefore(t *testing.T) {
	for _, c := range []struct{ damage, want uint32 }{{0, 0}, {1, 0}, {500_000, 350}, {999_000, 699}, {999_999, 699}} {
		g := newGuildAtWork(t, 1)
		op := g.bossUp(1)
		inTx(t, g.game, g.commander, func(tx *Tx) error {
			return tx.SetGuildBossBar(tx.ctx, db.SetGuildBossBarParams{BossHp: 1_000_000, BossDamage: c.damage, ID: op.ID})
		})
		g.at(0, func(tx *Tx, state *guildOperationState) {
			if state.op.BossHp != 700 || state.op.BossDamage != c.want || !state.op.BossActive || state.op.Ended {
				t.Fatalf("%d of a million: now %+v, want %d of 700", c.damage, state.op, c.want)
			}
		})
		if c.damage < 999_000 {
			continue
		}
		if got := g.bossBattle(op, 0).GetDropInfo()[0].GetNumber(); got != 1 {
			t.Fatalf("the last battle counts %d points, 1 was left", got)
		}
		if _, err := g.game.DB.GetOpenGuildOperation(t.Context(), db.GetOpenGuildOperationParams{GuildID: g.guild, Now: uint32(serverNow().Unix())}); err == nil {
			t.Fatal("beaten, and the operation is still open")
		}
	}
}

// TestEngine_Guild_BossUpFromBefore: an operation whose boss was already up
// with the battle's million as its bar gets one of its own, with what each
// member had taken off it in proportion, and once only.
func TestEngine_Guild_BossUpFromBefore(t *testing.T) {
	g := newGuildAtWork(t, 1)
	op := g.bossUp(4)
	inTx(t, g.game, g.commander, func(tx *Tx) error {
		if err := tx.SetGuildBossBar(tx.ctx, db.SetGuildBossBarParams{BossHp: 1_000_000, BossDamage: 250_000, ID: op.ID}); err != nil {
			return err
		}
		return tx.SetGuildBossDamageOf(tx.ctx, db.SetGuildBossDamageOfParams{BossDamage: 250_000, OperationID: op.ID, CommanderID: g.commander})
	})
	for range 2 {
		g.at(0, func(tx *Tx, state *guildOperationState) {
			member, err := tx.GetGuildOperationMember(tx.ctx, db.GetGuildOperationMemberParams{OperationID: op.ID, CommanderID: g.commander})
			if err != nil {
				t.Fatal(err)
			}
			if bar := guildBossBar(4); state.op.BossHp != bar || state.op.BossDamage != bar/4 || member.BossDamage != bar/4 {
				t.Fatalf("a bar of %d with %d off it, %d the commander's; want %d and a quarter", state.op.BossHp, state.op.BossDamage, member.BossDamage, bar)
			}
		})
	}
}
