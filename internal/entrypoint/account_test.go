package entrypoint

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gateway"
)

// baseWithCommanders builds a new database with two commanders and returns
// its path and their rows.
func baseWithCommanders(t *testing.T) (string, db.Commander, db.Commander) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "belfast.db")
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	create := func(accountRow uint32, name string) db.Commander {
		c, err := store.CreateCommander(ctx, db.CreateCommanderParams{AccountID: accountRow, Name: name, StarterShip: 101171, RegisteredAt: 1})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	one, two := create(3477593005, "One"), create(77, "Two")
	if _, err := store.Close(); err != nil {
		t.Fatal(err)
	}
	return path, one, two
}

func accountRow(t *testing.T, path, user string) (db.InnerAccount, bool) {
	t.Helper()
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	row, err := store.GetInnerAccount(context.Background(), user)
	return row, err == nil
}

// TestEngine_Account_BindAUserToACommander: `account link` leaves an own
// login account with the account of the commander that already exists,
// whatever account it was created with, and with the password hash the
// gateway compares. Binding another user to the same commander replaces the
// previous one; a user of another commander is not overwritten.
func TestEngine_Account_BindAUserToACommander(t *testing.T) {
	path, one, two := baseWithCommanders(t)
	now := time.Unix(1_800_000_000, 0)

	lines, err := runAccountLink(path, "captain", one.ID, "test password", now)
	if err != nil {
		t.Fatal(err)
	}
	row, ok := accountRow(t, path, "captain")
	if !ok || row.AccountID != one.AccountID || !gateway.InnerPasswordMatches(row.PasswordHash, "test password") || row.RegisteredAt != now.Unix() {
		t.Fatalf("the account was left %+v (ok %v); lines %v", row, ok, lines)
	}

	// another user for the same commander: the previous one stops existing
	if _, err := runAccountLink(path, "admiral", one.ID, "another password", now); err != nil {
		t.Fatal(err)
	}
	if _, ok := accountRow(t, path, "captain"); ok {
		t.Error("the commander's previous user had to go")
	}
	if row, ok := accountRow(t, path, "admiral"); !ok || row.AccountID != one.AccountID {
		t.Errorf("admiral: %+v (ok %v)", row, ok)
	}
	// the same password again: the same user can be bound again (the key changes)
	if _, err := runAccountLink(path, "admiral", one.ID, "new password", now); err != nil {
		t.Fatal(err)
	}
	if row, _ := accountRow(t, path, "admiral"); !gateway.InnerPasswordMatches(row.PasswordHash, "new password") || gateway.InnerPasswordMatches(row.PasswordHash, "another password") {
		t.Error("binding the same user again had to change the password")
	}

	// a user that already logs in to another commander is not overwritten
	if _, err := runAccountLink(path, "admiral", two.ID, "x", now); err == nil || !strings.Contains(err.Error(), "another account") {
		t.Errorf("linking a taken user to another commander: %v", err)
	}
	// nor is a commander that does not exist, an empty password or an empty user accepted
	for _, tc := range []struct {
		user, key string
		commander     uint32
	}{{"x", "y", 999}, {"x", "", two.ID}, {" ", "y", two.ID}} {
		if _, err := runAccountLink(path, tc.user, tc.commander, tc.key, now); err == nil {
			t.Errorf("%+v had to be refused", tc)
		}
	}

	list, err := runAccountList(path)
	if err != nil || len(list) != 1 || !strings.Contains(list[0], "admiral") || !strings.Contains(list[0], `"One"`) {
		t.Errorf("list %v (%v)", list, err)
	}
	if _, err := runAccountUnlink(path, "admiral"); err != nil {
		t.Fatal(err)
	}
	if _, ok := accountRow(t, path, "admiral"); ok {
		t.Error("unlink had to remove the account")
	}
	if _, err := runAccountUnlink(path, "admiral"); err == nil {
		t.Error("removing an account that does not exist had to warn")
	}
}

// TestEngine_Account_PasswordIsTheFirstLine: the password is read from the
// input, without the line ending, and there is no password without input.
func TestEngine_Account_PasswordIsTheFirstLine(t *testing.T) {
	for login, wants := range map[string]string{"secret\n": "secret", "with spaces \r\nother\n": "with spaces ", "no end": "no end"} {
		var notice bytes.Buffer
		if key, err := readPassword(strings.NewReader(login), &notice); err != nil || key != wants {
			t.Errorf("%q: %q (%v), wanted %q", login, key, err, wants)
		}
	}
	if _, err := readPassword(strings.NewReader(""), &bytes.Buffer{}); err == nil {
		t.Error("without input there is no password")
	}
}
