package game

// The Trade License, the monthly card (motor, 2026-12-07):
// pay_data_display's row with extra_service 2 (Goods.MONTH_CARD). EN
// wiki, Akashi's Shop: "500 Gems immediately on purchase", "a package
// containing 1 Wisdom Cube, 1000 Coins, and 200 Oil, delivered by mail every
// day for 30 days", "can be purchased again starting one week before it would
// run out, extending its duration by another 30 days". The client keeps the
// card as SC_11003.card_list (VipCard.MONTH, left_date) and, after a
// purchase, sets left_date itself the same way (ChargeSuccessCommand: an
// active card 30 days more, else GetZeroTime(), the next midnight, plus 28
// days; VipCard:getLeftDate adds a day); its shop puts the card last while
// more than limit_arg days are left (ChargeDiamondShopView). The gems are the
// purchase's (charge.go); here the card and its daily package.

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	vipCardMonth = 1 // VipCard.MONTH
	// monthCardStore keeps the card: list 1, key 1 its left_date, key 2 the
	// last server day its package was mailed for (days since 1970)
	monthCardStore     = 990000007
	monthCardLeftKey   = 1
	monthCardMailedKey = 2
	monthCardLength    = 30 * 86400 // an active card's extension
	monthCardFirst     = 28 * 86400 // a new card: the next midnight plus this
)

// monthCardConfig is the Trade License's row: its id, the days before the end
// it can be bought again (limit_arg) and the day's package.
type monthCardConfig struct {
	id       uint32
	limitArg int64
	daily    []*protobuf.DROPINFO
}

var monthCard = sync.OnceValue(func() (out monthCardConfig) {
	raw, err := gamedata.ServerFile("pay_data_display.json")
	if err != nil {
		logger.WithFields("MonthCard").Warn("pay_data_display.json: " + err.Error())
		return out
	}
	var rows map[string]struct {
		ExtraService uint32          `json:"extra_service"`
		LimitArg     json.RawMessage `json:"limit_arg"`
		Items        json.RawMessage `json:"extra_service_item"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		logger.WithFields("MonthCard").Warn("pay_data_display.json: " + err.Error())
		return out
	}
	ids := make([]int, 0, len(rows))
	for key := range rows {
		if id, err := strconv.Atoi(key); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	for _, id := range ids {
		row := rows[strconv.Itoa(id)]
		if row.ExtraService != 2 {
			continue
		}
		out.id, out.limitArg = uint32(id), int64(luaNumber(row.LimitArg))
		var items [][]uint32
		_ = json.Unmarshal(row.Items, &items) // "" in the rows without items
		for _, item := range items {
			if len(item) >= 3 && item[2] > 0 {
				out.daily = append(out.daily, dropInfo(item[0], item[1], item[2]))
			}
		}
		break
	}
	return out
})

// monthCardState is the card's left_date (0: never bought) and the last day
// mailed.
func monthCardState(ctx context.Context, queries *db.Queries, commanderID uint32) (left, mailed uint32, err error) {
	kv, err := queries.ActivityKeyList(ctx, commanderID, monthCardStore, 1)
	return kv[monthCardLeftKey], kv[monthCardMailedKey], err
}

// monthCardEnd is when the card runs out (VipCard:getLeftDate).
func monthCardEnd(left uint32) int64 {
	return int64(left) + 86400
}

// monthCardInfo is SC_11003.card_list.
func monthCardInfo(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.CARDINFO, error) {
	left, _, err := monthCardState(ctx, queries, commanderID)
	if err != nil || left == 0 {
		return nil, err
	}
	return []*protobuf.CARDINFO{{Type: proto.Uint32(vipCardMonth), LeftDate: proto.Uint32(left)}}, nil
}

// monthCardBuyable is whether the card can be bought at now: none running,
// or no more than limit_arg days left.
func monthCardBuyable(left uint32, now time.Time) bool {
	end := monthCardEnd(left)
	return left == 0 || end <= now.Unix() || (end-now.Unix())/86400 <= monthCard().limitArg
}

