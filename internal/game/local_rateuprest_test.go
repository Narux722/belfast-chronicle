//go:build !core

package game

import (
	"slices"
	"testing"
	"time"
)

// TestLocal_NoticeShips_Drawn: with r04's notices put together, the ship one of them
// adds to the Special pool (Baltimore μ) is drawn, and so is every other ship of its
// rarity: the ones the others feature took the whole rate.
func TestLocal_NoticeShips_Drawn(t *testing.T) {
	const notice, baltimoreMuse = 30872, 103251
	if !withRotationActive(t, rotationWith(t, 30858)) {
		return
	}
	if _, open := openActivity(notice, time.Now()); !open {
		t.Fatal("the notice of the pool is closed")
	}
	at := slices.IndexFunc(buildBanners[3], func(b buildBanner) bool { return b.activity == notice })
	if at < 0 {
		t.Fatal("the notice has no pool")
	}
	pool := buildBanners[3][at].pool
	if !slices.Contains(pool.candidates[shipTemplates[baltimoreMuse].Rarity], uint32(baltimoreMuse)) {
		t.Fatal("Baltimore μ isn't in the pool")
	}
	for _, own := range pool.rates {
		sum := 0.0
		for _, ship := range pool.featured[own.rarity] {
			sum += ship.rate
		}
		if left := own.rate - sum; len(pool.candidates[own.rarity]) > 0 && left < own.rate/20 {
			t.Errorf("rarity %d: %.2f%% of %.2f%% left to %d ships", own.rarity, left, own.rate, len(pool.candidates[own.rarity]))
		}
	}
}
