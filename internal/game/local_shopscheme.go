//go:build !core

package game

// The shop of a rotation (local, 2026-11-30): the
// layout the shop keeps for every rotation, from server/shop_scheme.json.
//
//   - The rotation's real-money packs (rotationPacks: pay_data_display rows
//     starting with its events) are free (money_free: discount 100, the
//     client's isFree, which hides the price and the days left) and, with
//     paid_to_akashi, in Akashi Recommends (akashi_pick 1); without it each
//     stays in the menu its own row names. pay_packs false sells none. The purchase is still CS_11501 refused with
//     5002, so nothing is ever charged, not even by a client without mods;
//     the pack is delivered as FreePacks does (its mail and effects) and
//     SC_11503 tells the client it was bought (ChargeSuccessCommand: its
//     count, a monthly card, a skin). A modified client keeps the
//     platform pay away and doesn't show the 5002 as an error.
//   - The gem packs (shop_template gift_package rows) are on sale, in Packs
//     with gems_to_packs (akashi_pick 0), with no end date: the base ones ("always"), the
//     rotation's and every one that started in the rotation's period
//     (gamedata.RotationPeriod). Only rows that copy each other count as
//     duplicates. mod_rank orders them: the base packs that come back
//     (daily, weekly, monthly) first, then the other base packs, the
//     rotation's, the kept ones (the client mod sorts by it).
//   - The permanent packs ("always": new commander, the PR series, level
//     packs...) stay, under the same rules (permanent, asked for on
//     2026-11-30). Every other pack the client would show (other events')
//     is hidden ("time": "stop"). keep / keep_pay leave rows as they are.
//   - The Gems tab: the monthly card (Trade License) free, the gem items
//     free (gems_free) or priced in oil (oil_per_gem per gem; oil_price, a
//     field of ours the client mod shows).
//   - The purchase limits are the packs' own (limit_type 2 in all, 4 a day),
//     counted here (commander_activity_key_values) and reported in SC_16105.
//
// The client sees all this through `client-tables` (ClientDerived).
// Read at first use: restart after changing shop_scheme.json or the rotation.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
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

type shopSchemeConfig struct {
	Enabled       bool   `json:"enabled"`
	MoneyFree     bool   `json:"money_free"`
	PaidToAkashi  bool   `json:"paid_to_akashi"`
	GemsToPacks   bool   `json:"gems_to_packs"`
	RotationOnly  bool   `json:"rotation_only"`
	Permanent     bool   `json:"permanent"`
	Dedupe        bool   `json:"dedupe"`
	NoCountdown   bool   `json:"no_countdown"`
	MonthCardFree bool   `json:"month_card_free"`
	OilPerGem     uint32 `json:"oil_per_gem"`
	// GemsFree: the gems of the Gems tab are given free (the game shows them
	// free); it goes before oil_per_gem
	GemsFree bool     `json:"gems_free"`
	Keep     []uint32 `json:"keep"`
	// Hide: gem packs (shop_template ids) hidden whatever else would sell
	// them (2026-12-06: the "Lv. N Pack (Old)")
	Hide    []uint32 `json:"hide"`
	KeepPay []uint32 `json:"keep_pay"`
	// PayPacks: false sells no real-money pack at all, the pass's included
	// (the server never delivers one; the game sees them all as ended).
	// Absent, true: the real-money packs above are given free.
	PayPacks *bool `json:"pay_packs"`
}

// payPacksSold is whether the scheme sells real-money packs (pay_packs,
// true when absent).
func (config shopSchemeConfig) payPacksSold() bool {
	return config.PayPacks == nil || *config.PayPacks
}

