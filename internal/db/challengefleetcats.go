package db

// Hand-written queries of the engine: the meowfficers of the extreme
// challenge's own fleets.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

// challengeFleetCatsKey is the settings key of the meowfficers in a
// commander's extreme challenge fleets (102 and 103). The client lets a
// meowfficer of a regular fleet lead one of those too, and fleet_meowfficers
// holds a meowfficer once: a settings value keeps them apart without a
// migration (migrate counts them by number in user_version, and one of ours
// would take the number of upstream's next one).
func challengeFleetCatsKey(commanderID uint32) string {
	return "challenge_fleet_meowfficers:" + strconv.FormatUint(uint64(commanderID), 10)
}

// ChallengeFleetMeowfficers are the meowfficers of the commander's extreme
// challenge fleets, by fleet then pos.
func (q *Queries) ChallengeFleetMeowfficers(ctx context.Context, commanderID uint32) ([]ListFleetMeowfficersRow, error) {
	var raw []byte
	err := q.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, challengeFleetCatsKey(commanderID)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var slots [][3]uint32
	if err := json.Unmarshal(raw, &slots); err != nil {
		return nil, err
	}
	rows := make([]ListFleetMeowfficersRow, len(slots))
	for i, slot := range slots {
		rows[i] = ListFleetMeowfficersRow{FleetID: slot[0], Pos: slot[1], MeowfficerID: slot[2]}
	}
	return rows, nil
}

// SetChallengeFleetMeowfficers saves the meowfficers of the commander's
// extreme challenge fleets, in the order given.
func (q *Queries) SetChallengeFleetMeowfficers(ctx context.Context, commanderID uint32, rows []ListFleetMeowfficersRow) error {
	slots := make([][3]uint32, len(rows))
	for i, row := range rows {
		slots[i] = [3]uint32{row.FleetID, row.Pos, row.MeowfficerID}
	}
	raw, err := json.Marshal(slots)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		challengeFleetCatsKey(commanderID), raw)
	return err
}
