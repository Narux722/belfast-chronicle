//go:build !core

package game

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

// TestLocal_Build_NoticeShowsThePoolsRates: a notice that adds ships to a
// permanent pool without raising any (30878, the Special one, of r03) shows
// the rates the pool draws with, the ones its own tab shows without a notice.
func TestLocal_Build_NoticeShowsThePoolsRates(t *testing.T) {
	openTestActivity(t, 30878, activityTypeBuildRateUp)
	rows := ClientDerived(time.Now())["activity_template"]
	got, _ := rows[strconv.Itoa(30878)]["config_client.rate_tip"].([]string)
	if want := rateTipText(buildPools[3], shipNames()); len(got) == 0 || !slices.Equal(got, want) {
		t.Errorf("the notice shows %v, the pool draws %v", got, want)
	}
}
