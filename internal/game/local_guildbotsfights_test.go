//go:build !core

package game

import "testing"

// TestLocal_GuildBots_BossBattles: what a bot takes off the boss is battles of
// 150 to 301 points, no more than the day's, never past what it may take.
func TestLocal_GuildBots_BossBattles(t *testing.T) {
	for id, boss := range guildBosses {
		for range 3000 / len(guildBosses) {
			for _, c := range []struct {
				share, left uint64
				most        uint32
			}{{2100, 42_000, 10}, {840, 900, 10}, {2100, 42_000, 1}, {5000, 42_000, 10}, {700, 550, 10}, {301, 301, 10}, {600, 151, 3}, {50, 20, 10}} {
				dealt, fights := boss.botFights(c.share, c.left, c.most)
				if fights < 1 || fights > c.most || dealt > c.left {
					t.Fatalf("boss %d, %+v: %d points in %d battles", id, c, dealt, fights)
				}
				if c.left >= 150 && (dealt < 150*uint64(fights) || dealt > 301*uint64(fights)) {
					t.Fatalf("boss %d, %+v: %d points in %d battles", id, c, dealt, fights)
				}
				if dealt < c.share && fights < c.most && dealt != c.left {
					t.Fatalf("boss %d, %+v: it stops at %d points and %d battles", id, c, dealt, fights)
				}
				if rest := c.left - dealt; rest != 0 && rest < 150 {
					t.Fatalf("boss %d, %+v: %d points left, less than a battle", id, c, rest)
				}
			}
		}
	}
}
