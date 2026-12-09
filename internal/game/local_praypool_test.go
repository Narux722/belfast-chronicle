//go:build !core

package game

// The client-tables layer.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_ClientTables_PrayPool: with a Wishing Well open, client-tables
// points activity_const.ACTIVITY_PRAY_POOL to that activity (game 9.3.397
// only opens 51151, which no table has); without one, it does not touch the
// row.
func TestLocal_ClientTables_PrayPool(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	row := func() any {
		return ClientDerived(now)["activity_const"]["ACTIVITY_PRAY_POOL"]["act_id"]
	}
	if openPrayActivity(now) == 0 && row() != nil {
		t.Errorf("without a Wishing Well open, ACTIVITY_PRAY_POOL = %v", row())
	}
	const act = 30409
	// the other Wishing Wells the active rotation has open (5010 in the
	// chronological line), closed while the test lasts
	for id, config := range activityConfigs {
		if config.Type == activityTypeBuildPray && id != act {
			closed := config
			closed.Time = gamedata.Window{}
			activityConfigs[id] = closed
			defer func() { activityConfigs[id] = config }()
		}
	}
	old := activityConfigs[act]
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildPray, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = old }()
	if got := row(); got != uint32(act) {
		t.Errorf("with 30409 open, ACTIVITY_PRAY_POOL = %v", got)
	}
}
