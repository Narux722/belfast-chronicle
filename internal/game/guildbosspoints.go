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
// set as the boss appears and doesn't move after. No table has it: it is deduced
// from what players and recordings of the official game show (guildBossShares).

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

// guildBossShares are the points each member who took part puts on the bar, by
// operation: deduced, no source has them. The game shows what is left of the bar
// cut to a tenth of a percent and the points of each member, so the points of a
// battle and the percent before and after it give the bar. By the members:
//
//   - operation 4: a guild of one, 301 points, 100 to 56.9 %: 699 or 700 [2025,
//     azurlane.wikiru.jp, コメント/大艦隊]; 37 or more, 25,050 to 33,680 [a 2023
//     recording, the ranking of a boss already beaten]; a guild of 46, 300
//     points, 1 %: 27,300 to 33,300 [the same page, 2021]; 48 or 49 of a guild,
//     300 points, some 0.8 % [2021, zhuanlan.zhihu.com/p/343677224];
//   - operation 3: a guild with 9 members, 202 points, 75.8 to 70.6 %: 3,811 to
//     3,961 [a 2021 recording]; one with 10, 301 points, "about 10 % or 9 %" [the
//     JP page, 2021].
//
// 700 and 425 a member fit them all, and the nine other bars measured in
// recordings, from 8,361 to 37,630, are the ones of 20 to 53 members. Operations
// 1 and 2 have no measure: they have the same part of what the operation costs
// (consume: 1,000 and 2,000, against 3,000 and 5,000).
var guildBossShares = map[uint32]uint32{1: 140, 2: 280, 3: 425, 4: 700}

// guildBossBar is the bar of the boss of an operation that many members took
// part in.
func guildBossBar(operationID uint32, members int) uint32 {
	share, ok := guildBossShares[operationID]
	if !ok {
		share = guildOperations[operationID].Consume * 14 / 100
	}
	return max(share, 1) * uint32(max(members, 1))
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
	op.BossHp = guildBossBar(op.OperationID, state.participants())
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
