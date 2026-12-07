//go:build !core

package game

// Shop refresh (local, single-player): the shops and purchase limits that
// refresh once a day, a week or a month refresh every few minutes instead.
// Each period starts on a multiple of its length from mondayReference
// (Monday 00:00, server time), so a period that divides a day also starts at
// midnight, when the client's own daily resets run.
//
// <data dir>/<region>/server/shop_refresh.json:
//
//	{"enabled": true, "minutes": 10, "shops": {"guild": {"minutes": 60}, "oil": {"enabled": false}}}
//
// minutes is every shop's period; shops overrides it per shop (enabled
// false keeps the shop's own period). The shops:
//   - street: the general shop's stock and its manual refreshes (SC_22102
//     next_flash_time; the client fetches it again when it runs out);
//   - merit: the exercise merit shop's stock and its manual refreshes
//     (SC_18101 next_flash_time, the same);
//   - guild: the guild shop's stock and its manual refresh (SC_60034
//     next_refresh_time, the same);
//   - medal: the medal exchange's stock and limits (SC_16107
//     item_flash_time, the same);
//   - minigame: the Arcade's Prize Shop month_re limits (SC_26151 /
//     SC_26155 next_flash_time, flushed by the client when it passes);
//   - siren: Operation Siren's port shops (PORT_INFO next_refresh_time, asked
//     again by WorldPortLayer when it passes); each new offer forgets what was
//     bought from the port's pool;
//   - month: the Core Data and Prototype shops' monthly limits. The client
//     checks those shops against its own calendar month (MonthlyShop:isOpen)
//     and resets their counts itself on the 1st, so the stock stays the
//     calendar month's: only the counts reset, pushed (SC_16200, which
//     ShopsProxy listens to) to the commanders online when a period ends;
//   - oil: the oil bought a day (buy_oil). The client keeps its own count
//     (Player.buyOilCount, reset at its midnight) and SC_11003 is the only
//     packet that carries it, so the client sees the reset at its next login;
//     until then the server takes the row the client prices from its count;
//   - packs: the shop_template groups that reset daily, weekly or monthly
//     (group_type 1/2/3: the gift packs, the gem shop's monthly packs, the
//     Private Quarters gifts). The client keeps the counts it fetched
//     (SC_16105, a reply it only asks for at its midnight or with no list),
//     so it sees the reset at its next login.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)


var refreshShops = []string{refreshStreet, refreshMerit, refreshGuild, refreshMedal, refreshMiniGame, refreshSiren, refreshMonth, refreshOil, refreshPacks}

// defaultShopRefreshMinutes is the period when the file gives none.
const defaultShopRefreshMinutes = 10

type shopRefreshOverride struct {
	Enabled *bool `json:"enabled"`
	Minutes int   `json:"minutes"`
}

type shopRefreshConfig struct {
	Enabled bool                           `json:"enabled"`
	Minutes int                            `json:"minutes"`
	Shops   map[string]shopRefreshOverride `json:"shops"`
}

// shopRefreshPeriods is the period of each shop that refreshes faster than
// its own; a shop missing keeps its own.
var shopRefreshPeriods map[string]time.Duration

// loadShopRefresh reads server/shop_refresh.json (off without it).
func loadShopRefresh() error {
	shopRefreshPeriods = nil
	raw, err := gamedata.ServerFile("shop_refresh.json")
	if err != nil || raw == nil {
		return err
	}
	var config shopRefreshConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/shop_refresh.json: %w", err)
	}
	if !config.Enabled {
		return nil
	}
	if config.Minutes <= 0 {
		config.Minutes = defaultShopRefreshMinutes
	}
	for name := range config.Shops {
		if !slices.Contains(refreshShops, name) {
			logger.WithFields("ShopRefresh", logger.FieldValue("shop", name)).Warn("unknown shop in server/shop_refresh.json, ignored (shops: " + strings.Join(refreshShops, ", ") + ")")
		}
	}
	periods := map[string]time.Duration{}
	for _, name := range refreshShops {
		override := config.Shops[name]
		if override.Enabled != nil && !*override.Enabled {
			continue
		}
		minutes := config.Minutes
		if override.Minutes > 0 {
			minutes = override.Minutes
		}
		periods[name] = time.Duration(minutes) * time.Minute
	}
	shopRefreshPeriods = periods
	var summary []string
	for _, name := range slices.Sorted(maps.Keys(periods)) {
		summary = append(summary, fmt.Sprintf("%s %v", name, periods[name]))
	}
	logger.WithFields("ShopRefresh").Info("on: " + strings.Join(summary, ", "))
	return nil
}

// shopPeriod is how often a shop refreshes, false when it keeps its own
// period.
func shopPeriod(shop string) (time.Duration, bool) {
	period, ok := shopRefreshPeriods[shop]
	return period, ok
}

// shopPeriodEnd is when the shop's shortened period running at now ends.
func shopPeriodEnd(now time.Time, period time.Duration) time.Time {
	return periodStart(now, period).Add(period)
}

// shopRefreshLoop pushes what the client can't fetch again by itself when a
// shortened period ends: the monthly shops' counts (SC_16200), to every
// commander playing, between two of their packets.
func (game *Game) shopRefreshLoop() {
	period, ok := shopPeriod(refreshMonth)
	if !ok {
		return
	}
	for {
		time.Sleep(time.Until(shopPeriodEnd(time.Now(), period)) + time.Second)
		for _, id := range game.onlineCommanders() {
			client := game.onlineClient(id)
			if client == nil {
				continue
			}
			commanderID := id
			err := client.Run(func(client *connection.Client) error {
				info, err := monthShopInfo(context.Background(), game.DB.Queries, commanderID, time.Now())
				if err != nil {
					logger.WithFields("ShopRefresh", logger.FieldValue("commander", commanderID)).Warn(err.Error())
					return nil
				}
				return client.Push(info)
			})
			if err != nil {
				logger.WithFields("ShopRefresh", logger.FieldValue("commander", commanderID)).Warn(err.Error())
			}
		}
	}
}