// payRow is what the scheme reads of a pay_data_display row.
type payRow struct {
	Name           string          `json:"name"`
	Time           json.RawMessage `json:"time"`
	Service        uint32          `json:"extra_service"`
	LimitType      uint32          `json:"limit_type"`
	LimitArg       uint32          `json:"limit_arg"`
	LimitGroup     uint32          `json:"limit_group"`
	Gem            uint32          `json:"gem"`
	ExtraGem       uint32          `json:"extra_gem"`
	FirstPayDouble uint32          `json:"first_pay_double"`
	Items          json.RawMessage `json:"extra_service_item"`
	Display        json.RawMessage `json:"display"`   // what its card shows inside
	DropItem       json.RawMessage `json:"drop_item"` // what the purchase notice shows
}

// noticeDrops is what the purchase notice of a pack shows, nil for what the
// table says already. The table says the pack's box. The packs from before the
// notice have none, and three lucky bags (139, 140 and 141) one the client no
// longer has: the notice fails on them and no button closes it [client:
// ChargeTipWindow UpdateGiftPackage, ChargeCommodity:GetDropItem,
// Drop:InitConfig]. Those show what their card shows.
func (row payRow) noticeDrops() [][]uint32 {
	var box, display [][]uint32
	if row.Service != payServiceItem || json.Unmarshal(row.Display, &display) != nil || len(display) == 0 {
		return nil
	}
	if json.Unmarshal(row.DropItem, &box) != nil || len(box) == 0 { // {} or "" without any
		return display
	}
	for _, drop := range box {
		if len(drop) > 1 && drop[0] == dropTypeItem {
			if _, known := itemNames()[drop[1]]; !known {
				return display
			}
		}
	}
	return nil
}

// pay_data_display extra_service (Goods.GEM, MONTH_CARD, ITEM_BOX,
// PASS_ITEM; 6 a skin)
const (
	payServiceGem  = 0
	payServiceItem = 3
	payServicePass = 4
	payServiceSkin = 6
)

type shopSchemeState struct {
	config    shopSchemeConfig
	gift      []uint32          // gem packs sold (Packs)
	pay       []uint32          // real-money packs sold free (Akashi Recommends)
	hideGift  []uint32          // other gem packs the client would show
	hidePay   []uint32          // other real-money packs the client would show
	gemOil    map[uint32]uint32 // gem items: their oil price
	gemFree   []uint32          // gem items given free
	monthCard []uint32          // monthly cards given free
	rows      map[uint32]payRow
	// rankGift / rankPay: each sold pack's place in the list (mod_rank)
	rankGift, rankPay map[uint32]uint32
	period            [2]time.Time // the rotation's, zero without one
	levelTab          []uint32     // gem packs moved to the Level tab
	// dedupe: the rotation's gem packs holding the same box at the same
	// price, in order; only the first not sold out of each shows
	queues [][]uint32
}

// schemeSellsGift is whether the scheme sells gem pack id with no countdown
// (the client sees its time as "always", clientRows): the server sells it
// whatever its own table window says (local, 2026-11-30: "Lv. 10 Pack" 60001
// and "Lv. 50 Pack" 60004, of the rotation's period, were shown and refused).
func schemeSellsGift(id uint32) bool {
	state := shopScheme()
	if state == nil || !state.config.NoCountdown {
		return false
	}
	_, sold := state.rankGift[id]
	return sold
}

// packageSortLevel is shop_template package_sort_id 2, the Level tab
// (shop_package_sort_2)
const packageSortLevel = 2

// shopSchemeActivity keys the pay counts in commander_activity_key_values
// (no activity has this id): list 1 all purchases, list 2 today's, list 3
// the day list 2 counts.
const (
	shopSchemeActivity = 990000001
	payCountAll        = 1
	payCountDay        = 2
	payCountDayKey     = 3
)

