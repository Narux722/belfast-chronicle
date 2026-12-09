//go:build !core

package game

import "testing"

// TestEngine_Banner_LightOfTheMartyrium: r06's UR banner (51037, pool 10) had
// no rate_tip of its own and the server featured only its UR; with the EN
// wiki's it features Alsace, Brennus and Fleuret (Béarn META goes to 0.5%,
// without up).
func TestEngine_Banner_LightOfTheMartyrium(t *testing.T) {
	var pool *buildPool
	for _, banners := range buildBanners {
		for i := range banners {
			if banners[i].activity == 51037 {
				pool = &banners[i].pool
			}
		}
	}
	if pool == nil {
		t.Fatal("51037 is not a loaded banner")
	}
	got := map[uint32]bool{}
	for _, ships := range pool.featured {
		for _, f := range ships {
			got[f.template] = true
		}
	}
	for _, id := range []uint32{805031, 803021, 901051} {
		if !got[id] {
			t.Errorf("%d is not among the featured ones: %v", id, pool.featured)
		}
	}
}
