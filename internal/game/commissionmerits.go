package game

// motor: Commission Merits (activity type 11, ACTIVITY_TYPE_EVENT).
// While one runs, every commission also yields the currency of the
// activity's shop (config_client.shopActID, a type 14 event shop):
//
//   - how many: one per 5 minutes of the commission's own time
//     (collection_template.collect_time), whatever fast timers do to the wait
//     [client: gametip commission_event_tip: "Every 5 minutes is worth 1
//     merit... completing a commission that takes 1 hour will award you with
//     12 Commission Merits"];
//   - which: the shop's first resource [client: eventfinishcommand.lua marks
//     the drop with the type and id of ShopsProxy:getActivityShopById(
//     shopActID):GetResList()[1] to show it first; collectioneventptpage.lua
//     shows that resource's count];
//   - a commission given up yields none [same text]: only handleFinishCommission
//     and the event commissions' finish call this.
//
// No request of its own: the page (CollectionEventPtPage) only reads the
// resource and leads to the shop and to the commissions.

import (
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeCommissionMerits = 11  // ACTIVITY_TYPE_EVENT
	commissionMeritSeconds       = 300 // "every 5 minutes is worth 1 merit"
)

// commissionMeritShops are the type 11 activities' shop currency: activity ->
// the drop (type and id) of one merit.
var commissionMeritShops = sync.OnceValue(func() map[uint32][2]uint32 {
	out := map[uint32][2]uint32{}
	activities, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		return out
	}
	goods, err := gamedata.Table[struct {
		Activity         uint32 `json:"activity"`
		ResourceCategory uint32 `json:"resource_category"`
		ResourceType     uint32 `json:"resource_type"`
	}]("activity_shop_template")
	if err != nil {
		return out
	}
	// a shop's first resource: its goods in id order (ActivityShop:GetResList)
	first := map[uint32]uint32{}
	for id, row := range goods {
		if row.ResourceType == 0 {
			continue
		}
		if prev, ok := first[row.Activity]; !ok || id < prev {
			first[row.Activity] = id
		}
	}
	for id, activity := range activities {
		if activity.Type != activityTypeCommissionMerits {
			continue
		}
		var client struct {
			ShopActID uint32 `json:"shopActID"`
		}
		if json.Unmarshal(activity.ConfigClient, &client) != nil || client.ShopActID == 0 {
			continue
		}
		if row, ok := goods[first[client.ShopActID]]; ok {
			out[id] = [2]uint32{row.ResourceCategory, row.ResourceType}
		}
	}
	return out
})

// commissionMerits are the merits a finished commission of collectTime
// seconds yields at now: none without a running type 11 activity, one drop
// per running activity in id order (the reply lists them as given).
func commissionMerits(collectTime uint32, now time.Time) []*protobuf.DROPINFO {
	count := collectTime / commissionMeritSeconds
	if count == 0 {
		return nil
	}
	var drops []*protobuf.DROPINFO
	shops := commissionMeritShops()
	for _, id := range slices.Sorted(maps.Keys(shops)) {
		merit := shops[id]
		if _, open := openActivity(id, now); !open {
			continue
		}
		drops = append(drops, &protobuf.DROPINFO{
			Type:   proto.Uint32(merit[0]),
			Id:     proto.Uint32(merit[1]),
			Number: proto.Uint32(count),
		})
	}
	return drops
}
