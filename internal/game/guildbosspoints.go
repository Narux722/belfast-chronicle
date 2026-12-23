package game

// What a battle takes off the guild's boss, and how much the boss has.
//
// A member fights a boss of a million HP for a minute, but the bar they all
// lower is another one, counted in points. A battle takes 150 of them for
// fighting it and more by its damage (CN notice of 29 December 2020:
// 调整后挑战首领敌人将至少获得150点贡献值，在此基础上额外按照对敌人的伤害值获得贡献值):
// 3.8e-5 x damage^1.1, which is 301 for the whole million, what the JP and CN
// wikis have for beating it (guild_boss_event formula, [150, 0, 0, 0, 3.8e-5,
// 1.1, 0, 0, 1]). Its result page shows them as the contribution, and the
// ranking adds them up.
//
// The bar's length depends on how many members took part in the operation's
// missions (the client's own help, guild_event_help_tip; CN wiki, 大舰队). It is
// set as the boss appears and doesn't move after. No table has it:
// guildBossBars are what players saw a battle take off it, so the lengths are
// deduced.

import (
	"context"
	"encoding/json"
	"math"

	"github.com/ggmolly/belfast/internal/db"
)

// guildBossFormula is guild_boss_event formula, as far as its 11 equal rows
// and the points known tell: the points of taking part, and the ones of the
// damage, factor x damage^power.
type guildBossFormula struct {
	base, factor, power float64
}

func (f *guildBossFormula) UnmarshalJSON(raw []byte) error {
	var terms []float64
	if err := json.Unmarshal(raw, &terms); err != nil {
		return err
	}
	if len(terms) >= 6 {
		f.base, f.factor, f.power = terms[0], terms[4], terms[5]
	}
	return nil
}

// points are what a battle that dealt damage, of a boss of hp, counts.
func (f guildBossFormula) points(damage uint64, hp uint32) uint32 {
	return uint32(math.Floor(f.base + f.factor*math.Pow(float64(min(damage, uint64(hp))), f.power)))
}

// guildBossBars are the bars deduced from what players reported, by the
// members in the operation. Only 699 and 700 give the first report, 301 points
// that left 56.9 %: it is how the client writes 399 of 700 (it cuts to a tenth).
// The other two are round, and the lengths between them and past the last one,
// a straight line.
//   - 1: 2025-07-27, a guild of one, 301 points, 100 % to 56.9 %
//     [azurlane.wikiru.jp, コメント/大艦隊];
//   - 10: 2021-01-14, a guild of 10, 301 points, "about 10 % or 9 %" [the same];
//   - 40: January 2021, 40 members took part, 300 points were about 0.8 %
//     [zhuanlan.zhihu.com/p/343677224].
//
// A fourth one agrees: 2021-01-14, a guild of 46, 300 points, 1 % [the JP wiki's].
var guildBossBars = []struct{ members, points uint32 }{{1, 700}, {10, 3200}, {40, 37_500}}

// guildBossBar is the bar of a boss for an operation of that many members.
func guildBossBar(members int) uint32 {
	n, from := uint32(max(members, 1)), guildBossBars[0]
	for i, to := range guildBossBars[1:] {
		if n <= to.members || i == len(guildBossBars)-2 {
			return from.points + (n-from.members)*(to.points-from.points)/(to.members-from.members)
		}
		from = to
	}
	return from.points
}

// participants are the members with a fleet on any of the operation's
// missions.
func (state *guildOperationState) participants() int {
	members := map[uint32]bool{}
	for _, ship := range state.ships {
		members[ship.CommanderID] = true
	}
	return len(members)
}

// setBossBar gives the boss its bar: as it appears, or for one that was up
// with the whole of its battle's HP for a bar, with the damage in proportion.
func (state *guildOperationState) setBossBar(ctx context.Context, queries *db.Queries) error {
	op := &state.op
	old := op.BossHp
	op.BossHp = guildBossBar(state.participants())
	op.BossDamage = scaleGuildBossDamage(op.BossDamage, old, op.BossHp)
	if err := queries.SetGuildBossBar(ctx, db.SetGuildBossBarParams{BossHp: op.BossHp, BossDamage: op.BossDamage, ID: op.ID}); err != nil {
		return err
	}
	members, err := queries.ListGuildOperationMembers(ctx, op.ID)
	if err != nil {
		return err
	}
	for _, member := range members {
		if member.BossDamage == 0 {
			continue
		}
		if err := queries.SetGuildBossDamageOf(ctx, db.SetGuildBossDamageOfParams{
			BossDamage: max(scaleGuildBossDamage(member.BossDamage, old, op.BossHp), 1), OperationID: op.ID, CommanderID: member.CommanderID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// scaleGuildBossDamage is a damage of a bar of from in one of to.
func scaleGuildBossDamage(damage, from, to uint32) uint32 {
	if from == 0 {
		return 0
	}
	return uint32(uint64(min(damage, from)) * uint64(to) / uint64(from))
}
