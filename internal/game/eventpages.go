package game

// Event pages (local): the activity types of the events running on the
// official calendar that belfast had no handler for. What the client sends
// (CS_11202) and what it does with the reply comes from the EN Lua
// (AzurLaneTools/AzurLaneLuaScripts); no official capture has any of them.
//
//   - ACTIVITY_TYPE_SKIN_FAKE_PACKAGE (131, Black Friday 2026's 50661, the
//     "Heartful Hospital Bundle"): ChargeActGiftLayer / ChargeActGiftMediator
//     send cmd 1 with the price (GiftActCommodity.CalcPrice: the skin shop
//     price, resource_num, of the config_data[1] skins not owned for good,
//     0 when all are owned) as costDrop. On result 0 the client takes the gems
//     itself (reducePlayerOwn), sets data1 1 and shows award_list
//     (ACTIVITY_SHOP_SHOW_AWARDS): here the skins it lacked and the
//     config_client drop (a Promise Ring).
//   - ACTIVITY_TYPE_SKIN_COUPON (68, 50666-50668): SkinCouponActivity, its
//     activity_event_shop_discount row (by activity id): data1 the coupons
//     got, data2 the ones used. SkinCoupunShoppingCommand sends cmd 1 with
//     arg1 the skin shop id; on result 0 the client adds the skin, takes
//     resource_num - discount_price gems itself and adds 1 to data2. The
//     coupons are virtual items (virtual_type 13, link_id the activity) that
//     Drop adds to data1; belfast keeps them as the virtual item
//     (grantDrops), so data1 is read from it.
//   - ACTIVITY_TYPE_SKIN_COUPON_COUNTING (124, 50664): PSSHei5DiscountPage.
//     data1 the coupons to claim, earned by buying one of the config_data[2]
//     rerun skins without a coupon or one of the config_data[1] lucky bags
//     (gametip SkinDiscountHelp_BlackFriday); cmd 1 claims them: award_list
//     holds config_client.item_id that many times, the client moves data1 to
//     data2.
//   - ACTIVITY_TYPE_TASK_POOL (86, the skin magazines 50662, 51412):
//     CorSkinMagazineTemplatePage reads every config_data task with
//     TaskProxy:getTaskVO and fails when one is missing; they are claimed
//     with CS_20005. Belfast accepts them at login and keeps the claimed ones
//     in SC_20001 (taskPoolTasks, called from tasks.go taskList); data1 is
//     how many were claimed (the page sets it itself).
//   - ACTIVITY_TYPE_LINK_COLLECT (103, 51302, 51410): CoreAwardTemplatePage
//     shows each activity_limit_item_guide row's count from
//     date1_key_value_list[1]; the client adds what drops itself
//     (PlayerConst.UpdateLinkActivity). Belfast sends what the commander
//     owns of each (linkCollectCounts).
//   - ACTIVITY_TYPE_SHOP_SELECTABLE (119, the META shop 7104): MetaShop,
//     the activity_shop_template rows of the activity, data1_list /
//     data2_list the goods bought and how many. MetaShoppingCommand sends
//     cmd 1, arg1 the goods, arg2 the count and kvargs1 the commodities
//     chosen ({id, times}); on result 0 the client counts the purchase, takes
//     the price itself and adds award_list.
//   - ACTIVITY_TYPE_PT_BUFF (74) / PT_BUFF_MARK2 (174, Veritas Academy's
//     51404): ActivityPtData over activity_event_pt[config_id]: data1 the PT
//     earned, data1_list the targets claimed. ActivityNewPtOPCommand sends
//     cmd 1 (one target, arg1), cmd 4 (every target up to arg1) and cmd 2
//     (data3 = number[1]). The PT of a type 8 row is a virtual item
//     (virtual_type 103) Drop adds to data1 (and to data4, what is left to
//     spend, for 174); belfast keeps it as the virtual item, so data1 is the
//     stored data1 (what was spent of it, see ptTotal) plus the item.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ActivityConst.ACTIVITY_TYPE_* of this file
const (
	activityTypeSkinCoupon         = 68
	activityTypeTaskPool           = 86
	activityTypeLinkCollect        = 103
	activityTypeShopSelectable     = 119
	activityTypeSkinCouponCounting = 124
	activityTypeSkinFakePackage    = 131
)

