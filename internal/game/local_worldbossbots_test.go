//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_BossesOfBots_AppearAlone: with the layer on, the commander sees
// count season bosses of other commanders (bots), each with its owner in the
// ranking and HP half spent; one that dies leaves room for another after
// refresh_minutes, and the day's assists go back to 0 when the day changes.
func TestLocal_BossesOfBots_AppearAlone(t *testing.T) {
	if !botBossesOn() {
		t.Skip("bot bosses layer off")
	}
	now := serverNow()
	season := currentWorldBoss(now)
	if season == 0 {
		t.Skip("no META Showdown season")
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	q := store.Queries
	var seen []botBoss
	if err := updateBotBosses(ctx, q, commander.ID, now, func(state *botBossState) error {
		seen = append(seen, state.Bosses...)
		state.Assists = 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != worldBossPlus.BotBosses.Count {
		t.Fatalf("bosses on login: %d, expected %d", len(seen), worldBossPlus.BotBosses.Count)
	}
	for _, boss := range seen {
		if !isBotBoss(boss.ID) || boss.Template != season || boss.HP == 0 || boss.HP > boss.MaxHP || len(boss.Ranks) == 0 {
			t.Errorf("bot boss: %+v", boss)
		}
		adds := boss.HP
		for _, rank := range boss.Ranks {
			adds += rank.Damage
		}
		if adds != boss.MaxHP {
			t.Errorf("boss %d: hp %d + the bots' damage != %d", boss.ID, boss.HP, boss.MaxHP)
		}
	}
	// the first dies: another comes back only after refresh_minutes
	if err := updateBotBosses(ctx, q, commander.ID, now, func(state *botBossState) error {
		state.Bosses[0].HP = 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	howMany := func(when time.Time) (int, uint32) {
		var n int
		var assists uint32
		if err := updateBotBosses(ctx, q, commander.ID, when, func(state *botBossState) error {
			n, assists = len(state.Bosses), state.Assists
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return n, assists
	}
	if n, assists := howMany(now); n != len(seen)-1 || assists != 2 {
		t.Errorf("right away: %d bosses and %d assists", n, assists)
	}
	after := now.Add(time.Duration(worldBossPlus.BotBosses.RefreshMinutes+1) * time.Minute)
	if n, _ := howMany(after); n != len(seen) {
		t.Errorf("after refresh_minutes: %d bosses", n)
	}
	if _, assists := howMany(now.Add(25 * time.Hour)); assists != 0 {
		t.Errorf("on the next day %d assists are left spent", assists)
	}
}

// bossesTold are the ids of the bosses the client was told of (SC_34507).
func bossesTold(t *testing.T, client *connection.Client) []uint32 {
	t.Helper()
	var ids []uint32
	for _, packet := range sentPackets(t, client) {
		if told, ok := packet.Msg.(*protobuf.SC_34507); ok {
			ids = append(ids, told.GetBossInfo().GetId())
		}
	}
	return ids
}

// TestLocal_BossesOfBots_ToldWhilePlaying: the bosses standing are told when
// the game loads the META Showdown and the ones that come later meanwhile,
// each once; before the game loads it, none.
func TestLocal_BossesOfBots_ToldWhilePlaying(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	told := func(all bool) []uint32 {
		client := fakeClient(c.ID)
		var err error
		if all {
			err = game.handleWorldBoss(client, &protobuf.CS_34501{Type: proto.Uint32(0)})
		} else {
			err = game.tellBotBosses(ctx, client, false)
		}
		if err != nil {
			t.Fatal(err)
		}
		return bossesTold(t, client)
	}
	if got := told(false); len(got) != 0 {
		t.Errorf("before the game loads the META Showdown it is told of %v", got)
	}
	first := told(true)
	if len(first) != worldBossPlus.BotBosses.Count {
		t.Fatalf("at the login: %v, %d were expected", first, worldBossPlus.BotBosses.Count)
	}
	if got := told(false); len(got) != 0 {
		t.Errorf("told already: %v", got)
	}
	// one is beaten and another commander's turn comes
	if err := updateBotBosses(ctx, game.DB.Queries, c.ID, serverNow(), func(state *botBossState) error {
		state.Bosses[0].HP, state.Next = 0, serverNow().Unix()-1
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	came := told(false)
	if len(came) != 1 || came[0] != first[len(first)-1]+1 {
		t.Errorf("meanwhile: %v, the one after %v was expected", came, first)
	}
	if got := told(false); len(got) != 0 {
		t.Errorf("told twice: %v", got)
	}
	if got := told(true); len(got) != len(first) {
		t.Errorf("at the next login: %v, %d were expected", got, len(first))
	}
}

// TestLocal_BossesOfBots_FoughtNotToldAgain: a battle takes the boss off the
// list of the client (WorldBossBattleQuitCommand), which only puts back what
// it is told of: the next login doesn't tell of it. The assist is spent.
func TestLocal_BossesOfBots_FoughtNotToldAgain(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	ships, err := game.DB.ListShipsByCommander(ctx, c.ID)
	if err != nil || len(ships) == 0 {
		t.Fatalf("%d ships: %v", len(ships), err)
	}
	login := func() []uint32 {
		client := fakeClient(c.ID)
		if err := game.handleWorldBoss(client, &protobuf.CS_34501{Type: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		return bossesTold(t, client)
	}
	bosses := login()
	if len(bosses) < 2 {
		t.Fatalf("bosses: %v", bosses)
	}
	client := fakeClient(c.ID)
	if err := game.beginWorldBoss(client, &protobuf.CS_40001{System: proto.Uint32(systemWorldBoss), Data: proto.Uint32(bosses[0]), ShipIdList: []uint32{ships[0].ID}}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_40002](t, client, 40002).GetResult(); got != 0 {
		t.Fatalf("the battle is answered %d", got)
	}
	if left := login(); !slices.Equal(left, bosses[1:]) {
		t.Errorf("at the next login: %v, %v without the first was expected", left, bosses)
	}
	if spent := localBotBossAssists(ctx, game.DB.Queries, c.ID); spent != 1 {
		t.Errorf("%d assists spent", spent)
	}
}

// TestLocal_BossesOfBots_BestDamage: the best battle of the commander, which
// the Dossier auto-deploy of its own boss goes by, counts the ones against
// other commanders' bosses, as the client does with each it ends.
func TestLocal_BossesOfBots_BestDamage(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	ships, err := game.DB.ListShipsByCommander(ctx, c.ID)
	if err != nil || len(ships) == 0 {
		t.Fatalf("%d ships: %v", len(ships), err)
	}
	client := fakeClient(c.ID)
	if err := game.handleWorldBoss(client, &protobuf.CS_34501{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	bosses := bossesTold(t, client)
	for i, damage := range []uint32{120_000, 90_000} {
		client = fakeClient(c.ID)
		if err := game.beginWorldBoss(client, &protobuf.CS_40001{System: proto.Uint32(systemWorldBoss), Data: proto.Uint32(bosses[i]), ShipIdList: []uint32{ships[0].ID}}); err != nil {
			t.Fatal(err)
		}
		client = fakeClient(c.ID)
		if err := game.finishWorldBoss(client, &protobuf.CS_40003{System: proto.Uint32(systemWorldBoss), Data: proto.Uint32(bosses[i]), Score: proto.Uint32(scoreS),
			EnemyInfo:  []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(1), DamageTaken: proto.Uint32(damage), TotalHp: proto.Uint32(2_000_000)}},
			Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(ships[0].ID), HpRest: proto.Uint32(fullHP)}}}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_40004](t, client, 40004).GetResult(); got != 0 {
			t.Fatalf("battle %d is answered %d", i+1, got)
		}
	}
	client = fakeClient(c.ID)
	if err := game.handleWorldBoss(client, &protobuf.CS_34501{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_34502](t, client, 34502).GetAutoFightMaxDamage(); got != 120_000 {
		t.Errorf("the next login tells a best damage of %d, 120000 was expected", got)
	}
}

// TestLocal_BossesOfBots_GuaranteedDamage: a battle against another commander's
// boss takes 2 % of its hp off it, however poor.
func TestLocal_BossesOfBots_GuaranteedDamage(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	if got := helpingDamage(1_000_000); got != 20_000 {
		t.Errorf("a boss of 1,000,000 loses at least %d", got)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ships, err := game.DB.ListShipsByCommander(context.Background(), c.ID)
	if err != nil || len(ships) == 0 {
		t.Fatalf("%d ships: %v", len(ships), err)
	}
	client := fakeClient(c.ID)
	if err := game.handleWorldBoss(client, &protobuf.CS_34501{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	boss := bossesTold(t, client)[0]
	state := func() (hp, most uint32) {
		if err := game.tx(context.Background(), fakeClient(c.ID), func(tx *Tx) error {
			return updateBotBosses(tx.ctx, tx.Queries, c.ID, serverNow(), func(state *botBossState) error {
				hp, most = state.boss(boss).HP, state.boss(boss).MaxHP
				return nil
			})
		}); err != nil {
			t.Fatal(err)
		}
		return hp, most
	}
	before, most := state()
	if err := game.beginWorldBoss(fakeClient(c.ID), &protobuf.CS_40001{System: proto.Uint32(systemWorldBoss), Data: proto.Uint32(boss), ShipIdList: []uint32{ships[0].ID}}); err != nil {
		t.Fatal(err)
	}
	if err := game.finishWorldBoss(fakeClient(c.ID), &protobuf.CS_40003{System: proto.Uint32(systemWorldBoss), Data: proto.Uint32(boss), Score: proto.Uint32(scoreS),
		EnemyInfo:  []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(1), DamageTaken: proto.Uint32(1), TotalHp: proto.Uint32(2_000_000)}},
		Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(ships[0].ID), HpRest: proto.Uint32(fullHP)}}}); err != nil {
		t.Fatal(err)
	}
	if after, _ := state(); before-after < min(before, most/50) || before-after > most/40 { // its owner's bots fight on meanwhile
		t.Errorf("the boss went from %d to %d of %d", before, after, most)
	}
}

// TestLocal_BossesOfBots_NoMoreThanListed: a count past what the client lists
// (gameset boss_cnt_limit) stops there, and none that left is told.
func TestLocal_BossesOfBots_NoMoreThanListed(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	count := worldBossPlus.BotBosses.Count
	worldBossPlus.BotBosses.Count = 50
	t.Cleanup(func() { worldBossPlus.BotBosses.Count = count })
	store := newBase(t)
	c := newTestCommander(t, store, time.Now())
	now := serverNow()
	for _, when := range []time.Time{now, now.Add(100 * time.Hour)} {
		if err := updateBotBosses(context.Background(), store.Queries, c.ID, when, func(state *botBossState) error {
			if len(state.Bosses) != worldBossListed()[1] {
				t.Errorf("%d bosses stand, the client lists %d", len(state.Bosses), worldBossListed()[1])
			}
			for _, boss := range state.Bosses {
				if boss.Last <= when.Unix() || boss.HP == 0 {
					t.Errorf("boss %d has left already: %+v", boss.ID, boss)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLocal_BossesOfBots_AfterAnAbsence: the turns of the time nobody played
// fill the list at once, and with it full none pile up.
func TestLocal_BossesOfBots_AfterAnAbsence(t *testing.T) {
	if !botBossesOn() || currentWorldBoss(serverNow()) == 0 {
		t.Skip("bot bosses layer off, or no META Showdown season")
	}
	store := newBase(t)
	c := newTestCommander(t, store, time.Now())
	ctx, now := context.Background(), serverNow()
	stand := func(when time.Time, fn func(*botBossState)) int {
		n := 0
		if err := updateBotBosses(ctx, store.Queries, c.ID, when, func(state *botBossState) error {
			n = len(state.Bosses)
			if fn != nil {
				fn(state)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	gone := func(state *botBossState) {
		for i := range state.Bosses {
			state.Bosses[i].HP = 0
		}
	}
	full := stand(now, gone)
	later := now.Add(7 * time.Hour)
	if n := stand(later, nil); n != full {
		t.Errorf("seven hours later %d bosses stand, %d were expected", n, full)
	}
	// all leave at once from a full list: one comes, not all
	stand(later.Add(time.Minute), gone)
	if n := stand(later.Add(2*time.Minute), nil); n != 1 {
		t.Errorf("right after a full list empties %d come, 1 was expected", n)
	}
}

// TestLocal_BossesOfBots_SyncPoints: the assist pays 30 + 3 x (level - 1),
// 75 at 15 (EN wiki), from 84 % with little damage up to the total with 75 %
// of the HP (JP wiki: 63 / 75 at level 15), by the layer's multiplier.
func TestLocal_BossesOfBots_SyncPoints(t *testing.T) {
	multiplier := worldBossPlus.SyncPtMultiplier
	if multiplier < 1 {
		multiplier = 1
	}
	cases := []struct {
		level, damage, hp uint32
		base              float64
	}{
		{15, 0, 1000, 63},
		{15, 750, 1000, 75},
		{15, 1000, 1000, 75},
		{1, 1000, 1000, 30},
		{10, 1000, 1000, 57},
	}
	for _, tc := range cases {
		expected := uint32(tc.base)
		if multiplier > 1 {
			expected = uint32(float64(expected)*multiplier + 0.5)
		}
		if got := assistSyncPt(tc.level, tc.damage, tc.hp); got != expected {
			t.Errorf("level %d, damage %d/%d: %d, expected %d", tc.level, tc.damage, tc.hp, got, expected)
		}
	}
}
