package db

// Hand-written queries of the engine: the CG illustrations of a commander
// (DROP_TYPE_CG, clients from 9.4.85 on).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

// CgIllustrations are a commander's CG illustrations: the ones owned and the
// one shown on the main screen (0 for none). They live in a settings value,
// without a migration (migrate counts them by number in user_version, and one
// of ours would take the number of upstream's next one).
type CgIllustrations struct {
	Shown uint32   `json:"shown"`
	Owned []uint32 `json:"owned"`
}

func cgIllustrationsKey(commanderID uint32) string {
	return "cg_illustrations:" + strconv.FormatUint(uint64(commanderID), 10)
}

// GetCgIllustrations reads the commander's CG illustrations; none yet is the
// zero value.
func (q *Queries) GetCgIllustrations(ctx context.Context, commanderID uint32) (CgIllustrations, error) {
	var state CgIllustrations
	var raw []byte
	err := q.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, cgIllustrationsKey(commanderID)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(raw, &state)
	return state, err
}

// SetCgIllustrations saves the commander's CG illustrations.
func (q *Queries) SetCgIllustrations(ctx context.Context, commanderID uint32, state CgIllustrations) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		cgIllustrationsKey(commanderID), raw)
	return err
}