// key-value lists (commander_activity_key_values list_key) of this file's
// activities
const (
	// a SKIN_COUPON activity's skins bought with its coupon (item key the
	// shop id), not sent: the "bought without a coupon" of the counting
	couponBoughtList = 1
	// a SKIN_COUPON_COUNTING activity's lucky bags bought (item key the pay
	// id), not sent (CountCouponPack)
	couponPackList = 2
	// a SHOP_SELECTABLE activity's goods bought (item key the goods id),
	// sent as data1_list / data2_list
	selectableBoughtList = 1
)

// activity_event_shop_discount row (SkinCouponActivity.dataConfig)
type skinDiscount struct {
	ItemID        uint32   `json:"item_id"`
	DiscountPrice uint32   `json:"discount_price"`
	MaxCount      uint32   `json:"max_count"`
	ShopList      []uint32 `json:"shop_list"`
}

// activity_shop_template row of a SHOP_SELECTABLE activity
// (ActivitySelectableCommodity)
type selectableGoods struct {
	Activity         uint32          `json:"activity"`
	CommodityType    uint32          `json:"commodity_type"`
	CommodityID      uint32          `json:"commodity_id"`
	CommodityIDList  json.RawMessage `json:"commodity_id_list"` // "" or the ids to choose from
	Num              uint32          `json:"num"`
	NumLimit         uint32          `json:"num_limit"`
	ResourceCategory uint32          `json:"resource_category"`
	ResourceType     uint32          `json:"resource_type"`
	ResourceNum      uint32          `json:"resource_num"`
	LimitArgs        json.RawMessage `json:"limit_args"`
}

type eventActivityTemplate struct {
	Type         uint32          `json:"type"`
	ConfigClient json.RawMessage `json:"config_client"`
}

// event shop and avatar frame activities (eventpt.go)
const (
	activityTypeEventShop = 14 // ACTIVITY_TYPE_SHOP: the event's currency shop
	// motor: ACTIVITY_TYPE_SHOP_PROGRESS_REWARD, the amusement
	// park's shop (4606): the same purchase (cmd 1, data1_list and
	// data2_list) [cliente: activityshopwithprogressrewardcommand.lua]. Its
	// prizes by goods bought (cmd 2) come from gameset
	// activity_lottery_rewards, which the client 9.3.397 doesn't have: the
	// page shows none and never asks
	activityTypeShopProgress = 77
	activityTypePTOther      = 87 // ACTIVITY_TYPE_PT_OTHER: an avatar frame earned by points
)

// isEventPageOperation tells whether handleActivityOperation sends a
// CS_11202 of this activity type to eventPageOperation.
func isEventPageOperation(kind uint32) bool {
	switch kind {
	case activityTypeSkinFakePackage, activityTypeSkinCoupon, activityTypeSkinCouponCounting,
		activityTypeShopSelectable, activityTypePTBuff, activityTypePTBuffMark2,
		activityTypeEventShop, activityTypePTOther,
		activityTypeShopProgress,    // motor: the amusement park's shop
		activityTypeRandomDailyTask: // motor: randomdaily.go
		return true
	}
	return false
}

var (
	errEventPageData     error = refusal{"no config row for the activity", resultFailed}
	errEventPageCmd      error = refusal{"cmd not handled for this activity type", resultFailed}
	errFakePackBought    error = refusal{"bundle already bought", resultFailed}
	errNoCoupon          error = refusal{"no coupon left", resultFailed}
	errCouponShop        error = refusal{"not a skin the coupon is for", resultFailed}
	errSkinOwned         error = refusal{"skin already owned", resultFailed}
	errNothingToClaim    error = refusal{"nothing to claim", resultFailed}
	errGoodsLimit        error = refusal{"purchase limit reached", resultFailed}
	errGoodsLocked       error = refusal{"goods locked by its limit_args", resultFailed}
	errGoodsChoice       error = refusal{"chosen commodities don't match the goods", resultFailed}
	errPtTarget          error = refusal{"not a PT target", resultFailed}
	errPtNotReached      error = refusal{"PT target not reached", resultFailed}
	errPtClaimed         error = refusal{"PT target already claimed", resultFailed}
	errActivityNotOpen   error = refusal{"activity not running", resultActivityEnded}
	errActivityUnhandled error = refusal{"no handler for this activity type / cmd", resultFailed}
)

