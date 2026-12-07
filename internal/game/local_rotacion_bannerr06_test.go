//go:build !core

package game

import "testing"

// TestMotor_Banner_LightOfTheMartyrium:
// el banner de la UR de r06 (51037, pool 10) no tenía rate_tip propio y el
// servidor destacaba solo su UR; con el de la wiki EN destaca Alsace,
// Brennus y Fleuret (Béarn META va al 0.5%, sin up).
func TestMotor_Banner_LightOfTheMartyrium(t *testing.T) {
	var pool *buildPool
	for _, banners := range buildBanners {
		for i := range banners {
			if banners[i].activity == 51037 {
				pool = &banners[i].pool
			}
		}
	}
	if pool == nil {
		t.Fatal("51037 no es un banner cargado")
	}
	got := map[uint32]bool{}
	for _, ships := range pool.featured {
		for _, f := range ships {
			got[f.template] = true
		}
	}
	for _, id := range []uint32{805031, 803021, 901051} {
		if !got[id] {
			t.Errorf("%d no está entre las destacadas: %v", id, pool.featured)
		}
	}
}
