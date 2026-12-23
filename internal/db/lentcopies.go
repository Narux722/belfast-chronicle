package db

// Hand-written queries of the engine: since when a copy of a lent ship says nothing
// of the loan.

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// LentCopiesSince is the time from which an event's prize makes its lent ship the
// commander's own instead of a copy apart: the first login with it, now if this is
// the one. A settings value needs no migration.
func (q *Queries) LentCopiesSince(ctx context.Context, commanderID uint32, now int64) (int64, error) {
	key := "lent_copies_since:" + strconv.FormatUint(uint64(commanderID), 10)
	raw, err := q.GetSetting(ctx, key)
	if err == nil {
		return strconv.ParseInt(string(raw), 10, 64)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	return now, q.InsertSettingIfMissing(ctx, InsertSettingIfMissingParams{Key: key, Value: []byte(strconv.FormatInt(now, 10))})
}