// resultActivityEnded answers an operation on an activity that ended: the
// client shows "common_activity_end" for 3 and 4 (error_message 3 is "Time
// Out.") [cliente: controller/command/activity/activityoperationcommand.lua,
// callback de 11203].
const resultActivityEnded = 3

// logActivityRefusal logs a refused CS_11202 with everything it asked: the
// client only shows "activity_op_error" (local, to tell which page sent it).
func logActivityRefusal(req *protobuf.CS_11202, config activityConfig, open bool, err error) {
	var kv []string
	for _, entry := range req.GetKvargs1() {
		kv = append(kv, fmt.Sprintf("%d:%d", entry.GetKey(), entry.GetValue()))
	}
	logger.WithFields("Activity",
		logger.FieldValue("act_id", req.GetActivityId()),
		logger.FieldValue("type", config.Type),
		logger.FieldValue("open", open),
		logger.FieldValue("cmd", req.GetCmd()),
		logger.FieldValue("arg1", req.GetArg1()),
		logger.FieldValue("arg2", req.GetArg2()),
		logger.FieldValue("arg3", req.GetArg3()),
		logger.FieldValue("arg_list", fmt.Sprint(req.GetArgList())),
		logger.FieldValue("kvargs1", "["+strings.Join(kv, " ")+"]"),
	).Warn("activity op refused: " + err.Error())
}

// configDataLists reads a config_data of lists ([[...], ...] or [[...], id]):
// each element's ids.
func configDataLists(raw json.RawMessage) [][]uint32 {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	lists := make([][]uint32, len(parts))
	for i, part := range parts {
		lists[i] = gamedata.IDs(part)
	}
	return lists
}

// ownsSkinForGood is ShipSkinProxy:hasNonLimitSkin.
func ownsSkinForGood(owned map[uint32]int64, id uint32) bool {
	end, ok := owned[id]
	return ok && end == 0
}

// skinCoupons are the coupons a SKIN_COUPON activity has: data1 (0 unless
// set by hand) plus its coupon virtual item, which grantDrops keeps.
func skinCoupons(ctx context.Context, q *db.Queries, commanderID uint32, state db.CommanderActivity, discount skinDiscount) (uint32, error) {
	held, err := q.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: commanderID, ItemID: discount.ItemID})
	if errors.Is(err, sql.ErrNoRows) {
		held, err = 0, nil
	}
	return state.Data1 + held, err
}

// couponsEarned are the coupons a SKIN_COUPON_COUNTING activity gave so far:
// one per config_data[2] skin bought in the skin shop without a coupon (its
// TaskSubBuySkin counter less the coupon purchases) and one per lucky bag
// counted by CountCouponPack.
func couponsEarned(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11) (uint32, error) {
	lists := configDataLists(config.ConfigData)
	if len(lists) < 2 {
		return 0, nil
	}
	counters, err := listTaskCounters(ctx, q, commanderID)
	if err != nil {
		return 0, err
	}
	withCoupon := map[uint32]uint32{}
	for id, byList := range keyValues {
		if activityConfigs[id].Type != activityTypeSkinCoupon {
			continue
		}
		for _, entry := range byList[couponBoughtList] {
			withCoupon[entry.GetKey()] += entry.GetValue()
		}
	}
	earned := uint32(0)
	for _, shop := range lists[1] {
		bought := counters[taskCounterKey{TaskSubBuySkin, shop}]
		earned += bought - min(bought, withCoupon[shop])
	}
	for _, entry := range keyValues[config.ID][couponPackList] {
		earned += entry.GetValue()
	}
	return earned, nil
}

// CountCouponPack counts a real-money pack purchase for the running
// SKIN_COUPON_COUNTING activities that list it (config_data[1], Black
// Friday's lucky bags 172 and 177): each purchase earns one coupon to claim.
// It tells whether one counted it. To call from the purchase's transaction
// (not wired yet).
func (tx *Tx) CountCouponPack(payID uint32) (bool, error) {
	counted := false
	for _, config := range openActivities(time.Now()) {
		if config.Type != activityTypeSkinCouponCounting {
			continue
		}
		lists := configDataLists(config.ConfigData)
		if len(lists) == 0 || !slices.Contains(lists[0], payID) {
			continue
		}
		if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: couponPackList, ItemKey: payID, Value: 1}); err != nil {
			return counted, err
		}
		counted = true
	}
	return counted, nil
}

