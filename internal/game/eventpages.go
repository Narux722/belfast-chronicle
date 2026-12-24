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
//     (PlayerConst.UpdateLinkActivity, on every drop and on the furniture
//     bought). Belfast counts the same (countCollected) and sends that, or what
//     the commander owns of it if it is more (linkCollectCounts).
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
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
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
	// id), not sent, and those of a page of outfits bought (CountCouponPack)
	couponPackList = 2
	// a SKIN_COUPON_COUNTING activity's outfits bought at full price while it runs (item
	// key the shop id; 0, the coupons claimed before they were counted here), not sent
	couponSkinList = 3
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

// activity_limit_item_guide row: an item a LINK_COLLECT page counts
type limitItemGuide struct {
	ID       uint32 `json:"id"`
	Activity uint32 `json:"activity"`
	Type     uint32 `json:"type"`
	DropID   uint32 `json:"drop_id"`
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

// activity_event_pt row as ActivityPtData reads it
type eventPtRow struct {
	Pt         uint32          `json:"pt"`
	Type       uint32          `json:"type"` // 8 / 9: the PT is a virtual item
	Target     []uint32        `json:"target"`
	DropClient [][]uint32      `json:"drop_client"`
	DayUnlock  json.RawMessage `json:"day_unlock"`
	// motor: the idol training's buffs (ptbuffs.go, M2)
	BuffGroup   json.RawMessage `json:"buff_group"`
	TargetBuff  json.RawMessage `json:"target_buff"`
	DropDisplay json.RawMessage `json:"drop_display"`
	BuffTime    json.RawMessage `json:"buff_time"`
	// the lucky bags that count on a page of outfits bought (outfitBags)
	ConvertPay json.RawMessage `json:"convert_pay"`
}

type eventActivityTemplate struct {
	Type         uint32          `json:"type"`
	ConfigClient json.RawMessage `json:"config_client"`
}

// eventPageTables are the tables of this file, read on first use. The
// discount and guide tables are optional (gamedata.Feature): belfast's data
// had neither, data/EN/ShareCfg has them converted from the client Lua.
type eventPageTables struct {
	clients   map[uint32]json.RawMessage // config_client of this file's activities
	finals    map[uint32]uint32          // config_client.task_id: the mission an event's story ends with
	discounts map[uint32]skinDiscount
	guides    map[uint32][]limitItemGuide    // by activity
	collected map[[2]uint32][]limitItemGuide // by what they ask for
	skinShops map[uint32]uint32              // ship_skin_template shop_id
	goods     map[uint32]selectableGoods     // of the SHOP_SELECTABLE activities (and the event shops, 14)
	pts       map[uint32]eventPtRow
	frames    map[uint32]avatarFrame // activity_event_avatarframe (PT_OTHER, 87)
}

// event shop and avatar frame activities (eventpt.go)
const (
	activityTypeEventShop = 14 // ACTIVITY_TYPE_SHOP: the event's currency shop
	// motor: ACTIVITY_TYPE_SHOP_PROGRESS_REWARD, the amusement
	// park's shop (4606): the same purchase (cmd 1, data1_list and
	// data2_list) [client: activityshopwithprogressrewardcommand.lua]. Its
	// prizes by goods bought (cmd 2) come from gameset
	// activity_lottery_rewards, which the client 9.3.397 doesn't have: the
	// page shows none and never asks
	activityTypeShopProgress = 77
	activityTypePTOther      = 87 // ACTIVITY_TYPE_PT_OTHER: an avatar frame earned by points
)

// avatarFrame is an activity_event_avatarframe row (FrameReTemplatePage):
// the points to reach, the frame it gives and the tasks that give the
// points (avatarframetasks.go).
type avatarFrame struct {
	Target    uint32           `json:"target"`
	IconFrame uint32           `json:"icon_frame"`
	TaskLevel []frameLevelTask `json:"task_level"`
	TaskShip  [][]uint32       `json:"task_ship"`
}

var eventPageData = sync.OnceValues(func() (*eventPageTables, error) {
	tables := &eventPageTables{clients: map[uint32]json.RawMessage{}, finals: map[uint32]uint32{}, guides: map[uint32][]limitItemGuide{}, collected: map[[2]uint32][]limitItemGuide{}, goods: map[uint32]selectableGoods{}}
	var templates map[uint32]eventActivityTemplate
	var skins map[uint32]struct {
		ShopID uint32 `json:"shop_id"`
	}
	var goods map[uint32]selectableGoods
	err := gamedata.LoadAll(
		gamedata.Load("activity_template", &templates),
		gamedata.Load("ship_skin_template", &skins),
		gamedata.Load("activity_shop_template", &goods),
		gamedata.Load("activity_event_pt", &tables.pts),
	)
	if err != nil {
		return nil, err
	}
	selectable := map[uint32]bool{}
	for id, row := range templates {
		// config_client is an object only where the page has options of its own
		var page struct {
			TaskID uint32 `json:"task_id"`
		}
		if json.Unmarshal(row.ConfigClient, &page) == nil && page.TaskID != 0 {
			tables.finals[id] = page.TaskID
		}
		switch row.Type {
		case activityTypeSkinFakePackage, activityTypeSkinCouponCounting:
			tables.clients[id] = row.ConfigClient
		case activityTypeShopSelectable, activityTypeEventShop, activityTypeShopProgress:
			selectable[id] = true
		}
	}
	tables.skinShops = make(map[uint32]uint32, len(skins))
	for id, row := range skins {
		if row.ShopID > 0 {
			tables.skinShops[id] = row.ShopID
		}
	}
	for id, row := range goods {
		if selectable[row.Activity] {
			tables.goods[id] = row
		}
	}
	if _, err := gamedata.Feature(gamedata.Load("activity_event_shop_discount", &tables.discounts)); err != nil {
		return nil, err
	}
	if _, err := gamedata.Feature(gamedata.Load("activity_event_avatarframe", &tables.frames)); err != nil {
		return nil, err
	}
	var guides map[uint32]limitItemGuide
	if _, err := gamedata.Feature(gamedata.Load("activity_limit_item_guide", &guides)); err != nil {
		return nil, err
	}
	for _, guide := range guides {
		tables.guides[guide.Activity] = append(tables.guides[guide.Activity], guide)
		tables.collected[[2]uint32{guide.Type, guide.DropID}] = append(tables.collected[[2]uint32{guide.Type, guide.DropID}], guide)
	}
	for id := range tables.guides {
		slices.SortFunc(tables.guides[id], func(a, b limitItemGuide) int { return int(a.ID) - int(b.ID) })
	}
	return tables, nil
})

// eventPages is eventPageData, nil (logged) when it can't be read.
func eventPages() *eventPageTables {
	tables, err := eventPageData()
	if err != nil {
		logger.WithFields("EventPages").Warn(err.Error())
		return nil
	}
	return tables
}

// isEventPageOperation tells whether handleActivityOperation sends a
// CS_11202 of this activity type to eventPageOperation.
func isEventPageOperation(kind uint32) bool {
	switch kind {
	case activityTypeSkinFakePackage, activityTypeSkinCoupon, activityTypeSkinCouponCounting,
		activityTypeShopSelectable, activityTypePTBuff, activityTypePTBuffMark2,
		activityTypePizzaPT, // ptpicks.go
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
// Out.") [client: controller/command/activity/activityoperationcommand.lua,
// callback de 11203].
const resultActivityEnded = 3

// eventPageOperation answers the CS_11202 of this file's activity types.
func (game *Game) eventPageOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	now := time.Now()
	var what string
	err := game.tx(context.Background(), client, func(tx *Tx) (err error) {
		if eventPages() == nil {
			return errEventPageData
		}
		switch config.Type {
		case activityTypeSkinFakePackage:
			reply.AwardList, what, err = tx.buyFakePackage(config, req.GetCmd(), now)
		case activityTypeSkinCoupon:
			what, err = tx.buyWithSkinCoupon(config, req.GetCmd(), req.GetArg1(), now)
		case activityTypeSkinCouponCounting:
			reply.AwardList, err = tx.claimSkinCoupons(config, req.GetCmd(), now)
		case activityTypeShopSelectable, activityTypeEventShop, activityTypeShopProgress:
			reply.AwardList, err = tx.buySelectableGoods(config, req, now)
		case activityTypePTOther:
			reply.AwardList, err = tx.claimAvatarFrame(config, req.GetCmd())
		case activityTypeRandomDailyTask: // motor: randomdaily.go
			what, err = tx.drawRandomDailies(config, req.GetCmd(), now)
		default:
			reply.AwardList, reply.Number, err = tx.ptOperation(config, req.GetCmd(), req.GetArg1(), req.GetArg2(), now)
		}
		return err
	})
	if refused(err) {
		logActivityRefusal(req, config, true, err)
		return client.Send(&protobuf.SC_11203{Result: result(err)})
	}
	if err != nil {
		return err
	}
	fields := []logger.Field{logger.FieldValue("act_id", config.ID), logger.FieldValue("type", config.Type), logger.FieldValue("cmd", req.GetCmd()), logger.FieldValue("arg1", req.GetArg1()), logger.FieldValue("awards", len(reply.AwardList))}
	if what != "" {
		fields = append(fields, logger.FieldValue("what", what))
	}
	logger.WithFields("EventPages", fields...).Info("activity op done")
	return client.Send(reply)
}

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

// buyFakePackage buys a SKIN_FAKE_PACKAGE bundle (cmd 1, once): the
// config_data[1] skins not owned for good, at their skin shop price, plus
// the config_client drop. It returns the drops and what it charged.
func (tx *Tx) buyFakePackage(config activityConfig, cmd uint32, now time.Time) ([]*protobuf.DROPINFO, string, error) {
	if cmd != 1 {
		return nil, "", errEventPageCmd
	}
	tables := eventPages()
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, "", err
	}
	if state.Data1 >= 1 {
		return nil, "", errFakePackBought
	}
	owned, err := ownedSkins(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return nil, "", err
	}
	lists := configDataLists(config.ConfigData)
	if len(lists) == 0 {
		return nil, "", errEventPageData
	}
	var drops []*protobuf.DROPINFO
	price, resource := uint32(0), uint32(ResourceFreeGem)
	for _, skin := range lists[0] {
		goods, ok := shopTemplate[tables.skinShops[skin]]
		if !ok {
			return nil, "", errEventPageData
		}
		if ownsSkinForGood(owned, skin) {
			continue
		}
		price += uint32(max(goods.ResourceNum, 0))
		resource = goods.ResourceType
		drops = append(drops, dropInfo(dropTypeSkin, skin, 1))
	}
	var client struct {
		Drop []uint32 `json:"drop"`
	}
	if json.Unmarshal(tables.clients[config.ID], &client) == nil && len(client.Drop) >= 3 {
		drops = mergeDrop(drops, client.Drop[0], client.Drop[1], client.Drop[2])
	}
	if err := tx.SpendShopResource(resource, price); err != nil {
		return nil, "", err
	}
	if err := tx.grantDrops(drops); err != nil {
		return nil, "", err
	}
	state.Data1 = 1
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, "", err
	}
	return drops, fmt.Sprintf("%d gems (resource %d)", price, resource), nil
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

// buyWithSkinCoupon buys a skin with a coupon (cmd 1, arg1 the skin shop
// id): resource_num less the coupon's discount, one coupon used.
func (tx *Tx) buyWithSkinCoupon(config activityConfig, cmd, shopID uint32, now time.Time) (string, error) {
	if cmd != 1 {
		return "", errEventPageCmd
	}
	discount, ok := eventPages().discounts[config.ID]
	if !ok {
		return "", errEventPageData
	}
	goods, ok := shopTemplate[shopID]
	if !ok || !slices.Contains(discount.ShopList, shopID) || goods.Genre != genreSkinShop {
		return "", errCouponShop
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return "", err
	}
	coupons, err := skinCoupons(tx.ctx, tx.Queries, tx.commanderID, state, discount)
	if err != nil {
		return "", err
	}
	if coupons <= state.Data2 {
		return "", errNoCoupon
	}
	owned, err := ownedSkins(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return "", err
	}
	if ownsSkinForGood(owned, goods.target) {
		return "", errSkinOwned
	}
	price := uint32(max(goods.ResourceNum-int64(discount.DiscountPrice), 0))
	if err := tx.SpendShopResource(goods.ResourceType, price); err != nil {
		return "", err
	}
	if err := tx.AddSkin(goods.target); err != nil {
		return "", err
	}
	// a skin shop purchase as any other
	if err := tx.outfitBought(shopID, true, now); err != nil {
		return "", err
	}
	state.Data2++
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return "", err
	}
	err = tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: couponBoughtList, ItemKey: shopID, Value: 1})
	return fmt.Sprintf("skin %d for %d gems", goods.target, price), err
}

