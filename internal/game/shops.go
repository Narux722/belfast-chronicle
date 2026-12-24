package game

import (
	"context"
	"encoding/json" // motor: streetActivityGoods
	"maps"
	"math/rand/v2"
	"slices"
	"sync" // motor: streetPool
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db" // motor: shopStreet
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger" // motor: streetActivityUnread
	"github.com/ggmolly/belfast/internal/protobuf"
)

// handleChargeList answers GetChargeListCommand: nothing bought with money,
// so every first-purchase bonus is still available. normal_list is what was
// bought of the gift packages (ShopsProxy:GetNormalByID, counted against
// their limit_args "time"), normal_group_list of the shop groups, since they
// last reset.
func (game *Game) handleChargeList(client *connection.Client, req *protobuf.CS_16104) error {
	ctx, now := context.Background(), time.Now()
	purchases, err := shopPurchases(ctx, game.DB.Queries, client.CommanderID, now)
	if err != nil {
		return err
	}
	groups, err := shopGroupPurchases(ctx, game.DB.Queries, client.CommanderID, now)
	if err != nil {
		return err
	}
	reply := &protobuf.SC_16105{}
	for _, id := range slices.Sorted(maps.Keys(purchases)) {
		if genre := shopTemplate[id].Genre; genre == genreGiftPackage || genre == genreNewServerShop {
			reply.NormalList = append(reply.NormalList, &protobuf.SHOPINFO{ShopId: proto.Uint32(id), PayCount: proto.Uint32(purchases[id])})
		}
	}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		reply.NormalGroupList = append(reply.NormalGroupList, &protobuf.SHOPINFO{ShopId: proto.Uint32(group), PayCount: proto.Uint32(groups[group])})
	}
	// motor: an extension point (motor_ext.go), purchases a build adds to the list
	if err := chargeListExt(ctx, game.DB.Queries, client.CommanderID, reply, now); err != nil {
		return err
	}
	return client.Send(reply)
}

// honormedal_goods_list row
type medalGoodsConfig struct {
	Group         uint32 `json:"group"`
	Order         uint32 `json:"order"`
	PurchaseLimit uint32 `json:"goods_purchase_limit"`
	// what one purchase gives: num of a drop of type, goods[1] or, for
	// goods_type medalGoodsSelectable, one of goods (MedalGoods)
	Type      uint32   `json:"type"`
	Goods     []uint32 `json:"goods"`
	GoodsType uint32   `json:"goods_type"`
	Num       uint32   `json:"num"`
	Price     uint32   `json:"price"` // in medals of honor, per purchase
}

var medalGoods map[uint32]medalGoodsConfig

// medalShopGroups are the honormedal_goods_list groups the medal exchange
// stocks, group descending (the official order), each with its rows by id.
// The table doesn't say which rows are on sale: its order is the slot
// MedalShop sorts the goods by (model/vo/shop/medalshop.lua), and newer rows
// reuse the slot of the ones they replace (each General Blueprint series
// takes slots 6 and 7). The official shop stocks, for every slot, its newest
// group (highest group id), which is exactly the captured shop: the series 8
// blueprints but no older series, and one of the SR ship boxes of groups
// 20003 and 20004.
var medalShopGroups [][]uint32

func loadMedalShop() error {
	goods, err := gamedata.Table[medalGoodsConfig]("honormedal_goods_list")
	if err != nil {
		return err
	}
	newest := map[uint32]uint32{}
	for _, row := range goods {
		newest[row.Order] = max(newest[row.Order], row.Group)
	}
	rows := map[uint32][]uint32{}
	for id, row := range goods {
		if newest[row.Order] == row.Group {
			rows[row.Group] = append(rows[row.Group], id)
		}
	}
	groups := slices.Sorted(maps.Keys(rows))
	medalGoods, medalShopGroups = goods, nil
	for _, group := range slices.Backward(groups) {
		slices.Sort(rows[group])
		medalShopGroups = append(medalShopGroups, rows[group])
	}
	return nil
}

// medalShopGoods draws a commander's medal exchange for the month ending at
// next: one row of each stocked group, uniformly (the table has no weights;
// the captured shop is one draw for groups 20003 and 20004). The draw is
// seeded by both, so the shop stays the same until it refreshes without
// being stored.
func medalShopGoods(commanderID uint32, next time.Time) []uint32 {
	random := rand.New(rand.NewPCG(uint64(commanderID), uint64(next.Unix())))
	goods := make([]uint32, 0, len(medalShopGroups))
	for _, rows := range medalShopGroups {
		goods = append(goods, rows[random.IntN(len(rows))])
	}
	return goods
}