// localShopPeriodEnd is when shop's shortened period running at now ends,
// false when it keeps its own (the official refresh times' hook,
// shoprefresh.go and the shops).
func localShopPeriodEnd(shop string, now time.Time) (time.Time, bool) {
	period, ok := shopPeriod(shop)
	if !ok {
		return time.Time{}, false
	}
	return shopPeriodEnd(now, period), true
}

// localShopPeriodStart is when shop's shortened period running at now
// began, false when it keeps its own.
func localShopPeriodStart(shop string, now time.Time) (time.Time, bool) {
	period, ok := shopPeriod(shop)
	if !ok {
		return time.Time{}, false
	}
	return periodStart(now, period), true
}

// localMonthKey is the monthly shops' purchase key on a shortened period
// (monthKey's hook): the period's start (Unix seconds, far above any year *
// 100 + month); the stock stays the calendar month's, which the client
// checks (MonthlyShop:isOpen), and shopRefreshLoop pushes the counts reset.
func localMonthKey(now time.Time) (uint32, bool) {
	start, ok := localShopPeriodStart(refreshMonth, now)
	return uint32(start.Unix()), ok
}

// localPortRotation is Operation Siren's port rotation on a shortened period
// (worldPortRotation's hook), start and end as they are without one.
func localPortRotation(now, start, end time.Time) (time.Time, time.Time) {
	if s, ok := localShopPeriodStart(refreshSiren, now); ok {
		e, _ := localShopPeriodEnd(refreshSiren, now)
		return s, e
	}
	return start, end
}

// localPortBought is what a port's new offer remembers as bought (portOffer's
// hook): on a shortened rotation the pool's goods can be bought again from
// each new offer, not once a reset.
func localPortBought(bought []uint32) []uint32 {
	if _, short := shopPeriod(refreshSiren); short {
		return nil
	}
	return bought
}

// localShopPurchases counts the commander's purchases with the shortened
// periods (shopPurchases' hook): a purchase lasting past the goods' next
// reset was made before its period was shortened and no longer counts.
// False when no period is shortened (the engine counts them).
func localShopPurchases(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (map[uint32]uint32, bool, error) {
	if shopRefreshPeriods == nil {
		return nil, false, nil
	}
	rows, err := queries.ListShopPurchasesCounting(ctx, commanderID, now.Unix())
	if err != nil {
		return nil, true, err
	}
	purchases := make(map[uint32]uint32, len(rows))
	for _, row := range rows {
		if reset := shopTemplate[row.ShopID].resetAt(now); reset != 0 && row.ExpiresAt > reset {
			continue
		}
		purchases[row.ShopID] += row.Count
	}
	return purchases, true, nil
}

// shopGroupTypes is shop_template's group_type by group (the daily, weekly
// and monthly groups), for localShopGroupPurchases.
var shopGroupTypes = sync.OnceValue(func() map[uint32]uint32 {
	types := map[uint32]uint32{}
	for _, goods := range shopTemplate {
		if goods.Group > 0 {
			types[goods.Group] = goods.GroupType
		}
	}
	return types
})

// localShopGroupPurchases is localShopPurchases for the shop_template
// groups (shopGroupPurchases' hook).
func localShopGroupPurchases(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (map[uint32]uint32, bool, error) {
	if shopRefreshPeriods == nil {
		return nil, false, nil
	}
	rows, err := queries.ListShopGroupPurchasesCounting(ctx, commanderID, now.Unix())
	if err != nil {
		return nil, true, err
	}
	purchases := make(map[uint32]uint32, len(rows))
	for _, row := range rows {
		group := shopGoods{shopConfig: shopConfig{GroupType: shopGroupTypes()[row.GroupID]}}
		if reset := group.groupResetAt(now); reset != 0 && row.ExpiresAt > reset {
			continue
		}
		purchases[row.GroupID] += row.Count
	}
	return purchases, true, nil
}

// localGroupResetAt is when a daily, weekly or monthly group's purchases
// stop counting on the packs' shortened period (groupResetAt's hook).
func localGroupResetAt(groupType uint32, now time.Time) (int64, bool) {
	if groupType < groupDaily || groupType > groupMonthly {
		return 0, false
	}
	t, ok := localShopPeriodEnd(refreshPacks, now)
	return t.Unix(), ok
}

// localShortOilRow tells whether the oil row the client priced is sold
// although the server counts less oil bought (buyGoods' hook): on a
// shortened period the client still counts from its own midnight, so its
// row may be one for more oil than the server counts, which it pays for.
func localShortOilRow(goods shopGoods, bought uint32) bool {
	_, short := shopPeriod(refreshOil)
	return short && bought < buyOilLimit && goods.hasCount && bought <= goods.countMax
}

// The layer comes in through the engine's extension points.
func init() {
	shopPeriodEndExt = localShopPeriodEnd
	shopPeriodStartExt = localShopPeriodStart
	monthShopKeyExt = localMonthKey
	groupResetAtExt = localGroupResetAt
	shopPurchasesExt = localShopPurchases
	shopGroupPurchasesExt = localShopGroupPurchases
	oilRowBuyableExt = localShortOilRow
	portRotationExt = localPortRotation
	portBoughtExt = localPortBought
}
