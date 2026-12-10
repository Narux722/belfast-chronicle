package gateway

import (
	"crypto/sha256"
	"testing"
)

// What an inner login costs in the password check (once per login, in the
// login request) and what registering or setting a password costs (one hash).
func BenchmarkPerf_InnerPasswordMatches(b *testing.B) {
	hash, err := passwordHash("hunter2")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if ok, _ := passwordMatches(hash, "hunter2"); !ok {
			b.Fatal("no match")
		}
	}
}

func BenchmarkPerf_InnerPasswordHash(b *testing.B) {
	for b.Loop() {
		if _, err := passwordHash("hunter2"); err != nil {
			b.Fatal(err)
		}
	}
}

// The old unsalted hash, checked once per account before it moves.
func BenchmarkPerf_InnerPasswordMatchesOld(b *testing.B) {
	sum := sha256.Sum256([]byte("hunter2"))
	for b.Loop() {
		if ok, _ := passwordMatches(sum[:], "hunter2"); !ok {
			b.Fatal("no match")
		}
	}
}