// ptCountOutfits is activity_event_pt's type of a page that counts outfits
// bought: Akashi's Fire Sale, Black Friday's (30853 of 2022, 5081 of 2023), whose
// config_data are the outfits that count (shop_template ids). "Each purchase of
// Black Friday Limited Rerun Outfits will unlock one tier of rewards, up to six
// tiers" (EN notice of 2023-11-16). The client adds nothing to it by itself.
const ptCountOutfits = 5

// outfitPages are the open pages that count outfits bought.
func outfitPages(now time.Time) []activityConfig {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	return slices.DeleteFunc(openActivities(now), func(config activityConfig) bool {
		return !isPTPage(config.Type) || tables.pts[config.ConfigID].Type != ptCountOutfits
	})
}

// outfitBags are the lucky bags that count as outfits on a page, and as how
// many: the page's convert_pay, {pay id, outfits}. "Buying the Black Friday Lucky
// Bag (2024) or Live2D Surprise Lucky Bag (2024) will count as the purchase of one
// rerun outfit" (EN notice of 2024-11-14, 153 and 154; the ones of 2022 and 2023
// say the same of their bag, 139 and 145).
func outfitBags(page activityConfig) map[uint32]uint32 {
	var pairs [][]uint32
	if json.Unmarshal(eventPages().pts[page.ConfigID].ConvertPay, &pairs) != nil {
		return nil // "" in the pages without any
	}
	bags := map[uint32]uint32{}
	for _, pair := range pairs {
		if len(pair) == 2 {
			bags[pair[0]] = pair[1]
		}
	}
	return bags
}