// handleMedalShop answers GetMedalShopCommand: this month's medal exchange,
// count is what can still be bought of each goods (its purchase limit less
// what was bought from this stock, MedalShopCommand); it refreshes with the
// month.
func (game *Game) handleMedalShop(client *connection.Client, req *protobuf.CS_16106) error {
	next := medalShopRefreshAt(time.Now()) // motor: the shop's refresh time (shoprefresh.go), the layer can shorten it
	bought, err := medalShopPurchases(context.Background(), game.DB.Queries, client.CommanderID, next)
	if err != nil {
		return err
	}
	reply := &protobuf.SC_16107{
		Result:        result(nil),
		ItemFlashTime: proto.Uint32(uint32(next.Unix())),
	}
	for _, id := range medalShopGoods(client.CommanderID, next) {
		left := medalGoods[id].PurchaseLimit - min(bought[id], medalGoods[id].PurchaseLimit)
		reply.GoodList = append(reply.GoodList, &protobuf.GOODS_INFO_P16{Id: proto.Uint32(id), Count: proto.Uint32(left)})
	}
	return client.Send(reply)
}

// motor: the general shop's stock is drawn. navalacademy_shoppingstreet_template
// level 1 sells goods_num (10) goods, special_goods_num (3) of them on sale.
// The JP wiki (購買部): ten goods drawn from the list (gear boxes, parts,
// food, skill books, cubes, Quick Finishers, in coins or gems), a random
// discount of up to 90 %, the gear skin box always first when one is sold,
// three refreshes a day and up to ten by hand. The captured stock (ten goods,
// three at 90, 80 and 90) matches; the client has no weights, so every good
// is as likely and the discounts lean to the small ones (deduced).
const (
	streetGoodsNum     = 10 // goods_num
	streetSpecialGoods = 3  // special_goods_num: the goods on sale
)

// streetDiscounts are the prices a good on sale can have (percent of the
// price, 10 being 90 % off) and their weights: smaller discounts more often.
var streetDiscounts = [][2]uint32{{90, 9}, {80, 8}, {70, 7}, {60, 6}, {50, 5}, {40, 4}, {30, 3}, {20, 2}, {10, 1}}

// streetPool are the shop_template rows of genre shopping_street the draw
// takes from, sorted: all but the gear skin boxes (item type 11), which only
// the street activities sell.
var streetPool = sync.OnceValue(func() []uint32 {
	var pool []uint32
	for id, goods := range shopTemplate {
		if goods.Genre == genreShoppingStreet && goods.target != 0 && itemTypes()[goods.target] != itemTypeGearSkinBox {
			pool = append(pool, id)
		}
	}
	slices.Sort(pool)
	return pool
})

// itemTypeGearSkinBox is item_data_statistics type 11, a gear skin box.
const itemTypeGearSkinBox = 11

// activityTypeStreetSale is ActivityConst.ACTIVITY_TYPE_SHOP_DISCOUNT, a sale of the
// general shop (30048 and 30070, the New Year and Lunar New Year of 2019): the client
// only changes the discount's sign (ShoppingStreet). "During the period, each time the
// shop is renewed, by itself or by hand, the discounted goods come out more often than
// usual" (JP notes of 2018-12-20). Inferred: how much more, every good takes part in
// the draw of the discounts.
const activityTypeStreetSale = 48

// streetOnSale are how many of the drawn goods have a discount at now.
func streetOnSale(now time.Time) int {
	for _, config := range openActivities(now) {
		if config.Type == activityTypeStreetSale {
			return streetGoodsNum
		}
	}
	return streetSpecialGoods
}

// streetDraw is the drawn part of a commander's general shop stock for the
// refresh ending at next after flashes manual refreshes: the same until one
// of them changes, without being stored.
func streetDraw(commanderID, flashes uint32, next time.Time) [][2]uint32 {
	random := rand.New(rand.NewPCG(uint64(commanderID)<<32|uint64(flashes), uint64(next.Unix())))
	pool := slices.Clone(streetPool())
	random.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	pool = pool[:min(streetGoodsNum, len(pool))]
	total := uint32(0)
	for _, discount := range streetDiscounts {
		total += discount[1]
	}
	stock := make([][2]uint32, 0, len(pool))
	onSale := streetOnSale(next.Add(-time.Second))
	for i, id := range pool {
		price := uint32(100)
		if i < onSale {
			roll := random.Uint32N(total)
			for _, discount := range streetDiscounts {
				if roll < discount[1] {
					price = discount[0]
					break
				}
				roll -= discount[1]
			}
		}
		stock = append(stock, [2]uint32{id, price})
	}
	random.Shuffle(len(stock), func(i, j int) { stock[i], stock[j] = stock[j], stock[i] })
	return stock
}

