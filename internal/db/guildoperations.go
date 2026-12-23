package db

// Hand-written queries of the guild boss's bar (game/guildbosspoints.go).

import "context"

// SetGuildBossBarParams are the bar of an operation's boss and what is off it.
type SetGuildBossBarParams struct {
	BossHp, BossDamage, ID uint32
}

// SetGuildBossBar gives an operation's boss its bar.
func (q *Queries) SetGuildBossBar(ctx context.Context, arg SetGuildBossBarParams) error {
	_, err := q.db.ExecContext(ctx, `UPDATE guild_operations SET boss_hp = ?, boss_damage = ? WHERE id = ?`, arg.BossHp, arg.BossDamage, arg.ID)
	return err
}

// SetGuildBossDamageOfParams is what a member has taken off the boss.
type SetGuildBossDamageOfParams struct {
	BossDamage, OperationID, CommanderID uint32
}

// SetGuildBossDamageOf sets a member's part of the damage.
func (q *Queries) SetGuildBossDamageOf(ctx context.Context, arg SetGuildBossDamageOfParams) error {
	_, err := q.db.ExecContext(ctx, `UPDATE guild_operation_members SET boss_damage = ? WHERE operation_id = ? AND commander_id = ?`, arg.BossDamage, arg.OperationID, arg.CommanderID)
	return err
}