var shopScheme = sync.OnceValue(func() *shopSchemeState {
	raw, err := gamedata.ServerFile("shop_scheme.json")
	if err != nil || raw == nil {
		return nil
	}
	var config shopSchemeConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("ShopScheme").Warn(fmt.Sprintf("server/shop_scheme.json: %v (ignored)", err))
		return nil
	}
	if !config.Enabled {
		return nil
	}
	state, err := buildShopScheme(config, time.Now())
	if err != nil {
		logger.WithFields("ShopScheme").Warn(err.Error())
		return nil
	}
	count := func(ranks map[uint32]uint32) [5]int {
		var n [5]int
		for _, r := range ranks {
			n[r]++
		}
		return n
	}
	g, p := count(state.rankGift), count(state.rankPay)
	period := "no rotation"
	if !state.period[0].IsZero() {
		// the period ends before its second bound: the last day is the eve
		period = state.period[0].Format(time.DateOnly) + " to " + state.period[1].AddDate(0, 0, -1).Format(time.DateOnly)
	}
	logger.WithFields("ShopScheme").Info(fmt.Sprintf("on: rotation period %s; gem packs sold %d (base that come back %d, base %d, rotation %d, kept %d), real-money packs sold %d (base that come back %d, base %d, rotation %d, kept %d; free %v, to Akashi Recommends %v); %d gem packs and %d real-money packs hidden, %d gem items for oil (%d oil a gem), %d gem items free, %d monthly cards free; %d kinds of repeated rotation gem packs sold one after another",
		period, len(state.gift), g[1], g[2], g[3], g[4], len(state.pay), p[1], p[2], p[3], p[4], config.MoneyFree, config.PaidToAkashi, len(state.hideGift), len(state.hidePay), len(state.gemOil), config.OilPerGem, len(state.gemFree), len(state.monthCard), len(state.queues)))
	return state
})

