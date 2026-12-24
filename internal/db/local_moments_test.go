//go:build !core

package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// TestLocal_Moments_EveryOneMovesAndNothingElse: moments in columns, in keys
// and inside JSON go back; ids, other numbers, texts and bytes stay as they
// were, and so does all of it when what goes along fails.
func TestLocal_Moments_EveryOneMovesAndNothingElse(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Unix(1797123600, 0)
	for _, query := range []string{
		`CREATE TABLE t_counts (period BIGINT PRIMARY KEY, n INTEGER, month INTEGER)`,
		// two days in a row in a key; the second n is a moment too
		`INSERT INTO t_counts VALUES (1797123600, 3, 202611), (1797037200, 1797000000, 0)`,
		`CREATE TABLE t_states (id BIGINT, owner_id BIGINT, state BLOB, text TEXT, note TEXT, bytes BLOB, far BIGINT)`,
		`INSERT INTO t_states VALUES (1795946840, 1795946841,
			CAST('{"at":1795946840, "boss_id":1795946840,"days":{"1":[1795946840,70]},"name":"1795946840"}' AS BLOB),
			'[1795946840]', 'since 1795946840', X'00010203040506070809101112', 2145000000)`,
		// alone, a moment in the settings and a name anywhere else
		`INSERT INTO settings (key, value) VALUES ('t_since', CAST('1795946840' AS BLOB))`,
		`CREATE TABLE t_names (name TEXT)`,
		`INSERT INTO t_names VALUES ('1795946840')`,
	} {
		if _, err := store.conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, wants map[string]string) {
		t.Helper()
		for query, want := range wants {
			var got string
			if err := store.conn.QueryRowContext(ctx, query).Scan(&got); err != nil {
				t.Fatalf("%s: %s: %v", when, query, err)
			}
			if got != want {
				t.Errorf("%s: %s\n got %s\nwant %s", when, query, got, want)
			}
		}
	}
	const (
		counts = `SELECT group_concat(period || ' ' || n || ' ' || month, ', ') FROM (SELECT * FROM t_counts ORDER BY period)`
		state  = `SELECT CAST(state AS TEXT) || ' ' || text FROM t_states`
		rest   = `SELECT id || ' ' || owner_id || ' ' || typeof(state) || ' ' || typeof(text) || ' ' || note || ' ' || hex(bytes) || ' ' || far FROM t_states`
		alone  = `SELECT CAST(value AS TEXT) || ' ' || name FROM settings, t_names WHERE key = 't_since'`
		still  = "1795946840 1795946841 blob text since 1795946840 00010203040506070809101112 2145000000"
	)

	refused := errors.New("no")
	if err := store.RewindMoments(ctx, now, 24*time.Hour, func() error { return refused }); !errors.Is(err, refused) {
		t.Fatalf("what goes along failed and it says %v", err)
	}
	check("after a failure", map[string]string{
		counts: "1797037200 1797000000 0, 1797123600 3 202611",
		state:  `{"at":1795946840, "boss_id":1795946840,"days":{"1":[1795946840,70]},"name":"1795946840"} [1795946840]`,
		rest:   still,
		alone:  "1795946840 1795946840",
	})

	if err := store.RewindMoments(ctx, now, 24*time.Hour, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	check("a day later", map[string]string{
		counts: "1796950800 1796913600 0, 1797037200 3 202611",
		state:  `{"at":1795860440, "boss_id":1795946840,"days":{"1":[1795860440,70]},"name":"1795946840"} [1795860440]`,
		rest:   still,
		alone:  "1795860440 1795946840",
	})
}
