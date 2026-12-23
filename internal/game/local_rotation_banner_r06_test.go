//go:build !core

package game

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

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

// TestLocal_Banner_ShipsOfTheirOwnEvent: the banners of four events of before
// 2023-04 (Dreamwaker's Butterfly, Inverted Orthant, Khorovod of Dawn's Rime and
// Daedalian Hymn) draw the ships of their event at its rates [wiki EN, each
// event's Limited Construction Pool] and not another banner's of the pool, and
// 200 builds of the first give a Shinano, up to four ["Every 200 limited builds
// (up to four times), a guaranteed Shinano will be given to the player"]. What is
// compared is each ship's part of its rarity: a layer may raise the rarities.
func TestLocal_Banner_ShipsOfTheirOwnEvent(t *testing.T) {
	stats, err := gamedata.Table[shipStatisticsConfig]("ship_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	codes, err := gamedata.Table[nameCodeConfig]("name_code")
	if err != nil {
		t.Fatal(err)
	}
	official := map[uint32]float64{shipRarityUR: 1.2, shipRarityGold: 7, 4: 12} // and Elite
	banners := map[uint32]buildPool{}
	for _, list := range buildBanners {
		for _, banner := range list {
			banners[banner.activity] = banner.pool
		}
	}
	for activity, want := range map[uint32]map[string]float64{
		4455: {"Shinano": 1.2, "Suzutsuki": 2, "Kii": 0.5, "Chitose": 2.5, "Chiyoda": 2.5, "Kashino": 2.5},
		4569: {"Peter Strasser": 2, "Prinz Heinrich": 2, "U-37": 0.5, "Nürnberg": 2.5, "Weser": 2.5},
		4630: {"Kirov": 2, "Sovetskaya Belorussiya": 2, "Tallinn": 0.5, "Gremyashchy": 2.5, "Murmansk": 2.5},
		4722: {"Aquila": 2, "Vittorio Veneto": 2, "Duca degli Abruzzi": 0.5, "Libeccio": 2.5, "Maestrale": 2.5, "Nicoloso da Recco": 2.5},
	} {
		pool, loaded := banners[activity]
		if !loaded {
			t.Errorf("%d is not a loaded banner", activity)
			continue
		}
		got := map[string]float64{}
		for _, rarity := range pool.rates {
			for _, ship := range pool.featured[rarity.rarity] {
				rate := ship.rate / rarity.rate * official[rarity.rarity]
				got[buildShipName(stats[ship.template].Name, codes)] = math.Round(rate*1000) / 1000
			}
		}
		wanted := map[string]float64{}
		for name, rate := range want {
			wanted[buildShipName(name, codes)] = rate
		}
		if !maps.Equal(got, wanted) {
			t.Errorf("%d draws %v, its event had %v", activity, got, wanted)
		}
	}
	const shinano = 307081
	if row := activityBuildExchanges()[4455]; row.Request != 200 || row.Available != 4 || !slices.Equal(row.Ships, []uint32{shinano}) {
		t.Errorf("builds for a Shinano: %+v", row)
	}
}
