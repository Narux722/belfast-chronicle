package db

// Hand-written queries of the local boss rush and puzzle activities
// (game/bossrush.go, game/puzzle.go): their data2_list / data3_list have no
// column, they live in commander_activity_key_values.

import "context"

// SetActivityKeyValue stores value under an activity's (list, item) key,
// replacing what was there (AddActivityKeyValue adds to it).
func (q *Queries) SetActivityKeyValue(ctx context.Context, commanderID, activityID, listKey, itemKey, value uint32) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO commander_activity_key_values (commander_id, activity_id, list_key, item_key, value) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (commander_id, activity_id, list_key, item_key) DO UPDATE SET value = excluded.value`,
		commanderID, activityID, listKey, itemKey, value)
	return err
}

// ActivityKeyList is one key-value list of an activity, item key to value.
func (q *Queries) ActivityKeyList(ctx context.Context, commanderID, activityID, listKey uint32) (map[uint32]uint32, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT item_key, value FROM commander_activity_key_values WHERE commander_id = ? AND activity_id = ? AND list_key = ?`,
		commanderID, activityID, listKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := map[uint32]uint32{}
	for rows.Next() {
		var key, value uint32
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		list[key] = value
	}
	return list, rows.Err()
}

// DeleteActivityKeyValueList empties one key-value list of an activity (the
// single events' day list, renewed each day: game/singleevents.go).
func (q *Queries) DeleteActivityKeyValueList(ctx context.Context, commanderID, activityID, listKey uint32) error {
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM commander_activity_key_values WHERE commander_id = ? AND activity_id = ? AND list_key = ?`,
		commanderID, activityID, listKey)
	return err
}