func buildShopScheme(config shopSchemeConfig, now time.Time) (*shopSchemeState, error) {
	state := &shopSchemeState{config: config, gemOil: map[uint32]uint32{}, rows: map[uint32]payRow{}}
	var pay map[string]payRow
	if raw, err := payTable(); err != nil || raw == nil {
		return nil, fmt.Errorf("server/pay_data_display.json: %v", err)
	} else if err := json.Unmarshal(raw, &pay); err != nil {
		return nil, fmt.Errorf("server/pay_data_display.json: %w", err)
	}
	for key, row := range pay {
		if id, err := strconv.ParseUint(key, 10, 32); err == nil {
			state.rows[uint32(id)] = row
		}
	}
	shop, err := gamedata.Table[struct {
		Genre       string          `json:"genre"`
		ResourceNum int             `json:"resource_num"`
		EffectArgs  json.RawMessage `json:"effect_args"`
		Time        json.RawMessage `json:"time"`
		LimitArgs   json.RawMessage `json:"limit_args"`
		Group       uint32          `json:"group"`
		GroupType   uint32          `json:"group_type"`
		SortID      uint32          `json:"package_sort_id"`
	}]("shop_template")
	if err != nil {
		return nil, err
	}

	// what is sold, with its place in the list (rank): 1 the base packs that
	// come back (daily, weekly, monthly), 2 the other base packs, 3 the
	// rotation's period, 4 the kept ones
	state.rankGift, state.rankPay = map[uint32]uint32{}, map[uint32]uint32{}
	giftOK := func(genre string) bool { return genre == genreGiftPackage || genre == "gift_package_act" }
	payOK := func(row payRow) bool {
		return row.Service == payServiceItem || row.Service == payServicePass || row.Service == payServiceSkin
	}
	// the rotation's own rows are "always" here (rotation.go opens them):
	// they aren't base packs
	rotationRows := map[uint32]bool{}
	if rotation, ok := activeRotation(); ok {
		for _, event := range rotation.Events {
			for _, id := range event.Tables["shop_template"] {
				rotationRows[id] = true
			}
		}
	}
	if config.Permanent {
		for id, row := range shop {
			if giftOK(row.Genre) && tableAlways(row.Time) && !rotationRows[id] {
				state.rankGift[id] = 2
				if row.Group > 0 && row.GroupType >= groupDaily && row.GroupType <= groupMonthly {
					state.rankGift[id] = 1
				}
			}
		}
		for id, row := range state.rows {
			if payOK(row) && tableAlways(row.Time) {
				state.rankPay[id] = 2
				if row.LimitType == 4 {
					state.rankPay[id] = 1
				}
			}
		}
	}
	if config.RotationOnly {
		if rotation, ok := activeRotation(); ok {
			if list, err := rotationPacks(rotation); err == nil {
				for _, pack := range list.gift {
					if _, base := state.rankGift[pack.id]; !base {
						state.rankGift[pack.id] = 3
					}
				}
				for _, pack := range list.pay {
					if _, base := state.rankPay[pack.id]; !base {
						state.rankPay[pack.id] = 3
					}
				}
			}
			// every pack that came out in the rotation's period: from the
			// release of its first event to the eve of the next rotation's
			config, _, _, _ := gamedata.ReadRotation()
			if first, end, ok := gamedata.RotationPeriod(config, rotation); ok {
				state.period = [2]time.Time{first, end}
				in := func(raw json.RawMessage) bool {
					start, ok := tableWindowStart(raw)
					return ok && !start.Before(first) && start.Before(end)
				}
				for id, row := range shop {
					if _, sold := state.rankGift[id]; !sold && giftOK(row.Genre) && in(row.Time) {
						state.rankGift[id] = 3
					}
				}
				for id, row := range state.rows {
					if _, sold := state.rankPay[id]; !sold && payOK(row) && in(row.Time) {
						state.rankPay[id] = 3
					}
				}
			}
			// and the pack of a pass the rotation runs, whatever the period: the
			// pass screen offers the bonus track only while its pack is on sale
			for _, id := range rotationPassPacks(rotation, passPacks()) {
				if row, known := state.rows[id]; known && payOK(row) {
					if _, sold := state.rankPay[id]; !sold {
						state.rankPay[id] = 3
					}
				}
			}
		}
	}
	for _, id := range config.Keep {
		if _, sold := state.rankGift[id]; !sold {
			state.rankGift[id] = 4
		}
	}
	for _, id := range config.Hide {
		delete(state.rankGift, id)
	}
	for _, id := range config.KeepPay {
		if _, sold := state.rankPay[id]; !sold {
			state.rankPay[id] = 4
		}
	}
	if !config.payPacksSold() {
		clear(state.rankPay)
	}
	// duplicates are only a pack reached twice (base and rotation, the
	// rotation's list and its period): the maps keep one per id. The packs
	// of the rotation's events are each their own, even holding the same
	state.gift = slices.Sorted(maps.Keys(state.rankGift))
	state.pay = slices.Sorted(maps.Keys(state.rankPay))
	// dedupe (2026-12-06: no pack of a kind shows while the one
	// before it is unclaimed): a chronological rotation holds months
	// of events, each with its Limited Build Supplies, Decor Tokens... (r11: 10
	// of each). The packs of the rotation's period with the same box and price
	// are sold one after another: the next shows once the one before reached
	// its purchase limit (schemeChargeList)
	if config.Dedupe {
		kinds := map[string][]uint32{}
		for _, id := range state.gift {
			box := gamedata.IDs(shop[id].EffectArgs)
			if state.rankGift[id] != 3 || len(box) == 0 {
				continue
			}
			key := strings.TrimSpace(itemNames()[box[0]]) + "|" + strconv.Itoa(shop[id].ResourceNum)
			kinds[key] = append(kinds[key], id)
		}
		for _, key := range slices.Sorted(maps.Keys(kinds)) {
			if len(kinds[key]) > 1 {
				state.queues = append(state.queues, kinds[key])
			}
		}
	}
	// the level packs go to the Level tab (package_sort_id 2), the old ones
	// of an event period too ("Lv. 10 Pack (Old)" has 0, so it showed in the
	// first tab)
	for _, id := range state.gift {
		if box := gamedata.IDs(shop[id].EffectArgs); len(box) > 0 && shop[id].SortID != packageSortLevel &&
			strings.HasPrefix(strings.TrimSpace(itemNames()[box[0]]), "Lv.") {
			state.levelTab = append(state.levelTab, id)
		}
	}

	// what else the client would show is hidden (with no real-money packs
	// sold, every one of them)
	if !config.payPacksSold() {
		for id, row := range state.rows {
			if (row.Service == payServiceItem || row.Service == payServicePass || row.Service == payServiceSkin) &&
				tableWindowLive(row.Time, now) {
				state.hidePay = append(state.hidePay, id)
			}
		}
	}
	if config.RotationOnly && !state.period[0].IsZero() { // the official calendar sells its own
		for id, row := range shop {
			if (row.Genre == genreGiftPackage || row.Genre == "gift_package_act") && !slices.Contains(state.gift, id) &&
				!slices.Contains(config.Keep, id) && tableWindowLive(row.Time, now) {
				state.hideGift = append(state.hideGift, id)
			}
		}
		for id, row := range state.rows {
			if config.payPacksSold() && (row.Service == payServiceItem || row.Service == payServicePass || row.Service == payServiceSkin) &&
				!slices.Contains(state.pay, id) && !slices.Contains(config.KeepPay, id) && tableWindowLive(row.Time, now) {
				state.hidePay = append(state.hidePay, id)
			}
		}
	}
	// the Gems tab
	for id, row := range state.rows {
		if !tableWindowLive(row.Time, now) {
			continue
		}
		switch {
		case row.Service == payServiceMonthCard && config.MonthCardFree:
			state.monthCard = append(state.monthCard, id)
		case row.Service == payServiceGem && config.GemsFree && row.Gem > 0:
			state.gemFree = append(state.gemFree, id)
		case row.Service == payServiceGem && config.OilPerGem > 0 && row.Gem > 0:
			state.gemOil[id] = row.Gem * config.OilPerGem
		}
	}
	slices.Sort(state.hideGift)
	slices.Sort(state.hidePay)
	slices.Sort(state.monthCard)
	slices.Sort(state.gemFree)
	return state, nil
}

