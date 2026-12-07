package db

// Hand-written queries of the engine. chapter_progress's
// today_defeat_count is today's, and the client sets it back to 0 at each day
// change (ChapterProxy timeCall, DayCall).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

// chapterRepairsKey is the settings key of a commander's map repairs:
// a settings value, not a table, so the engine needs no migration
// (migrate counts them by number in user_version, and one of ours would take
// the number of upstream's next one).
func chapterRepairsKey(commanderID uint32) string {
	return "chapter_repairs:" + strconv.FormatUint(uint64(commanderID), 10)
}

type chapterRepairs struct {
	Day   int64  `json:"day"`
	Count uint32 `json:"count"`
}

// ChapterRepairs is how many map repairs (OpRepair) the commander made on the
// server day that starts at day (unix seconds): 0 when the last ones were on
// another day.
func (q *Queries) ChapterRepairs(ctx context.Context, commanderID uint32, day int64) (uint32, error) {
	var raw []byte
	err := q.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, chapterRepairsKey(commanderID)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var repairs chapterRepairs
	if json.Unmarshal(raw, &repairs) != nil || repairs.Day != day {
		return 0, nil
	}
	return repairs.Count, nil
}

// SetChapterRepairs records count map repairs on the server day starting at
// day.
func (q *Queries) SetChapterRepairs(ctx context.Context, commanderID uint32, day int64, count uint32) error {
	raw, err := json.Marshal(chapterRepairs{Day: day, Count: count})
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		chapterRepairsKey(commanderID), raw)
	return err
}

// ResetTodayDefeatCounts sets a commander's wins of the day on every chapter
// back to 0.
func (q *Queries) ResetTodayDefeatCounts(ctx context.Context, commanderID uint32) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE chapter_progress SET today_defeat_count = 0 WHERE commander_id = ? AND today_defeat_count > 0`,
		commanderID)
	return err
}

// DeleteActivityKeyList removes one key-value list of an activity (a META skill's mission counts, when it levels up).
func (q *Queries) DeleteActivityKeyList(ctx context.Context, commanderID, activityID, listKey uint32) error {
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM commander_activity_key_values WHERE commander_id = ? AND activity_id = ? AND list_key = ?`,
		commanderID, activityID, listKey)
	return err
}