// limit_args kinds of activity_shop_template (ShopArgs.LIMIT_ARGS_*)
const (
	goodsLimitMetaShip  = 1 // own the META ship of the group
	goodsLimitSaleStart = 2 // on sale from the date
)

// goodsUnlocked checks an activity_shop_template row's limit_args
// (ActivityCommodity:CheckArgLimit): owning the META ship of a group,
// the sale start, not owning a ship of the group ("uniqueship").
func (tx *Tx) goodsUnlocked(raw json.RawMessage, now time.Time) (bool, error) {
	var limits [][]json.RawMessage
	if json.Unmarshal(raw, &limits) != nil || len(limits) == 0 {
		return true, nil
	}
	var groups map[uint32]bool
	ownsGroup := func(group uint32) (bool, error) {
		if groups == nil {
			ships, err := tx.ListShipsByCommander(tx.ctx, tx.commanderID)
			if err != nil {
				return false, err
			}
			groups = map[uint32]bool{}
			for _, ship := range ships {
				groups[shipGroup(ship.TemplateID)] = true
			}
		}
		return groups[group], nil
	}
	for _, limit := range limits {
		if len(limit) < 2 {
			continue
		}
		var name string
		var kind uint32
		switch {
		case json.Unmarshal(limit[0], &name) == nil && name == "uniqueship":
			var group uint32
			if json.Unmarshal(limit[1], &group) != nil {
				continue
			}
			owns, err := ownsGroup(group)
			if err != nil || owns {
				return false, err
			}
		case json.Unmarshal(limit[0], &kind) == nil && kind == goodsLimitMetaShip:
			var group uint32
			if json.Unmarshal(limit[1], &group) != nil {
				continue
			}
			owns, err := ownsGroup(group)
			if err != nil || !owns {
				return false, err
			}
		case kind == goodsLimitSaleStart:
			var start [][]int
			if json.Unmarshal(limit[1], &start) != nil || len(start) < 2 || len(start[0]) < 3 || len(start[1]) < 3 {
				continue
			}
			at := time.Date(start[0][0], time.Month(start[0][1]), start[0][2], start[1][0], start[1][1], start[1][2], 0, gamedata.Zone())
			if now.Before(at) {
				return false, nil
			}
		}
	}
	return true, nil
}

// selectableBought are the SHOP_SELECTABLE goods the commander bought and
// how many, from the activity's key-value list.
func selectableBought(keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11, activityID uint32) map[uint32]uint32 {
	bought := map[uint32]uint32{}
	for _, entry := range keyValues[activityID][selectableBoughtList] {
		bought[entry.GetKey()] += entry.GetValue()
	}
	return bought
}

// taskPoolTaskIDs are the tasks of the TASK_POOL activities running at now
// (the skin magazines).
func taskPoolTaskIDs(now time.Time) []uint32 {
	var ids []uint32
	for _, config := range openActivities(now) {
		if config.Type == activityTypeTaskPool {
			ids = append(ids, gamedata.IDs(config.ConfigData)...)
		}
	}
	return ids
}

// taskPoolTasks gives the commander the running skin magazines' tasks (all
// of them: the page reads each, CorSkinMagazineTemplatePage, and lets one be
// claimed per config_id a day itself) and returns them, for taskList to
// keep the claimed ones in SC_20001 (TaskProxy:getTaskVO finds them there).
func taskPoolTasks(ctx context.Context, q *db.Queries, commanderID uint32, now time.Time) (map[uint32]bool, error) {
	ids := taskPoolTaskIDs(now)
	if len(ids) == 0 {
		return nil, nil
	}
	if _, err := acceptTasks(ctx, q, commanderID, ids, uint32(now.Unix())); err != nil {
		return nil, err
	}
	kept := make(map[uint32]bool, len(ids))
	for _, id := range ids {
		kept[id] = true
	}
	return kept, nil
}