// rotationPassPacks are the packs (pay ids, sorted) that unlock the bonus
// track of the passes a rotation opens.
func rotationPassPacks(rotation gamedata.RotationEntry, packs map[uint32]passPack) []uint32 {
	opened := map[uint32]bool{}
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			opened[id] = true
		}
	}
	var out []uint32
	for id, pack := range packs {
		if opened[pack.activity] {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func activeRotation() (gamedata.RotationEntry, bool) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return gamedata.RotationEntry{}, false
	}
	return config.Find(config.Active)
}

// tableAlways is whether a table "time" is "always".
func tableAlways(raw json.RawMessage) bool {
	var text string
	return json.Unmarshal(raw, &text) == nil && text == "always"
}

// tableWindowStart is a table "time" window's start ([[[y,m,d],[h,m,s]],
// [...]] or ["timer", ...]); false for "always", "stop" and the rest.
func tableWindowStart(raw json.RawMessage) (time.Time, bool) {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 2 {
		return time.Time{}, false
	}
	var text string
	if json.Unmarshal(parts[0], &text) == nil { // "timer"
		parts = parts[1:]
	}
	var begin [2][3]int
	if len(parts) < 2 || json.Unmarshal(parts[0], &begin) != nil || begin[0][0] == 0 {
		return time.Time{}, false
	}
	return time.Date(begin[0][0], time.Month(begin[0][1]), begin[0][2], begin[1][0], begin[1][1], begin[1][2], 0, gamedata.Zone()), true
}

// tableWindowLive is whether a table "time" sells now or later: "always", or
// a window ([[[y,m,d],[h,m,s]], [...]] or ["timer", ...]) not over yet.
func tableWindowLive(raw json.RawMessage, now time.Time) bool {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text == "always"
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 2 {
		return false
	}
	if json.Unmarshal(parts[0], &text) == nil { // "timer"
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return false
	}
	var end [2][3]int
	if json.Unmarshal(parts[1], &end) != nil {
		return false
	}
	stop := time.Date(end[0][0], time.Month(end[0][1]), end[0][2], end[1][0], end[1][1], end[1][2], 0, gamedata.Zone())
	return !stop.Before(now)
}

