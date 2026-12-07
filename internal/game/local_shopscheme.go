//go:build !core

package game

// The shop of a rotation (local, 2026-11-30): the
// layout the shop keeps for every rotation, from server/shop_scheme.json.
//
//   - The rotation's real-money packs (rotationPacks: pay_data_display rows
//     starting with its events) are free and in Akashi Recommends
//     (akashi_pick 1, discount 100: the client's isFree, which hides the
//     price and the days left). The purchase is still CS_11501 refused with
//     5002, so nothing is ever charged, not even by a client without mods;
//     the pack is delivered as FreePacks does (its mail and effects) and
//     SC_11503 tells the client it was bought (ChargeSuccessCommand: its
//     count, a monthly card, a skin). The client mod sin-pagos keeps the
//     platform pay away and doesn't show the 5002 as an error.
//   - The gem packs (shop_template gift_package rows) are in Packs
//     (akashi_pick 0), with no end date: the base ones ("always"), the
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
//     priced in oil (oil_per_gem per gem; oil_price, a field of ours the
//     client mod shows).
//   - The purchase limits are the packs' own (limit_type 2 in all, 4 a day),
//     counted here (commander_activity_key_values) and reported in SC_16105.
//
// The client sees all this through `client-tables` (ClientDerived).
// Read at first use: restart after changing shop_scheme.json or the rotation.

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

type shopSchemeConfig struct {
	Enabled       bool     `json:"enabled"`
	MoneyFree     bool     `json:"money_free"`
	PaidToAkashi  bool     `json:"paid_to_akashi"`
	GemsToPacks   bool     `json:"gems_to_packs"`
	RotationOnly  bool     `json:"rotation_only"`
	Permanent     bool     `json:"permanent"`
	Dedupe        bool     `json:"dedupe"`
	NoCountdown   bool     `json:"no_countdown"`
	MonthCardFree bool     `json:"month_card_free"`
	OilPerGem     uint32   `json:"oil_per_gem"`
	Keep          []uint32 `json:"keep"`
	// Hide: gem packs (shop_template ids) hidden whatever else would sell
	// them (2026-12-06: the "Lv. N Pack (Old)")
	Hide []uint32 `json:"hide"`
	KeepPay       []uint32 `json:"keep_pay"`
}

// payRow is what the scheme reads of a pay_data_display row.
type payRow struct {
	Name           string          `json:"name"`
	Time           json.RawMessage `json:"time"`
	Service        uint32          `json:"extra_service"`
	LimitType      uint32          `json:"limit_type"`
	LimitArg       uint32          `json:"limit_arg"`
	Gem            uint32          `json:"gem"`
	ExtraGem       uint32          `json:"extra_gem"`
	FirstPayDouble uint32          `json:"first_pay_double"`
	Items          json.RawMessage `json:"extra_service_item"`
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

func activeRotation() (gamedata.RotationEntry, bool) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return gamedata.RotationEntry{}, false
	}
	return config.Find(config.Active)
}

func compactRaw(raw json.RawMessage) []byte {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return raw
	}
	out, _ := json.Marshal(value)
	return out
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

