package db

// Hand-written queries of the engine: the room bought for the augment depot.

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// spweaponBagKey is the settings key of the augment depot room a commander
// bought (the gem shop's spweapon_bag_size goods), on top of the room every
// commander starts with: a settings value, not a column, so the engine needs
// no migration (migrate counts them by number in user_version, and one of
// ours would take the number of upstream's next one).
func spweaponBagKey(commanderID uint32) string {
	return "spweapon_bag_extra:" + strconv.FormatUint(uint64(commanderID), 10)
}

// SpWeaponBagExtra is the augment depot room the commander bought, 0 when
// none.
func (q *Queries) SpWeaponBagExtra(ctx context.Context, commanderID uint32) (uint32, error) {
	var raw []byte
	err := q.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, spweaponBagKey(commanderID)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	extra, err := strconv.ParseUint(string(raw), 10, 32)
	return uint32(extra), err
}

// SetSpWeaponBagExtra records the augment depot room the commander bought.
func (q *Queries) SetSpWeaponBagExtra(ctx context.Context, commanderID, extra uint32) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		spweaponBagKey(commanderID), []byte(strconv.FormatUint(uint64(extra), 10)))
	return err
}
