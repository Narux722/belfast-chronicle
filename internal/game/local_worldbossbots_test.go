//go:build !core

package game

import (
	"context"
	"testing"
	"time"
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
