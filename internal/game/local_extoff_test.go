//go:build !core

package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_DailyRaids_OffLeavesTheRewards: with daily_raids.json off, each battle
// of a repeated Quick Battle keeps its rewards. They came as one all the same.
func TestLocal_DailyRaids_OffLeavesTheRewards(t *testing.T) {
	was := dailyRaidsPlus.Enabled
	t.Cleanup(func() { dailyRaidsPlus.Enabled = was })
	list := func() []*protobuf.QUICK_REWARD {
		drop := []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeResource), Id: proto.Uint32(ResourceGold), Number: proto.Uint32(1)}}
		return dailyQuickRewardsExt([]*protobuf.QUICK_REWARD{{DropList: drop}, {DropList: drop}})
	}
	dailyRaidsPlus.Enabled = false
	if got := list(); len(got) != 2 || len(got[1].GetDropList()) != 1 {
		t.Errorf("off: %v", got)
	}
	dailyRaidsPlus.Enabled = true
	if got := list(); len(got) != 2 || len(got[1].GetDropList()) != 0 || got[0].GetDropList()[0].GetNumber() != 2 {
		t.Errorf("on: %v", got)
	}
}