// outfitVouchers are the skin vouchers that count as an outfit, by page: the
// activity of the voucher (usage_arg). "Using this voucher to redeem one skin will
// count as the purchase of one rerun outfit in the Black Friday Akashi's Fire Sale
// event" (EN notice of 2024-11-14, Static Skin Voucher (2024)); the one of 2023
// says nothing of its own.
var outfitVouchers = map[uint32]uint32{5653: 5654}

// outfitBought counts an outfit bought in the skin shop, with a coupon or not:
// the missions ("Purchase a total of 3 skins from the Skin Shop", target_id the
// shop ids), the pages that count them, and the coupons a full price one earns.
func (tx *Tx) outfitBought(shop uint32, withCoupon bool, now time.Time) error {
	tx.event(TaskEvent{SubType: TaskSubBuySkin, Target: shop, Count: 1})
	for _, config := range openActivities(now) {
		if withCoupon || config.Type != activityTypeSkinCouponCounting {
			continue
		}
		if lists := configDataLists(config.ConfigData); len(lists) > 1 && slices.Contains(lists[1], shop) {
			if err := tx.countCouponSkin(config, shop); err != nil {
				return err
			}
			if err := tx.tellKept(config, now); err != nil {
				return err
			}
		}
	}
	return tx.countOutfit(now, func(page activityConfig) bool { return slices.Contains(gamedata.IDs(page.ConfigData), shop) })
}

// outfitRedeemed counts the skin a voucher gave where it counts as bought.
func (tx *Tx) outfitRedeemed(voucher uint32, now time.Time) error {
	return tx.countOutfit(now, func(page activityConfig) bool { return voucher != 0 && outfitVouchers[page.ID] == voucher })
}

// countOutfit adds one to the open pages that count outfits bought and take it.
func (tx *Tx) countOutfit(now time.Time, takes func(page activityConfig) bool) error {
	for _, page := range outfitPages(now) {
		if !takes(page) {
			continue
		}
		state, err := tx.addOutfits(page, 1)
		if err != nil {
			return err
		}
		if err := tx.tellActivity(page, state, now); err != nil {
			return err
		}
	}
	return nil
}

// addOutfits adds n to what a page counts.
func (tx *Tx) addOutfits(page activityConfig, n uint32) (db.CommanderActivity, error) {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, page)
	if err != nil {
		return state, err
	}
	state.Data1 += n
	return state, tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// countBags adds a lucky bag bought n times to a page that takes it, and keeps
// how many of it the page counted.
func (tx *Tx) countBags(page activityConfig, payID, n uint32) (db.CommanderActivity, error) {
	if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: page.ID, ListKey: couponPackList, ItemKey: payID, Value: n}); err != nil {
		return db.CommanderActivity{}, err
	}
	return tx.addOutfits(page, n*outfitBags(page)[payID])
}

// tellKept is tellActivity with the state as it is kept.
func (tx *Tx) tellKept(config activityConfig, now time.Time) error {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	return tx.tellActivity(config, state, now)
}

// countCouponSkin counts an outfit bought at its full price for the activity's coupons.
func (tx *Tx) countCouponSkin(config activityConfig, shop uint32) error {
	kept, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, couponSkinList)
	if err != nil {
		return err
	}
	if len(kept) == 0 { // the first one: with the ones claimed before
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		keyValues, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, couponSkinList, 0, couponsEarned(config, state, keyValues)-couponBags(config, keyValues)); err != nil {
			return err
		}
	}
	return tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: couponSkinList, ItemKey: shop, Value: 1})
}

// couponBags are the coupons of the lucky bags a SKIN_COUPON_COUNTING activity counted.
func couponBags(config activityConfig, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11) uint32 {
	bags := uint32(0)
	for _, entry := range keyValues[config.ID][couponPackList] {
		bags += entry.GetValue()
	}
	return bags
}

// couponsEarned are the coupons a SKIN_COUPON_COUNTING activity gave so far: one per
// config_data[2] skin bought in the skin shop without a coupon while it runs, and one per
// lucky bag counted by CountCouponPack. The outfits of before the event, or of another
// one with the same list, give none.
func couponsEarned(config activityConfig, state db.CommanderActivity, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11) uint32 {
	bags := couponBags(config, keyValues)
	kept := keyValues[config.ID][couponSkinList]
	if len(kept) == 0 { // none counted here: the ones claimed, which data2 has
		return max(bags, state.Data2)
	}
	earned := bags
	for _, entry := range kept {
		earned += entry.GetValue()
	}
	return earned
}

