//go:build !core

package db

// Hand-written queries of the guild bots (game/guildbots.go): sqlc isn't
// installed here. The bots have no commander row (guild_members references
// commanders), so their state is a JSON value of the settings table, written
// in the same transaction as what they do: no schema change.

import (
	"context"
	"database/sql"
	"errors"
)

// GetLocalSetting is a settings value, nil when the key isn't there.
func (q *Queries) GetLocalSetting(ctx context.Context, key string) ([]byte, error) {
	value, err := q.GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return value, err
}

// SetLocalSetting writes a settings value, replacing the one there.
func (q *Queries) SetLocalSetting(ctx context.Context, key string, value []byte) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		key, value)
	return err
}

// ListGuildChatAnySender is a guild's latest chat messages, newest first,
// whoever sent them (ListGuildChat keeps the commanders still members only,
// a bot has no commander row).
func (q *Queries) ListGuildChatAnySender(ctx context.Context, guildID uint32, count int64) ([]GuildChat, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, guild_id, commander_id, content, time FROM guild_chat WHERE guild_id = ? ORDER BY id DESC LIMIT ?`,
		guildID, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []GuildChat
	for rows.Next() {
		var row GuildChat
		if err := rows.Scan(&row.ID, &row.GuildID, &row.CommanderID, &row.Content, &row.Time); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}