// clientRows are the scheme's rows of the client's tables (ClientDerived).
func (state *shopSchemeState) clientRows(set func(table string, id uint32, field string, value any)) {
	config := state.config
	// the packs the client no longer has, whole (local_paytable.go)
	if deleted, err := deletedPayPacks(); err == nil {
		for id, row := range deleted {
			if !slices.Contains(state.pay, id) {
				continue
			}
			for field, value := range row {
				set(payDataTable, id, field, value)
			}
		}
	}
	for _, id := range state.gift {
		if config.NoCountdown {
			set("shop_template", id, "time", "always")
		}
		if config.GemsToPacks {
			set("shop_template", id, "akashi_pick", 0)
		}
	}
	for id, rank := range state.rankGift {
		set("shop_template", id, "mod_rank", rank)
	}
	for _, id := range state.levelTab {
		set("shop_template", id, "package_sort_id", packageSortLevel)
	}
	for _, id := range state.hideGift {
		set("shop_template", id, "time", "stop")
	}
	for _, id := range state.pay {
		if config.NoCountdown {
			set("pay_data_display", id, "time", "always")
		}
		if config.PaidToAkashi {
			set("pay_data_display", id, "akashi_pick", 1)
		}
		if config.MoneyFree {
			set("pay_data_display", id, "discount", 100)
		}
		if drops := state.rows[id].noticeDrops(); drops != nil {
			set("pay_data_display", id, "drop_item", drops)
		}
	}
	for id, rank := range state.rankPay {
		set("pay_data_display", id, "mod_rank", rank)
	}
	for _, id := range state.hidePay {
		set("pay_data_display", id, "time", "stop")
	}
	for _, id := range state.monthCard {
		set("pay_data_display", id, "discount", 100)
	}
	for id, oil := range state.gemOil {
		set("pay_data_display", id, "oil_price", oil)
	}
	for _, id := range state.gemFree {
		set("pay_data_display", id, "discount", 100)
	}
}

