package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// An inner account's password is kept salted and slow: two hashes of the
// same password differ, each matches only its password, and the stored
// form names its scheme and iteration count.
func TestEngine_InnerPassword_SaltedHash(t *testing.T) {
	one, err := passwordHash("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	two, err := passwordHash("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(one, two) {
		t.Error("two hashes of the same password are equal: no salt")
	}
	if !strings.HasPrefix(string(one), "pbkdf2-sha256$600000$") || strings.Count(string(one), "$") != 3 {
		t.Errorf("stored form %q", one)
	}
	for _, hash := range [][]byte{one, two} {
		if ok, old := passwordMatches(hash, "hunter2"); !ok || old {
			t.Errorf("the right password: ok %v, old %v", ok, old)
		}
		if ok, _ := passwordMatches(hash, "hunter3"); ok {
			t.Error("a wrong password matches")
		}
	}
	// the register panel sends no password: an empty one is a password too
	empty, err := passwordHash("")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := passwordMatches(empty, ""); !ok {
		t.Error("the empty password does not match its own hash")
	}
	if ok, _ := passwordMatches(empty, "x"); ok {
		t.Error("another password matches the empty one")
	}
	for _, bad := range []string{"", "pbkdf2-sha256$x$00$00", "pbkdf2-sha256$0$00$00", "pbkdf2-sha256$999999999$00$00", "md5$1$00$00", "pbkdf2-sha256$1$zz$00"} {
		if ok, _ := passwordMatches([]byte(bad), ""); ok {
			t.Errorf("a malformed hash %q matches", bad)
		}
	}
}

// An account made before keeps the unsalted SHA-256 of its password: it still
// logs in, and that login replaces the hash with the salted one.
func TestEngine_InnerPassword_OldHashMovesOnLogin(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "belfast.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	old := sha256.Sum256([]byte("old password"))
	ctx := context.Background()
	if _, err := store.CreateInnerAccount(ctx, db.CreateInnerAccountParams{Username: "captain", PasswordHash: old[:], AccountID: 4242, RegisteredAt: 1}); err != nil {
		t.Fatal(err)
	}
	gateway := &Gateway{DB: store}

	if _, result, err := gateway.innerAccount("captain", "wrong"); err != nil || result != innerWrongPassword {
		t.Fatalf("a wrong password: result %d, %v", result, err)
	}
	if row, _ := store.GetInnerAccount(ctx, "captain"); !bytes.Equal(row.PasswordHash, old[:]) {
		t.Fatal("a wrong password changed the stored hash")
	}

	account, result, err := gateway.innerAccount("captain", "old password")
	if err != nil || result != 0 || account != 4242 {
		t.Fatalf("the right password: account %d, result %d, %v", account, result, err)
	}
	row, err := store.GetInnerAccount(ctx, "captain")
	if err != nil {
		t.Fatal(err)
	}
	if ok, isOld := passwordMatches(row.PasswordHash, "old password"); !ok || isOld {
		t.Fatalf("after the login the account keeps %q (matches %v, old %v)", row.PasswordHash, ok, isOld)
	}
	if account, result, err := gateway.innerAccount("captain", "old password"); err != nil || result != 0 || account != 4242 {
		t.Fatalf("logging in again: account %d, result %d, %v", account, result, err)
	}
}
