package db

// Hand-written queries of the engine: the flagships beaten without the Grand
// Capture's transport.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

// captureMissesKey is the settings key of the flagships a commander has beaten
// on each stage since the last transport (chapter_capture's minimum_guarantee
// is counted on them). A settings value needs no migration.
func captureMissesKey(commanderID uint32) string {
	return "grand_capture_misses:" + strconv.FormatUint(uint64(commanderID), 10)
}

// CaptureMisses are the flagships beaten without a transport, by stage; never
// nil.
func (q *Queries) CaptureMisses(ctx context.Context, commanderID uint32) (map[uint32]uint32, error) {
	raw, err := q.GetSetting(ctx, captureMissesKey(commanderID))
	if errors.Is(err, sql.ErrNoRows) {
		return map[uint32]uint32{}, nil
	}
	if err != nil {
		return nil, err
	}
	misses := map[uint32]uint32{}
	if err := json.Unmarshal(raw, &misses); err != nil {
		return nil, err
	}
	return misses, nil
}

// SetCaptureMisses saves them.
func (q *Queries) SetCaptureMisses(ctx context.Context, commanderID uint32, misses map[uint32]uint32) error {
	raw, err := json.Marshal(misses)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		captureMissesKey(commanderID), raw)
	return err
}