// claimSkinCoupons claims a SKIN_COUPON_COUNTING activity's coupons (cmd 1):
// config_client.item_id once per coupon earned and not claimed (data2 the
// ones claimed).
func (tx *Tx) claimSkinCoupons(config activityConfig, cmd uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	if cmd != 1 {
		return nil, errEventPageCmd
	}
	var client struct {
		ItemID uint32 `json:"item_id"`
	}
	if json.Unmarshal(eventPages().clients[config.ID], &client) != nil || client.ItemID == 0 {
		return nil, errEventPageData
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	keyValues, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	earned := couponsEarned(config, state, keyValues)
	if earned <= state.Data2 {
		return nil, errNothingToClaim
	}
	drops := []*protobuf.DROPINFO{dropInfo(dropTypeVItem, client.ItemID, earned-state.Data2)}
	if err := tx.grantDrops(drops); err != nil {
		return nil, err
	}
	state.Data1, state.Data2 = 0, earned
	return drops, tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// CountCouponPack counts a real-money pack purchase for the running
// SKIN_COUPON_COUNTING activities that list it (config_data[1], Black
// Friday's lucky bags 172 and 177): each purchase earns one coupon to claim.
// It tells whether one counted it. A bag counts for Akashi's Fire Sale too
// (outfitBags). To call from the purchase's transaction.
func (tx *Tx) CountCouponPack(payID uint32) (bool, error) {
	counted, now := false, time.Now()
	for _, page := range outfitPages(now) {
		if outfitBags(page)[payID] == 0 {
			continue
		}
		state, err := tx.countBags(page, payID, 1)
		if err != nil {
			return false, err
		}
		if err := tx.tellActivity(page, state, now); err != nil {
			return false, err
		}
	}
	for _, config := range openActivities(now) {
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
		// the client learns of the coupon only from the page
		if err := tx.tellKept(config, now); err != nil {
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
	goodsLimitTranItem  = 3 // motor: LIMIT_ARGS_TRAN_ITEM_WHEN_FULL, the META's crystals, the copies beyond its need converted
)

// goodsUnlocked checks an activity_shop_template row's limit_args
// (ActivityCommodity:CheckArgLimit): owning the META ship of a group,
// the sale start, not owning a ship of the group ("uniqueship"), an
// activity's lent ship in the dock or not ("npc").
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
		case json.Unmarshal(limit[0], &name) == nil && name == "pass":
			// motor: ["pass", chapter, its name]: the chapter cleared
			// (ActivityCommodity:CheckArgLimit, Chapter:isClear)
			var chapter uint32
			if json.Unmarshal(limit[1], &chapter) != nil {
				continue
			}
			progress, err := chapterProgress(tx.ctx, tx.Queries, tx.commanderID, chapter)
			if err != nil || progress.Progress < 100 {
				return false, err
			}
		case name == "uniqueship":
			var group uint32
			if json.Unmarshal(limit[1], &group) != nil {
				continue
			}
			owns, err := ownsGroup(group)
			if err != nil || owns {
				return false, err
			}
		case name == "npc":
			// motor: ["npc", activity, 1|0]: the ship the activity lends is
			// (1) or is not (0) in the dock (ActivityCommodity:ShouldShow,
			// ShopArgs.LIMIT_ARGS_NPC, clients from 9.4.85 on)
			var activity, required uint32
			if json.Unmarshal(limit[1], &activity) != nil {
				continue
			}
			if len(limit) > 2 {
				_ = json.Unmarshal(limit[2], &required)
			}
			lent, err := tx.npcLoan(activity)
			if err != nil || (lent != 0) != (required == 1) {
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
		case kind == goodsLimitTranItem:
			// motor: like goodsLimitMetaShip when its third value is 1 (or absent)
			var group, needed uint32 = 0, 1
			if json.Unmarshal(limit[1], &group) != nil {
				continue
			}
			if len(limit) > 2 {
				_ = json.Unmarshal(limit[2], &needed)
			}
			if needed == 1 {
				owns, err := ownsGroup(group)
				if err != nil || !owns {
					return false, err
				}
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

// selectableLimits are what ActivityCommodity lets the client buy of a goods.
type selectableLimits struct {
	purchasable uint32   // GetPurchasableCnt: copies left (checked when num_limit is set)
	converts    bool     // LIMIT_ARGS_TRAN_ITEM_WHEN_FULL
	needed      uint32   // the copies the META still needs: each one beyond converts
	convert     []uint32 // what a copy beyond them becomes: [type, id, count]
}

// selectableCap is ActivityCommodity:GetPurchasableCnt and
// GetTranCntWhenFull for goods with bought copies already bought: a skin
// once (hasSkin), furniture up to its count less the copies owned, the
// crystals of a META ship (LIMIT_ARGS_META_SHIP_EXISTENCE) as many as it
// still lacks (metaCrystalsLeft), anything else num_limit less the history.
func (tx *Tx) selectableCap(goods selectableGoods, bought uint32, now time.Time) (selectableLimits, error) {
	history := goods.NumLimit - min(bought, goods.NumLimit)
	out := selectableLimits{purchasable: history}
	// var_0_1: what the group's META still lacks, the history without one
	lacking := func(group uint32) (uint32, error) {
		left, owned, err := tx.metaCrystalsLeft(group)
		if err != nil || !owned {
			return history, err
		}
		return left, nil
	}
	var limits [][]json.RawMessage
	_ = json.Unmarshal(goods.LimitArgs, &limits)
	metaGroup := uint32(0)
	for _, limit := range limits {
		var kind, group uint32
		if len(limit) < 2 || json.Unmarshal(limit[0], &kind) != nil || json.Unmarshal(limit[1], &group) != nil {
			continue
		}
		switch kind {
		case goodsLimitMetaShip:
			metaGroup = group
		case goodsLimitTranItem:
			var drop []uint32
			if len(limit) < 4 || json.Unmarshal(limit[3], &drop) != nil || len(drop) < 3 {
				continue
			}
			needed, err := lacking(group)
			if err != nil {
				return out, err
			}
			out.converts, out.needed, out.convert = true, needed, drop
		}
	}
	switch {
	case goods.CommodityType == dropTypeSkin:
		owned, err := ownedSkins(tx.ctx, tx.Queries, tx.commanderID, now)
		if err != nil {
			return out, err
		}
		out.purchasable = 1
		if _, ok := owned[goods.CommodityID]; ok {
			out.purchasable = 0
		}
	case goods.CommodityType == dropTypeFurniture:
		rows, err := tx.ListFurniture(tx.ctx, tx.commanderID)
		if err != nil {
			return out, err
		}
		held := uint32(0)
		for _, row := range rows {
			if row.FurnitureID == goods.CommodityID {
				held = row.Count
			}
		}
		count := furnitures[goods.CommodityID].Count
		out.purchasable = min(count-min(held, count), history)
	case metaGroup != 0:
		left, err := lacking(metaGroup)
		if err != nil {
			return out, err
		}
		out.purchasable = left
	}
	return out, nil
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

// buySelectableGoods buys count (arg2) of a SHOP_SELECTABLE activity's goods
// (arg1): its num_limit and limit_args checked, resource_num each, num of
// the commodity each, or of each commodity chosen (kvargs1, for the goods
// with a commodity_id_list).
func (tx *Tx) buySelectableGoods(config activityConfig, req *protobuf.CS_11202, now time.Time) ([]*protobuf.DROPINFO, error) {
	if req.GetCmd() != 1 {
		return nil, errEventPageCmd
	}
	goods, ok := eventPages().goods[req.GetArg1()]
	count := req.GetArg2()
	if !ok || goods.Activity != config.ID || count == 0 || count > 999 {
		return nil, errEventPageData
	}
	keyValues, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	// motor: what ActivityCommodity lets the client buy (selectableCap)
	caps, err := tx.selectableCap(goods, selectableBought(keyValues, config.ID)[req.GetArg1()], now)
	if err != nil {
		return nil, err
	}
	if goods.NumLimit > 0 && count > caps.purchasable {
		return nil, errGoodsLimit
	}
	unlocked, err := tx.goodsUnlocked(goods.LimitArgs, now)
	if err != nil {
		return nil, err
	}
	if !unlocked {
		return nil, errGoodsLocked
	}
	var drops []*protobuf.DROPINFO
	if choices := gamedata.IDs(goods.CommodityIDList); len(choices) > 0 {
		chosen := uint32(0)
		for _, entry := range req.GetKvargs1() {
			if !slices.Contains(choices, entry.GetKey()) || entry.GetValue() == 0 {
				return nil, errGoodsChoice
			}
			chosen += entry.GetValue()
			drops = mergeDrop(drops, goods.CommodityType, entry.GetKey(), goods.Num*entry.GetValue())
		}
		if chosen != count {
			return nil, errGoodsChoice
		}
	} else {
		// motor: the copies beyond what the META still needs become the
		// goods' other drop, each its count (pt_shop_tran_tip,
		// ActivityCommodity:GetTranCntWhenFull)
		keep := count
		if caps.converts && count > caps.needed {
			keep = caps.needed
			drops = mergeDrop(drops, caps.convert[0], caps.convert[1], caps.convert[2]*(count-keep))
		}
		// mergeDrop keeps each ship apart (SC_12042 lists them one by one)
		for range keep {
			drops = mergeDrop(drops, goods.CommodityType, goods.CommodityID, goods.Num)
		}
	}
	price := goods.ResourceNum * count
	switch goods.ResourceCategory {
	case dropTypeResource:
		err = tx.SpendShopResource(goods.ResourceType, price)
	case dropTypeItem:
		err = tx.SpendItem(goods.ResourceType, price)
	case dropTypeVItem: // motor: a shop paid with a PT kept as a virtual item (the Remaster shops and their UR exchanges, Tempesta's 51608): the client shows the PT page's data4 (drop.lua) and lets it buy
		err = tx.spendPTItem(goods.ResourceType, price, now)
	default:
		err = errEventPageData
		// motor: a shop paid with an activity's own item, the holiday villa's coin (holidayvilla.go)
		if bag, ok := activityItemDrop(goods.ResourceCategory); ok {
			err = tx.spendActivityItem(bag, goods.ResourceType, price)
		}
	}
	if err != nil {
		return nil, err
	}
	// motor: "Spend 1,000 Energy Stones in the event exchange" (sub_type 123, target the shop; train.go)
	tx.event(TaskEvent{SubType: taskSubSpendInActivity, Target: config.ID, Count: price})
	// motor, 2026-11-30: "Buy 20 Gear Skin Boxes in the event shop or the
	// supply shop" (sub_type 52, target the item) counted the supply shop
	// alone (shopping.go). Counted before they are given: grantDrops may turn
	// a prize into what it stands for
	for _, drop := range drops {
		tx.event(TaskEvent{SubType: taskSubBuySupplyShop, Target: drop.GetId(), Count: drop.GetNumber()})
	}
	if err := tx.grantDrops(drops); err != nil {
		return nil, err
	}
	return drops, tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: config.ID, ListKey: selectableBoughtList, ItemKey: req.GetArg1(), Value: count})
}

// spendPTItem pays price of a PT kept as a virtual item (activity_event_pt
// type 8): the item goes down and what was spent goes to the stored data1 of
// the open PT pages counting it, so their total (ptTotal: stored data1 plus
// the item held) and their milestones don't go down; the pages go to the
// client after the reply (data1 the total, data4 what is left), and so do the
// rankings of that PT: the client takes the price from them too (playerconst.lua
// reducePlayerOwn, UpdatePTRank), and the map's "Total" and the "Collect N PT"
// missions went back until the next login. Static audit
// of the rotations, A3: without it every purchase of those shops was refused.
func (tx *Tx) spendPTItem(item, price uint32, now time.Time) error {
	spent, err := tx.SpendVirtualItem(tx.ctx, db.SpendVirtualItemParams{CommanderID: tx.commanderID, ItemID: item, Count: price})
	if err != nil {
		return err
	}
	if spent == 0 {
		return ErrNotEnough
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	for _, config := range openActivities(now) {
		if !isPTPage(config.Type) {
			continue
		}
		row, ok := tables.pts[config.ConfigID]
		if !ok || !ptIsItem(row) || row.Pt != item {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 += price
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.tellActivity(config, state, now); err != nil {
			return err
		}
	}
	for _, config := range openActivities(now) {
		if data := gamedata.IDs(config.ConfigData); config.Type != activityTypePtRank || config.ConfigID != item || len(data) == 0 || data[0] != dropTypeVItem {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if err := tx.tellActivity(config, state, now); err != nil {
			return err
		}
	}
	return nil
}

// ptIsItem tells whether a PT activity's PT is a virtual item Drop adds to
// data1 (activity_event_pt type 8; ActivityPtData:GetRes).
func ptIsItem(row eventPtRow) bool {
	return row.Type == 8
}

// ptHeld is the PT virtual item the commander holds (0 for a PT that isn't
// one).
func ptHeld(ctx context.Context, q *db.Queries, commanderID uint32, row eventPtRow) (uint32, error) {
	if row.Type != 8 && row.Type != 9 {
		return 0, nil
	}
	held, err := q.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: commanderID, ItemID: row.Pt})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return held, err
}

// ptTotal is a PT activity's data1 as the client counts it: the PT earned.
// For a type 8 PT it is the stored data1 plus the item held: something that
// spends the item (an exchange shop) must add what it spent to the stored
// data1 so the total doesn't go down.
func ptTotal(ctx context.Context, q *db.Queries, commanderID uint32, state db.CommanderActivity, row eventPtRow) (uint32, error) {
	if !ptIsItem(row) {
		return state.Data1, nil
	}
	held, err := ptHeld(ctx, q, commanderID, row)
	return state.Data1 + held, err
}

// ptUnlocked is ActivityPtData:CheckDayUnlock for target index i: the
// day_unlock day reached, counting from data2 (0: from always).
func ptUnlocked(row eventPtRow, state db.CommanderActivity, i int, now time.Time) bool {
	days := gamedata.IDs(row.DayUnlock)
	if i >= len(days) || days[i] <= 1 || state.Data2 == 0 {
		return true
	}
	start := startOfDay(time.Unix(int64(state.Data2), 0))
	return uint32(startOfDay(now).Sub(start).Hours()/24)+1 >= days[i]
}

// ptOperation answers a PT activity's ActivityNewPtOPCommand: cmd 1 claims
// the target arg1, cmd 4 every target up to arg1, cmd 2 the PT for data3,
// cmd 3 trains a buff (arg1 the point spent, arg2 the buff's next level).
func (tx *Tx) ptOperation(config activityConfig, cmd, arg1, arg2 uint32, now time.Time) ([]*protobuf.DROPINFO, []uint32, error) {
	row, ok := eventPages().pts[config.ConfigID]
	if !ok || len(row.Target) == 0 {
		return nil, nil, errEventPageData
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, nil, err
	}
	total, err := ptTotal(tx.ctx, tx.Queries, tx.commanderID, state, row)
	if err != nil {
		return nil, nil, err
	}
	var drops []*protobuf.DROPINFO
	var giveErr error
	claimed := 0
	give := func(i int) {
		claimed++
		state.Data1List = append(state.Data1List, row.Target[i])
		if i < len(row.DropClient) && len(row.DropClient[i]) >= 3 {
			drop := row.DropClient[i]
			if drop[0] == dropTypeShip {
				skip, err := tx.lentByMission(drop[1]) // motor: the lent ship's "joins your fleet" (npcloans.go)
				if err != nil {
					giveErr = err
				}
				if skip {
					return
				}
			}
			drops = mergeDrop(drops, drop[0], drop[1], drop[2])
		}
	}
	switch cmd {
	case 1:
		i := slices.Index(row.Target, arg1)
		switch {
		case i < 0:
			return nil, nil, errPtTarget
		case arg1 > total || !ptUnlocked(row, state, i, now):
			return nil, nil, errPtNotReached
		case slices.Contains(state.Data1List, arg1):
			return nil, nil, errPtClaimed
		}
		if err := tx.takePTPick(config, i, arg2); err != nil {
			return nil, nil, err
		}
		give(i)
	case 4:
		for i, target := range row.Target {
			if target > arg1 || target > total || !ptUnlocked(row, state, i, now) {
				break
			}
			if !slices.Contains(state.Data1List, target) {
				give(i)
			}
		}
		if claimed == 0 {
			return nil, nil, errNothingToClaim
		}
	case 2:
		// the PT the page shows as data3 (allplayer): single player, the
		// commander's own
		return nil, []uint32{total}, nil
	case 3:
		// motor: the idol training (ptbuffs.go, M2)
		drops, err := tx.trainPTBuff(config, row, state, arg1, arg2, now)
		return drops, nil, err
	case 5: // motor: a resource turned into the page's points (ptconvert.go)
		return tx.convertToPT(config, row, state, total, arg1, now)
	default:
		return nil, nil, errEventPageCmd
	}
	if giveErr != nil {
		return nil, nil, giveErr
	}
	slices.Sort(state.Data1List)
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, nil, err
	}
	drops = resolveMysteryDrops(drops) // motor: mysterydrops.go
	return drops, nil, tx.grantDrops(drops)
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

// collectedList is the key-value list of a LINK_COLLECT activity with how many of
// each activity_limit_item_guide row the commander got while it ran.
const collectedList = 2

// countCollected counts what a commander got for the collection pages that run,
// as the client does (PlayerConst.UpdateLinkActivity): the drops and the
// furniture bought. What isn't kept as something owned (a medal, a frame, a cat)
// or is used up (the copies of a ship) showed as never got at the next login.
func (tx *Tx) countCollected(kind, id, count uint32, now time.Time) error {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	for _, guide := range tables.collected[[2]uint32{kind, id}] {
		// a guide of another kind of page (Reverse Pac-Man's gift, 239) has no count
		if config, open := openActivity(guide.Activity, now); !open || config.Type != activityTypeLinkCollect {
			continue
		}
		if err := tx.AddActivityKeyValue(tx.ctx, db.AddActivityKeyValueParams{CommanderID: tx.commanderID, ActivityID: guide.Activity, ListKey: collectedList, ItemKey: guide.ID, Value: count}); err != nil {
			return err
		}
	}
	return nil
}

// npcTask is the task of the ship an activity hands over at the main screen
// (config_client.npc: story, task), 0 without one. The client claims it with a
// command of its own (FetchNpcShipCommand), which shows the ship and doesn't add
// it to the collection pages as any other prize is: they have to be told.
func npcTask(activity uint32) uint32 {
	var client struct {
		NPC []json.RawMessage `json:"npc"`
	}
	task := uint32(0)
	if json.Unmarshal(activityClients()[activity], &client) != nil || len(client.NPC) < 2 || json.Unmarshal(client.NPC[1], &task) != nil {
		return 0
	}
	return task
}

// collectedPages are the collection pages running at now that count some of drops.
func collectedPages(drops []*protobuf.DROPINFO, now time.Time) []uint32 {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	var pages []uint32
	for _, drop := range drops {
		for _, guide := range tables.collected[[2]uint32{drop.GetType(), drop.GetId()}] {
			if config, open := openActivity(guide.Activity, now); open && config.Type == activityTypeLinkCollect && !slices.Contains(pages, guide.Activity) {
				pages = append(pages, guide.Activity)
			}
		}
	}
	return pages
}

// rememberCollected keeps, at login, what the collection pages are about to say
// as counted. The client adds what it receives to what the login told it, so a
// count that only came from what is held would go back when some of it is spent.
func (tx *Tx) rememberCollected(now time.Time) error {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	var kept map[uint32]map[uint32][]*protobuf.KEYVALUE_P11
	for _, config := range openActivities(now) {
		guides := tables.guides[config.ID]
		if config.Type != activityTypeLinkCollect || len(guides) == 0 {
			continue
		}
		if kept == nil {
			var err error
			if kept, err = activityKeyValues(tx.ctx, tx.Queries, tx.commanderID); err != nil {
				return err
			}
		}
		counted := map[uint32]uint32{}
		for _, entry := range kept[config.ID][collectedList] {
			counted[entry.GetKey()] = entry.GetValue()
		}
		counts, err := linkCollectCounts(tx.ctx, tx.Queries, tx.commanderID, guides, kept[config.ID][collectedList])
		if err != nil {
			return err
		}
		for _, count := range counts {
			if count.GetValue() == counted[count.GetKey()] {
				continue
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, collectedList, count.GetKey(), count.GetValue()); err != nil {
				return err
			}
		}
	}
	return nil
}

// linkCollectCounts are a LINK_COLLECT activity's date1_key_value_list[1]:
// what the commander owns of each activity_limit_item_guide row (the client
// counts what it gets during the session itself).
func linkCollectCounts(ctx context.Context, q *db.Queries, commanderID uint32, guides []limitItemGuide, collected []*protobuf.KEYVALUE_P11) ([]*protobuf.KEYVALUE_P11, error) {
	got := map[uint32]uint32{}
	for _, entry := range collected {
		got[entry.GetKey()] = entry.GetValue()
	}
	need := map[uint32]bool{}
	for _, guide := range guides {
		need[guide.Type] = true
	}
	owned := map[[2]uint32]uint32{}
	if need[dropTypeEquip] {
		rows, err := q.ListEquipments(ctx, commanderID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			owned[[2]uint32{dropTypeEquip, row.EquipID}] += row.Count
		}
	}
	if need[dropTypeShip] {
		ships, err := q.ListShipsByCommander(ctx, commanderID)
		if err != nil {
			return nil, err
		}
		for _, ship := range ships {
			owned[[2]uint32{dropTypeShip, shipGroup(ship.TemplateID)}]++
		}
	}
	if need[dropTypeFurniture] {
		rows, err := q.ListFurniture(ctx, commanderID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			owned[[2]uint32{dropTypeFurniture, row.FurnitureID}] += row.Count
		}
	}
	if need[dropTypeEquipSkin] {
		rows, err := q.ListEquipSkins(ctx, commanderID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			owned[[2]uint32{dropTypeEquipSkin, row.SkinID}] += row.Count
		}
	}
	var weapons []uint32
	if need[dropTypeSpWeapon] {
		rows, err := q.AdminListSpWeapons(ctx, commanderID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			weapons = append(weapons, row.TemplateID)
		}
	}
	var counts []*protobuf.KEYVALUE_P11
	for _, guide := range guides {
		var n uint32
		switch guide.Type {
		case dropTypeShip:
			n = owned[[2]uint32{dropTypeShip, shipGroup(guide.DropID)}]
		case dropTypeSpWeapon:
			// any upgrade of it (spweapon_data_statistics ids follow the
			// base one level by level)
			for _, id := range weapons {
				if id >= guide.DropID && id <= guide.DropID+10 {
					n++
				}
			}
		case dropTypeVItem:
			held, err := q.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: commanderID, ItemID: guide.DropID})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			n = held
		default:
			n = owned[[2]uint32{guide.Type, guide.DropID}]
		}
		n = max(n, got[guide.ID])
		if n > 0 {
			counts = append(counts, &protobuf.KEYVALUE_P11{Key: proto.Uint32(guide.ID), Value: proto.Uint32(n)})
		}
	}
	return counts, nil
}

// wholeActivityInfo is an activity as the login says it: activityInfo and
// what is kept elsewhere. SC_11201 replaces the client's activity, so it has to
// say all of it too: what it leaves out is gone until the next login.
func wholeActivityInfo(ctx context.Context, queries *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, stopTime uint32, fleets []*protobuf.GROUPINFO_P11, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11, now time.Time) (*protobuf.ACTIVITYINFO, error) {
	var err error
	switch config.Type {
	case activityTypeMilitaryExercise:
		state.Data1, stopTime = exerciseSeasonTimes(now) // (exerciseseason.go)
	case activityTypeMonthSign:
		state = monthSignState(state, now)
	case activityTypeGrafting: // its construction's builds and claims (activitybuild.go)
		build, err := activityState(ctx, queries, commanderID, activityConfigs[config.ConfigID])
		if err != nil {
			return nil, err
		}
		state.Data1, state.Data2 = build.Data1, build.Data2
	case activityTypeLoveLetterUp: // the character it opens with (loveletterup.go)
		if state, err = loveLetterTarget(ctx, queries, commanderID, state); err != nil {
			return nil, err
		}
	case activityTypeTaskList: // the day a task list page shows (tasklistday.go)
		if state.Data3, err = taskListShownDay(ctx, queries, commanderID, config, state, now); err != nil {
			return nil, err
		}
	}
	// an extension point (motor_ext.go)
	if stopTime, err = pageStopTimeExt(ctx, queries, commanderID, config, state, stopTime, now); err != nil {
		return nil, err
	}
	info := activityInfo(config, state, stopTime, fleets)
	if config.Type == activityTypeCityRebuild {
		if info.Date1KeyValueList, err = cityRebuildBag(ctx, queries, commanderID, config.ID); err != nil {
			return nil, err
		}
	}
	for _, list := range info.Date1KeyValueList {
		if values, ok := keyValues[config.ID][list.GetKey()]; ok {
			list.ValueList = values
		}
	}
	info.BuffList = activityBuffs(keyValues[config.ID]) // the buffs earned as drops (activitybuffs.go)
	if config.Type == activityTypeIslandDrawAward {
		info.Data2List = islandDrawClaims(keyValues[config.ID])
	}
	if isPassType(config.Type) { // the bonus levels claimed (passes.go)
		info.Data2List = passPaidClaims(keyValues, config.ID)
	}
	// the event pages' data kept elsewhere: coupons, collection
	// counts, META shop purchases, PT (eventpages.go)
	if err := eventPageInfo(ctx, queries, commanderID, config, state, info, keyValues); err != nil {
		return nil, err
	}
	bossSingleVariableInfo(config, info, keyValues[config.ID]) // Letters from Valley Hospital's stages won (bosssinglevariable.go)
	// the boss rush's series passed, the PT ranking and the
	// puzzles' pieces (bossrush.go, puzzle.go)
	if err := localActivityInfo(ctx, queries, commanderID, config, state, info, keyValues, now); err != nil {
		return nil, err
	}
	return info, nil
}

// tellActivity queues an activity whole for after the reply, kept as state.
func (tx *Tx) tellActivity(config activityConfig, state db.CommanderActivity, now time.Time) error {
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	return tx.tellActivityUntil(config, state, stop, now)
}

// pushActivity tells the client an activity whole outside of a request's
// transaction, as kept in state.
func (game *Game) pushActivity(ctx context.Context, client *connection.Client, config activityConfig, state db.CommanderActivity, now time.Time) error {
	keyValues, err := activityKeyValues(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	fleets, err := activityFleets(ctx, game.DB.Queries, client.CommanderID)
	if err != nil {
		return err
	}
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	info, err := wholeActivityInfo(ctx, game.DB.Queries, client.CommanderID, config, state, stop, fleets[config.ID], keyValues, now)
	if err != nil {
		return err
	}
	return client.Push(&protobuf.SC_11201{ActivityInfo: info})
}

// tellActivityUntil is tellActivity for one that ends for the client at stop.
func (tx *Tx) tellActivityUntil(config activityConfig, state db.CommanderActivity, stop uint32, now time.Time) error {
	keyValues, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	fleets, err := activityFleets(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	info, err := wholeActivityInfo(tx.ctx, tx.Queries, tx.commanderID, config, state, stop, fleets[config.ID], keyValues, now)
	if err != nil {
		return err
	}
	tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	return nil
}

// eventPageInfo fills in SC_11200's ACTIVITYINFO of this file's activity
// types from what belfast keeps elsewhere (see the file comment).
func eventPageInfo(ctx context.Context, q *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO, keyValues map[uint32]map[uint32][]*protobuf.KEYVALUE_P11) error {
	switch config.Type {
	case activityTypeSkinCoupon, activityTypeSkinCouponCounting, activityTypeLinkCollect, activityTypeShopSelectable, activityTypePTBuff, activityTypePTBuffMark2, activityTypePizzaPT, activityTypeTaskPool,
		activityTypeEventShop, activityTypePTOther, activityTypeShopProgress:
	default:
		return nil
	}
	tables := eventPages()
	if tables == nil {
		return nil
	}
	switch config.Type {
	case activityTypeSkinCoupon:
		discount, ok := tables.discounts[config.ID]
		if !ok {
			return nil
		}
		coupons, err := skinCoupons(ctx, q, commanderID, state, discount)
		if err != nil {
			return err
		}
		info.Data1 = proto.Uint32(coupons)
	case activityTypeSkinCouponCounting:
		earned := couponsEarned(config, state, keyValues)
		info.Data1 = proto.Uint32(earned - min(earned, state.Data2))
	case activityTypeLinkCollect:
		counts, err := linkCollectCounts(ctx, q, commanderID, tables.guides[config.ID], keyValues[config.ID][collectedList])
		if err != nil {
			return err
		}
		info.Date1KeyValueList = append(info.Date1KeyValueList, &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(1), ValueList: counts})
	case activityTypePTOther:
		// the frame's points (data1, FrameReTemplatePage against its target),
		// its claimed tasks' (avatarframetasks.go)
		if frame, ok := tables.frames[config.ConfigID]; ok {
			info.Data1 = proto.Uint32(framePointsExt(state.Data1, frame.Target)) // motor: an extension point (motor_ext.go)
		}
	case activityTypeShopSelectable, activityTypeEventShop, activityTypeShopProgress:
		bought := selectableBought(keyValues, config.ID)
		info.Data1List, info.Data2List = nil, nil
		for _, id := range sortedKeys(bought) {
			info.Data1List = append(info.Data1List, id)
			info.Data2List = append(info.Data2List, bought[id])
		}
	case activityTypePTBuff, activityTypePTBuffMark2, activityTypePizzaPT:
		row, ok := tables.pts[config.ConfigID]
		if !ok {
			return nil
		}
		total, err := ptTotal(ctx, q, commanderID, state, row)
		if err != nil {
			return err
		}
		held, err := ptHeld(ctx, q, commanderID, row)
		if err != nil {
			return err
		}
		info.Data1 = proto.Uint32(total)
		if config.Type == activityTypePTBuffMark2 && (row.Type == 8 || row.Type == 9) {
			// what is left to spend (Drop's virtual_type 103 count)
			info.Data4 = proto.Uint32(held)
		}
		ptBuffInfo(row, info, keyValues[config.ID]) // motor: the idol training (ptbuffs.go, M2)
		ptPicksInfo(config, info, keyValues[config.ID])
	case activityTypeTaskPool:
		// the page's used count: the tasks claimed
		claimed := uint32(0)
		for _, id := range gamedata.IDs(config.ConfigData) {
			task, err := q.GetTask(ctx, db.GetTaskParams{CommanderID: commanderID, TaskID: id})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if task.SubmitTime != 0 {
				claimed++
			}
		}
		info.Data1 = proto.Uint32(claimed)
	}
	return nil
}