// motor: activityTypeStreetGoods is the activity type that adds goods to the
// general shop while it runs (51408 "Gear Skin Box (Romantic Academia)"),
// config_data [[shop_template id, discount], ...].
const activityTypeStreetGoods = 27

// streetActivityUnread warns, once an activity, of one whose goods can't be read.
func streetActivityUnread(id uint32, err error) {
	if _, told := streetUnread.LoadOrStore(id, true); !told {
		logger.WithFields("Shop", logger.FieldValue("act_id", id)).Warn("the goods it adds to the general shop can't be read: " + err.Error())
	}
}

var streetUnread sync.Map

// streetActivityGoods are the goods the running street activities add.
func streetActivityGoods(now time.Time) [][2]uint32 {
	var goods [][2]uint32
	for _, config := range openActivities(now) {
		if config.Type != activityTypeStreetGoods {
			continue
		}
		var rows [][]uint32
		if err := json.Unmarshal(config.ConfigData, &rows); err != nil {
			streetActivityUnread(config.ID, err)
			continue
		}
		for _, row := range rows {
			if len(row) >= 2 {
				goods = append(goods, [2]uint32{row[0], row[1]})
			}
		}
	}
	return goods
}

// motor: streetGoodsAt is a commander's general shop stock at now after
// flashes manual refreshes: the running street activities' goods first (a
// gear skin box always comes first), then the drawn goods.
func streetGoodsAt(commanderID, flashes uint32, now time.Time) [][2]uint32 {
	stock := streetActivityGoods(now)
	for _, goods := range streetDraw(commanderID, flashes, streetRefreshAt(now)) {
		if !slices.ContainsFunc(stock, func(have [2]uint32) bool { return have[0] == goods[0] }) {
			stock = append(stock, goods)
		}
	}
	return stock
}

// handleShopStreet answers GetShopStreetCommand, the general shop: level 1,
// every item in stock once (buy_count is what's left, 0 once bought since
// the refresh). It refreshes at the same hours as the exercise attempts (the
// captured refresh was the 12:00 one; the JP wiki: 0:00, 12:00 and 18:00).
func (game *Game) handleShopStreet(client *connection.Client, req *protobuf.CS_22101) error {
	street, err := shopStreet(context.Background(), game.DB.Queries, client.CommanderID, time.Now()) // motor: shopStreet, also pushed after a manual refresh
	if err != nil {
		return err
	}
	return client.Send(street)
}

// motor: shopStreet is SC_22102, the commander's general shop at now (also
// pushed after a manual refresh); flash_count is the manual refreshes since
// the stock's refresh (genreStreetUpgrade).
func shopStreet(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (*protobuf.SC_22102, error) {
	purchases, err := shopPurchases(ctx, queries, commanderID, now)
	if err != nil {
		return nil, err
	}
	street := &protobuf.SHOPPINGSTREET{
		Lv:            proto.Uint32(1),
		NextFlashTime: proto.Uint32(uint32(streetRefreshAt(now).Unix())), // motor: the shop's refresh time (shoprefresh.go), the layer can shorten it
		LvUpTime:      proto.Uint32(0),
		FlashCount:    proto.Uint32(streetRefreshes(purchases)), // motor: the shop's refresh time (shoprefresh.go), the layer can shorten it
	}
	for _, goods := range streetStockExt(commanderID, streetRefreshes(purchases), now) { // motor: an extension point (motor_ext.go), the larger stock
		limit := streetPurchaseLimitExt() // motor: an extension point (motor_ext.go)
		left := limit - min(purchases[goods[0]], limit)
		street.GoodsList = append(street.GoodsList, &protobuf.STREETGOODS{
			GoodsId: proto.Uint32(goods[0]), Discount: proto.Uint32(goods[1]), BuyCount: proto.Uint32(left),
		})
	}
	return &protobuf.SC_22102{Street: street}, nil // motor: shopStreet
}

// handleSkinPreviewUsage acknowledges the skin shop's live2d preview toggle
// (RecordSkinAnimPreviwBtnUsageCommand,
// controller/command/shop/recordskinanimpreviwbtnusagecommand.lua, CS_16203):
// flag is 1 when the preview was switched on. The client keeps the toggle in
// PlayerPrefs and only shows an error tip when ret isn't 0.
// Telemetry only: ignored for now; could feed usage stats later.
//
//belfast:static
func (game *Game) handleSkinPreviewUsage(client *connection.Client, req *protobuf.CS_16203) error {
	return client.Send(&protobuf.SC_16204{Ret: proto.Uint32(0)})
}
