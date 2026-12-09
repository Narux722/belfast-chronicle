//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_TrustPagesOfOtherRotations (layer npc_trust.json): the Trust
// pages of r01, r02, r06, r09 and h04 ("Clear Main Campaign stages after
// Chapter 3 ... to earn Trust") pay on the campaign's boss from chapter 3 on
// while they are open; before they stayed at 0.
func TestLocal_TrustPagesOfOtherRotations(t *testing.T) {
	template := chapterTemplates[301]
	if template == nil || len(template.bosses) == 0 {
		t.Fatal("3-1 without a boss")
	}
	boss := template.bosses[0]
	pages := eventPages()
	for _, id := range []uint32{5321, 5885, 5362, 5909, 5986, 4742, 4726} {
		config := openTestActivity(t, id, activityTypePTBuff)
		pt := pages.pts[config.ConfigID].Pt
		drops := npcTrustDropsFor(npcTrustSettings(), template, boss, true, nil, nil, time.Now())
		if !slices.ContainsFunc(drops, func(d *protobuf.DROPINFO) bool { return d.GetId() == pt && d.GetNumber() > 0 }) {
			t.Errorf("page %d (PT %d): 3-1's boss gives %v", id, pt, drops)
		}
	}
}

// TestLocal_EventShopByItsItemsCoin (layer local_mapeventsall.go): the War
// Archives shops (1000002 to 1000122) have no config_client.pt_id; what they
// charge comes from their items (activity_shop_template), like the client's
// GetShopActivityByRes. With two shops in the group (r09: 1000082 and the
// villa's, 5967), local_event.shop was 0.
func TestLocal_EventShopByItsItemsCoin(t *testing.T) {
	pts := eventLinkPTs()
	for shop, coin := range map[uint32]uint32{1000082: 221011, 1000002: 221001, 5967: 66005, 50330: 607, 5245: 399} {
		if !slices.Contains(pts.shops[shop], coin) {
			t.Errorf("shop %d: charges %v, %d is missing", shop, pts.shops[shop], coin)
		}
	}
	if pts.pages[1000081] != 221011 {
		t.Errorf("page 1000081: PT %d", pts.pages[1000081])
	}
}
