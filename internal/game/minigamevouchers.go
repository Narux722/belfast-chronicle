package game

// The UR vouchers of an event minigame's rounds (motor).
//
// An event with a UR ship in its shop has a page that lists the ways to get
// its vouchers (activity type 115, config_client.taskConfig), and the event's
// minigame is one of them ({5, "Minigame", {91}} in "To You, My Hero", {8,
// "Play a Minigame", {84, 50617}} in "Alliance Before the Hagiobull"). What
// each round shows in the client (mini_game.simple_config_data) has no
// vouchers in those events: the official server gives 15 more with each of
// the seven rounds, 105 in all (EN wiki: "Each round completed will also
// award 15 ... UR Vouchers, to a total of 105", the pages of those two
// events; "stages for a total of 105" in "Light of the Martyrium", "A Rose on
// the High Tower"). Other events' rounds do list them (Manjuu Curling: 15,
// 15, 25, 25, 25) and those give just that.

import (
	"encoding/json"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// miniGameVouchers is how many vouchers a round gives.
const miniGameVouchers = 15

// the entries of a UR exchange page's taskConfig that are a minigame
// [client: view/activity/CorePage/CoreURExchangeTemplatePage.lua MINI_GAME,
// MINI_GAME_ACT]
const (
	urExchangeMiniGame    = 5
	urExchangeMiniGameAct = 8
)

// urVoucher is what an event shop charges for its UR ship.
type urVoucher struct {
	kind, id uint32
}

type urVoucherTables struct {
	// what each UR exchange page's ship costs, by activity
	pages map[uint32]urVoucher
	// the page that lists a minigame, by mini_game id
	games map[uint32]uint32
	// every currency that buys a UR ship
	all map[urVoucher]bool
}

var urVouchers = sync.OnceValues(func() (*urVoucherTables, error) {
	var templates map[uint32]eventActivityTemplate
	var goods map[uint32]struct {
		Kind     uint32 `json:"commodity_type"`
		Ship     uint32 `json:"commodity_id"`
		PaidKind uint32 `json:"resource_category"`
		PaidWith uint32 `json:"resource_type"`
	}
	if err := gamedata.LoadAll(gamedata.Load("activity_template", &templates), gamedata.Load("activity_shop_template", &goods)); err != nil {
		return nil, err
	}
	tables := &urVoucherTables{pages: map[uint32]urVoucher{}, games: map[uint32]uint32{}, all: map[urVoucher]bool{}}
	for _, row := range goods {
		if row.Kind == dropTypeShip && ownableShips[row.Ship].Rarity >= shipRarityUR {
			tables.all[urVoucher{row.PaidKind, row.PaidWith}] = true
		}
	}
	for id, row := range templates {
		if row.Type != activityTypeURExchange {
			continue
		}
		var page struct {
			Goods []uint32            `json:"goodsId"`
			Ways  [][]json.RawMessage `json:"taskConfig"`
		}
		if json.Unmarshal(row.ConfigClient, &page) != nil || len(page.Goods) == 0 {
			continue
		}
		good, ok := goods[page.Goods[0]]
		if !ok {
			continue
		}
		tables.pages[id] = urVoucher{good.PaidKind, good.PaidWith}
		for _, way := range page.Ways {
			var kind uint32
			var games []uint32
			if len(way) < 3 || json.Unmarshal(way[0], &kind) != nil || kind != urExchangeMiniGame && kind != urExchangeMiniGameAct {
				continue
			}
			if json.Unmarshal(way[2], &games) == nil && len(games) > 0 {
				tables.games[games[0]] = id
			}
		}
	}
	return tables, nil
})

// miniGameRoundVouchers is what a round of a hub gives with its event's
// vouchers: the round's own drops, plus the vouchers when the event's UR
// exchange page lists the minigame and its rounds don't show them.
func miniGameRoundVouchers(hub miniGameHubConfig, drops []*protobuf.DROPINFO, now time.Time) ([]*protobuf.DROPINFO, error) {
	tables, err := urVouchers()
	if err != nil {
		return nil, err
	}
	listed, shown := uint32(0), false
	for _, id := range hub.games {
		if page := tables.games[id]; page != 0 {
			listed = page
		}
		for _, drop := range configDrops(miniGames[id].stages) {
			shown = shown || tables.all[urVoucher{drop.GetType(), drop.GetId()}]
		}
	}
	voucher, ok := tables.pages[miniGameVoucherPageExt(hub, listed, now)] // motor: an extension point (motor_ext.go)
	if !ok {
		return drops, nil
	}
	for _, drop := range drops {
		if tables.all[urVoucher{drop.GetType(), drop.GetId()}] {
			drop.Type, drop.Id = proto.Uint32(voucher.kind), proto.Uint32(voucher.id)
		}
	}
	if listed != 0 && !shown {
		drops = append(drops, &protobuf.DROPINFO{Type: proto.Uint32(voucher.kind), Id: proto.Uint32(voucher.id), Number: proto.Uint32(miniGameVouchers)})
	}
	return drops, nil
}
