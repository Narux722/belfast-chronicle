//go:build !core

package game

import (
	"strconv"
	"testing"
	"time"
)

// TestLocal_BannerOwnUR_GameToldRateTip: with the game's own construction
// rates, an open banner the server features its own UR on still gets its
// rate_tip in the game's tables (it names the featured ship the server
// draws); the other banners keep the game's text.
func TestLocal_BannerOwnUR_GameToldRateTip(t *testing.T) {
	withValue(t, &buildRateTargets, map[uint32]float64(nil))
	now := time.Now()
	var open []uint32
	for _, banners := range buildBanners {
		for _, banner := range banners {
			// a notice of a permanent pool gets the pool's rates anyway (noticeRates)
			if config, ok := openActivity(banner.activity, now); ok && config.Type != activityTypeBuildRateUp {
				open = append(open, banner.activity)
			}
		}
	}
	if len(open) < 2 {
		t.Skip("fewer than two open banners in the active rotation")
	}
	own, other := open[0], open[1]
	bannerOwnFeatured.Lock()
	before := bannerOwnFeatured.activities[own]
	bannerOwnFeatured.activities[own] = true
	bannerOwnFeatured.Unlock()
	t.Cleanup(func() {
		bannerOwnFeatured.Lock()
		bannerOwnFeatured.activities[own] = before
		bannerOwnFeatured.Unlock()
	})
	rows := ClientDerived(now)["activity_template"]
	if rows[strconv.FormatUint(uint64(own), 10)]["config_client.rate_tip"] == nil {
		t.Errorf("banner %d features its own UR and the game gets no rate_tip", own)
	}
	if !featuresOwnUR(other) && rows[strconv.FormatUint(uint64(other), 10)]["config_client.rate_tip"] != nil {
		t.Errorf("banner %d got a rate_tip with the game's rates", other)
	}
}
