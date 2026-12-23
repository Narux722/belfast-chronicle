package db

// Hand-written queries of the guild operations: the boss's bar
// (game/guildbosspoints.go) and the members' ships on the missions
// (game/guildmissions.go).

import "context"

// GuildMissionOwnShip is a ship a member sent to a mission and still has.
type GuildMissionOwnShip struct {
	EventID, CommanderID, ShipID uint32
}

// ListGuildMissionOwnShips are an operation's ships on its missions that are
// in their owner's dock.
func (q *Queries) ListGuildMissionOwnShips(ctx context.Context, operationID uint32) ([]GuildMissionOwnShip, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT o.event_id, o.commander_id, o.ship_id FROM guild_operation_ships o
JOIN ships s ON s.id = o.ship_id AND s.commander_id = o.commander_id
WHERE o.operation_id = ? ORDER BY o.event_id, o.commander_id, o.fleet, o.slot`, operationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ships []GuildMissionOwnShip
	for rows.Next() {
		var ship GuildMissionOwnShip
		if err := rows.Scan(&ship.EventID, &ship.CommanderID, &ship.ShipID); err != nil {
			return nil, err
		}
		ships = append(ships, ship)
	}
	return ships, rows.Err()
}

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