// day is the server day of t (days since 1970 in the server's zone).
func schemeDay(t time.Time) uint32 {
	y, m, d := t.In(gamedata.Zone()).Date()
	return uint32(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// payCounts are a commander's purchases of each pack as its limit counts
// them: all of them, or today's for the daily ones (limit_type 4).
func payCounts(ctx context.Context, queries *db.Queries, commanderID uint32, rows map[uint32]payRow, now time.Time) (map[uint32]uint32, error) {
	all, err := queries.ActivityKeyList(ctx, commanderID, shopSchemeActivity, payCountAll)
	if err != nil {
		return nil, err
	}
	today, err := queries.ActivityKeyList(ctx, commanderID, shopSchemeActivity, payCountDay)
	if err != nil {
		return nil, err
	}
	days, err := queries.ActivityKeyList(ctx, commanderID, shopSchemeActivity, payCountDayKey)
	if err != nil {
		return nil, err
	}
	counts := map[uint32]uint32{}
	day := schemeDay(now)
	for id, count := range all {
		if rows[id].LimitType == 4 {
			if days[id] == day {
				counts[id] = today[id]
			}
			continue
		}
		counts[id] = count
	}
	return counts, nil
}

// groupSold is whether pack id is sold out by its group's purchases, as the
// client hides them (ShopsProxy:filterLimitTypeGoods): of a battle UI's packs
// (limit_type 5) one is bought; of a ship's (limit_type 3, limit_arg 1 the
// whole, 2 a half, 3 the other half) the whole or the two halves.
func groupSold(rows map[uint32]payRow, counts map[uint32]uint32, id uint32) bool {
	row := rows[id]
	if row.LimitType != 3 && row.LimitType != 5 {
		return false
	}
	if counts[id] > 0 {
		return true
	}
	for other, count := range counts {
		in := rows[other]
		if count == 0 || in.LimitType != row.LimitType || in.LimitGroup != row.LimitGroup {
			continue
		}
		if row.LimitType == 5 || in.LimitArg == 1 || row.LimitArg == 1 {
			return true
		}
	}
	return false
}

// schemeChargeList fills SC_16105's pay lists from the counted purchases.
func schemeChargeList(ctx context.Context, queries *db.Queries, commanderID uint32, reply *protobuf.SC_16105, now time.Time) error {
	state := shopScheme()
	if state == nil {
		return nil
	}
	counts, err := payCounts(ctx, queries, commanderID, state.rows, now)
	if err != nil {
		return err
	}
	all, err := queries.ActivityKeyList(ctx, commanderID, shopSchemeActivity, payCountAll)
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(all)) {
		if all[id] > 0 && state.rows[id].FirstPayDouble != 0 {
			reply.FirstPayList = append(reply.FirstPayList, id)
		}
		if counts[id] > 0 {
			reply.PayList = append(reply.PayList, &protobuf.SHOPINFO{ShopId: proto.Uint32(id), PayCount: proto.Uint32(counts[id])})
		}
	}
	queuedSoldOut(state, reply)
	return nil
}

// queuedSoldOut reports the packs waiting in a dedupe queue as bought up to
// their limit: the client shows a gem pack only while it can still be bought
// (ShopsProxy:GetAllShowGiftPackages, canPurchase), so of each queue only the
// first one not sold out shows. A pack with no limit can't wait: it shows.
func queuedSoldOut(state *shopSchemeState, reply *protobuf.SC_16105) {
	bought := map[uint32]*protobuf.SHOPINFO{}
	for _, info := range reply.NormalList {
		bought[info.GetShopId()] = info
	}
	for _, queue := range state.queues {
		shown := false
		for _, id := range queue {
			limit := shopTemplate[id].times
			if !shown {
				shown = limit == 0 || bought[id] == nil || bought[id].GetPayCount() < limit
				continue
			}
			if limit == 0 {
				continue
			}
			if info := bought[id]; info != nil {
				info.PayCount = proto.Uint32(limit)
				continue
			}
			info := &protobuf.SHOPINFO{ShopId: proto.Uint32(id), PayCount: proto.Uint32(limit)}
			reply.NormalList = append(reply.NormalList, info)
			bought[id] = info
		}
	}
}

// Results of a scheme purchase (SC_11502): 5002 the usual refusal (the
// purchase went through SC_11503), 6 the pack's limit, 1 not enough oil.
const (
	chargeLimitReached uint32 = 6
	chargeNoOil        uint32 = 1
)

// localCharge is handleCharge's hook (charge.go, CS_11501). The rotation's
// shop answers the purchase itself: free packs and gems for oil, delivered
// through SC_11503, and a reply that is never 0 (0 would make the client call
// the store's SDK and charge real money). Otherwise a real-money pack's
// contents are mailed for free (local_freepacks.go) and the engine refuses
// the purchase as always. It tells whether the reply was sent.
func (game *Game) localCharge(client *connection.Client, req *protobuf.CS_11501) (bool, error) {
	if handled, res := game.shopSchemeCharge(client, req.GetShopId()); handled {
		if res == 0 {
			res = *result(errChargeDisabled)
		}
		return true, client.Send(&protobuf.SC_11502{Result: proto.Uint32(res), PayId: proto.String(""), Url: proto.String(""), OrderSign: proto.String("")})
	}
	game.mailFreePack(client, req.GetShopId())
	return false, nil
}

// shopSchemeCharge buys pack id the scheme sells (free, or gems for oil).
// handled false: not one of them, charge.go goes on as before.
func (game *Game) shopSchemeCharge(client *connection.Client, id uint32) (bool, uint32) {
	state := shopScheme()
	if state == nil {
		return false, 0
	}
	row, ok := state.rows[id]
	free := slices.Contains(state.pay, id) || slices.Contains(state.monthCard, id)
	oil := state.gemOil[id]
	gemsFree := slices.Contains(state.gemFree, id)
	if !ok || (!free && oil == 0 && !gemsFree) {
		return false, 0
	}
	now := time.Now()
	res := *result(errChargeDisabled)
	var what string
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		counts, err := payCounts(tx.ctx, tx.Queries, tx.commanderID, state.rows, now)
		if err != nil {
			return err
		}
		if (row.LimitType == 2 || row.LimitType == 4) && row.LimitArg > 0 && counts[id] >= row.LimitArg {
			res, what = chargeLimitReached, "limit reached"
			return nil
		}
		if groupSold(state.rows, counts, id) {
			res, what = chargeLimitReached, "limit reached: one of its group was bought"
			return nil
		}
		// the Trade License: again only in its last week (monthcard.go)
		if left, _, err := monthCardState(tx.ctx, tx.Queries, tx.commanderID); err != nil {
			return err
		} else if row.Service == payServiceMonthCard && !monthCardBuyable(left, now) {
			res, what = chargeLimitReached, "Trade License still running"
			return nil
		}
		all, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, shopSchemeActivity, payCountAll)
		if err != nil {
			return err
		}
		success := &protobuf.SC_11503{ShopId: proto.Uint32(id), PayId: proto.String(fmt.Sprintf("local-%d-%d", id, now.Unix())), Gem: proto.Uint32(0), GemFree: proto.Uint32(0)}
		if free {
			purchase, ok := openFreePack(id)
			if !ok { // refused, not counted: bought for nothing, it couldn't be bought again
				what = "nothing to deliver (free_packs.json off, or a pack it doesn't know)"
				return nil
			}
			purchase.keepSkin()
			effect, err := tx.applyFreePack(purchase)
			if err != nil {
				return err
			}
			what = "free: " + purchase.pack.Name + effect
		} else {
			if err := tx.SpendResource(ResourceOil, oil); err != nil {
				res, what = chargeNoOil, fmt.Sprintf("not enough oil for %d", oil)
				return nil
			}
			gems := row.Gem + row.ExtraGem
			if row.FirstPayDouble != 0 && all[id] == 0 {
				gems = row.Gem * 2 // the first purchase's double, as the client shows it
			}
			if err := tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeResource), Id: proto.Uint32(ResourceGem), Number: proto.Uint32(gems)}}); err != nil {
				return err
			}
			success.Gem = proto.Uint32(gems)
			what = fmt.Sprintf("%d gems for %d oil", gems, oil)
			if gemsFree {
				what = fmt.Sprintf("%d gems free", gems)
			}
		}
		// count it: all of them, and today's
		day := schemeDay(now)
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, shopSchemeActivity, payCountAll, id, all[id]+1); err != nil {
			return err
		}
		days, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, shopSchemeActivity, payCountDayKey)
		if err != nil {
			return err
		}
		todays, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, shopSchemeActivity, payCountDay)
		if err != nil {
			return err
		}
		today := uint32(0)
		if days[id] == day {
			today = todays[id]
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, shopSchemeActivity, payCountDay, id, today+1); err != nil {
			return err
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, shopSchemeActivity, payCountDayKey, id, day); err != nil {
			return err
		}
		tx.push(success)
		if !free {
			rows, err := tx.ListResources(tx.ctx, tx.commanderID)
			if err != nil {
				return err
			}
			tx.push(&protobuf.SC_11004{ResourceList: resourceList(rows)})
		}
		return nil
	})
	if err != nil {
		logger.WithFields("ShopScheme", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("shop", id)).Warn(err.Error())
		return true, res
	}
	logger.WithFields("ShopScheme", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("shop", id), logger.FieldValue("result", res)).Info(what)
	return true, res
}

// The layer comes in through the engine's extension points.
func init() {
	chargeExt = (*Game).localCharge
	giftSoldOutOfTimeExt = schemeSellsGift
}

// The layer comes in through the engine's extension points.
func init() {
	chargeListExt = schemeChargeList
}
