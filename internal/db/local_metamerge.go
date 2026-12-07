//go:build !core

package db

// Hand-written queries of the META duplicates merge (game/metamerge.go,
// `belfast meta-dedupe`).

import "context"

// MetaMergeShipSkill is one skill of a ship.
type MetaMergeShipSkill struct {
	SkillID, Level, Exp uint32
}

// MetaMergeListSkills lists a ship's skills.
func (q *Queries) MetaMergeListSkills(ctx context.Context, shipID uint32) ([]MetaMergeShipSkill, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT skill_id, level, exp FROM ship_skills WHERE ship_id = ?`, shipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MetaMergeShipSkill
	for rows.Next() {
		var s MetaMergeShipSkill
		if err := rows.Scan(&s.SkillID, &s.Level, &s.Exp); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// MetaMergeSetSkill sets a ship's skill to level and exp (added when missing).
func (q *Queries) MetaMergeSetSkill(ctx context.Context, shipID uint32, skill MetaMergeShipSkill) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO ship_skills (ship_id, skill_id, level, exp) VALUES (?, ?, ?, ?)
		 ON CONFLICT (ship_id, skill_id) DO UPDATE SET level = excluded.level, exp = excluded.exp`,
		shipID, skill.SkillID, skill.Level, skill.Exp)
	return err
}

// MetaMergeSetStrength sets a ship's enhancement exp of attr (added when
// missing).
func (q *Queries) MetaMergeSetStrength(ctx context.Context, shipID, attr, exp uint32) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO ship_strengths (ship_id, attr_id, exp) VALUES (?, ?, ?)
		 ON CONFLICT (ship_id, attr_id) DO UPDATE SET exp = excluded.exp`,
		shipID, attr, exp)
	return err
}

// MetaMergeMoveTactics moves a ship's META tactics row to another ship
// (which has none).
func (q *Queries) MetaMergeMoveTactics(ctx context.Context, from, to uint32) error {
	_, err := q.db.ExecContext(ctx, `UPDATE ship_meta_tactics SET ship_id = ? WHERE ship_id = ?`, to, from)
	return err
}

// MetaMergeHasTactics is whether a ship has a META tactics row.
func (q *Queries) MetaMergeHasTactics(ctx context.Context, shipID uint32) (bool, error) {
	var n int
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ship_meta_tactics WHERE ship_id = ?`, shipID).Scan(&n)
	return n > 0, err
}

// MetaMergeMoveSpWeapon moves the special weapon a ship holds to another
// ship (which holds none).
func (q *Queries) MetaMergeMoveSpWeapon(ctx context.Context, from, to uint32) (int64, error) {
	result, err := q.db.ExecContext(ctx,
		`UPDATE ship_spweapons SET ship_id = ? WHERE ship_id = ? AND NOT EXISTS (SELECT 1 FROM ship_spweapons WHERE ship_id = ?)`,
		to, from, to)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// MetaMergeDropSpWeapon unequips the special weapon a ship holds (kept in
// the commander's spweapons).
func (q *Queries) MetaMergeDropSpWeapon(ctx context.Context, shipID uint32) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM ship_spweapons WHERE ship_id = ?`, shipID)
	return err
}

// MetaMergeSetGrowth sets a ship's level, exp, max level, intimacy,
// proficiency, propose and lock.
func (q *Queries) MetaMergeSetGrowth(ctx context.Context, shipID, level, exp, maxLevel, intimacy, proficiency, propose uint32, locked bool) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE ships SET level = ?, exp = ?, max_level = ?, intimacy = ?, proficiency = ?, propose = ?, is_locked = ? WHERE id = ?`,
		level, exp, maxLevel, intimacy, proficiency, propose, locked, shipID)
	return err
}

// MetaMergeShipRefs counts the rows of other tables naming a ship (fleets,
// secretaries, commissions, dorm, guild, lessons, activity fleets).
func (q *Queries) MetaMergeShipRefs(ctx context.Context, shipID uint32) (int, error) {
	total := 0
	for _, query := range []string{
		`SELECT COUNT(*) FROM fleet_ships WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM commander_secretaries WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM commander_commission_ships WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM dorm_ships WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM guild_assault_ships WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM commander_skill_classes WHERE ship_id = ?`,
		`SELECT COUNT(*) FROM activity_fleet_ships WHERE ship_id = ?`,
	} {
		var n int
		if err := q.db.QueryRowContext(ctx, query, shipID).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}
