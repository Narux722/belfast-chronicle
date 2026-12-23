package game

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings" // motor: the readings are told by their name

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The map (NewEducateMapScene, "Go Outside"): the work and travel sites,
// the shipgirls, the random events and the shop, each visit paid with
// action points.

// NewEducateConst.SITE_STATE_TYPE / SITE_NORMAL_TYPE
const (
	neStateEvent  = 1
	neStateNormal = 2
	neStateShip   = 3
	neStateShop   = 4
)

// How much a round's map offers is in no table. neMapEvents are each character's
// events besides the one a series has for the round, counted on several rounds of
// two recordings of the official game.
var neMapEvents = map[uint32]int{1: 4, 2: 3} // motor: they were 3 to both

// neShelf is how many goods Oceana's shop has in each phase and the strongest it
// brings, by the "+" their names end with [wiki JP: "4 on turns 8 to 10, 5 on 11
// to 15 and 6 on 16 to 20, and the stronger ones, with + and ++, come out as
// they grow" (medium); a recording has 5 on turn 11, one with a +].
var neShelf = map[uint32]struct{ goods, plus int }{2: {4, 0}, 3: {5, 1}, 4: {6, 2}} // motor

// neShelfPart is how many goods Explorer's shop has of each kind: two attributes
// or resources, and half of the times two readings or cards besides. Eight shelves
// of a recording of the official game are all so.
const neShelfPart = 2 // motor

// neGoodsCharacter is the character a child2_shop row (which has no
// character column) belongs to: Oceana's goods are below 3000, Explorer's
// 3000 to 3999 (9000 up are endless / test goods, never offered).
func neGoodsCharacter(id uint32) uint32 {
	switch {
	case id < 3000:
		return 1
	case id < 4000:
		return 2
	}
	return 0
}

// works are the current work and travel site levels (NewEducateChar:
// InitSiteData: level 1 until upgraded).
func (state *neState) work(kind uint32) uint32 {
	for _, id := range state.Works {
		if neNormals[id].Type == kind {
			return id
		}
	}
	var first uint32
	for id, normal := range neNormals {
		if normal.Character == state.ID && normal.Type == kind && normal.Level == 1 && (first == 0 || id < first) {
			first = id
		}
	}
	return first
}

// rollShops draws the shop's goods: Oceana's shelf grows with the phase and
// Explorer's is of one or two parts.
func (state *neState) rollShops() []uint32 {
	var shelf []uint32
	if state.ID == 1 { // motor: it was six of any, to both
		size := neShelf[max(state.phase(), 2)]
		shelf = state.drawGoods(size.goods, func(goods neGoodsConfig) bool {
			return len(goods.Name)-len(strings.TrimRight(goods.Name, "+")) <= size.plus
		})
	} else {
		readings := func(goods neGoodsConfig) bool { return goods.Type == neGoodsChoose || goods.Type == neGoodsUpEntry }
		shelf = state.drawGoods(neShelfPart, func(goods neGoodsConfig) bool { return !readings(goods) })
		if rand.IntN(2) == 0 {
			shelf = append(shelf, state.drawGoods(neShelfPart, readings)...)
		}
	}
	slices.Sort(shelf)
	return shelf
}

// drawGoods are some of the character's goods that fit, at random.
func (state *neState) drawGoods(number int, fits func(neGoodsConfig) bool) []uint32 {
	var pool []uint32
	for id, goods := range neGoods { // motor: drawn by kind
		if neGoodsCharacter(id) == state.ID && fits(goods) { // motor: idem
			pool = append(pool, id)
		}
	}
	slices.Sort(pool)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	return pool[:min(len(pool), number)] // motor: as many as asked
}

// rollMap draws a round's map: its events (roundEvents), the shop's goods and
// the shipgirls (roundShips).
func (ne *neGame) rollMap() {
	state := ne.neState
	site := &neSiteCache{Buys: map[uint32]uint32{}}
	if state.unlocked("rand_event") && !state.InTemp && !state.endless() { // motor: nor in endless mode [wiki JP (medium)]
		site.Events = state.roundEvents() // motor: the phase's, it drew them from the whole game's
	}
	if state.unlocked("shop") && neCharShop[state.ID] {
		site.Shops = state.rollShops()
	}
	state.Site = site
	state.SiteShips = nil
	if state.InTemp { // motor: their round is roundShips'
		return
	}
	state.SiteShips = state.roundShips() // motor: they stay some rounds, it drew them on each
}

// handleNewEducateGetMap answers NewEducateGetMapCommand, asked once a
// round: the map's events, shop and shipgirls.
func (game *Game) handleNewEducateGetMap(client *connection.Client, req *protobuf.CS_29060) error {
	var site *protobuf.TBFSMCACHESITE
	var ships []uint32
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		if ne.Site == nil {
			ne.rollMap()
		}
		if ne.Node == 0 && (ne.System == neSysChoose || ne.System == neSysTalent || ne.System == neSysTopic || ne.System == neSysMind) {
			ne.System = neSysMap
		}
		site = ne.siteCache()
		ships = ne.SiteShips
		return nil
	}, func(err error) proto.Message {
		return &protobuf.SC_29061{Result: result(err), FsmSite: site, Characters: ships, Drop: neDrops(nil, nil)}
	})
}

// mapAction checks that the map can be used now: no chain or priority
// state running, not during the schedule.
func (state *neState) mapAction() error {
	if state.Site == nil || state.Node != 0 || len(state.Priority) > 0 || len(state.TarotSelects) > 0 {
		return errRefused
	}
	switch state.System {
	case neSysChoose, neSysTalent, neSysTopic, neSysMind, neSysMap:
		return nil
	}
	return errRefused
}

// handleNewEducateMapNormal answers NewEducateMapNormalCommand, a visit to
// the work or travel site: paid (cost), counted, and its chain gives the
// site's drop_display.
func (game *Game) handleNewEducateMapNormal(client *connection.Client, req *protobuf.CS_29062) error {
	var node uint32
	var drops *protobuf.TBDROPS
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		id := req.GetWorkId()
		normal, ok := neNormals[id]
		if err := ne.mapAction(); err != nil {
			return err
		}
		if !ok || normal.Character != ne.ID || ne.work(normal.Type) != id || !ne.unlocked("out") {
			return errRefused
		}
		if err := ne.pay(neDropsOf(normal.Cost)); err != nil {
			return err
		}
		ne.WorkCounter[id]++
		ne.System = neSysMap
		ne.Site.StateKey, ne.Site.StateVal = neStateNormal, id
		node = normal.Node
		drops = ne.startReward(node, neDropsOf(normal.Drops), neTrigMap, ne.visited(neVisitNormal, id)) // motor: which visit it is
		return nil
	}, func(err error) proto.Message {
		return &protobuf.SC_29063{Result: result(err), FirstNode: proto.Uint32(node), Drop: drops}
	})
}

// handleNewEducateMapEvent answers NewEducateMapEventCommand: a random
// event of the round's map, paid, played once.
func (game *Game) handleNewEducateMapEvent(client *connection.Client, req *protobuf.CS_29064) error {
	var node uint32
	var drops *protobuf.TBDROPS
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		id := req.GetEvent()
		if err := ne.mapAction(); err != nil {
			return err
		}
		if !slices.Contains(ne.Site.Events, id) {
			return errRefused
		}
		event := neEvents[id]
		if err := ne.pay(neDropsOf(event.Cost)); err != nil {
			return err
		}
		ne.EventCount[id]++
		ne.Site.Events = slices.DeleteFunc(ne.Site.Events, func(e uint32) bool { return e == id })
		ne.System = neSysMap
		ne.Site.StateKey, ne.Site.StateVal = neStateEvent, id
		node = event.Node
		drops = ne.startReward(node, nil, neTrigMap, ne.visited(neVisitEvent, id)) // motor: which visit it is
		return nil
	}, func(err error) proto.Message {
		return &protobuf.SC_29065{Result: result(err), FirstNode: proto.Uint32(node), Drop: drops}
	})
}

// handleNewEducateMapShip answers NewEducateMapShipCommand, a talk with a
// shipgirl: paid, she moves to her next level (seen once a round), and the
// chain gives what the visit does.
func (game *Game) handleNewEducateMapShip(client *connection.Client, req *protobuf.CS_29068) error {
	var node uint32
	var drops *protobuf.TBDROPS
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		id := req.GetCharacter()
		ship, ok := neShips[id]
		if err := ne.mapAction(); err != nil {
			return err
		}
		if !ok || !slices.Contains(ne.SiteShips, id) || slices.Contains(ne.Site.Selected, id) || ship.Node == 0 {
			return errRefused
		}
		if err := ne.pay(neDropsOf(ship.Cost)); err != nil {
			return err
		}
		visit := ne.shipVisit(id) // motor: it gave drop_display, a placeholder
		levels := neShipGroups[ship.Group]
		if i := slices.Index(levels, id); i >= 0 && i+1 < len(levels) {
			next := levels[i+1]
			ne.ShipLevels[ship.Group] = next
			ne.SiteShips[slices.Index(ne.SiteShips, id)] = next
			ne.Site.Selected = append(ne.Site.Selected, next)
		}
		ne.System = neSysMap
		ne.Site.StateKey, ne.Site.StateVal = neStateShip, id
		node = ship.Node
		drops = ne.startReward(node, visit, neTrigMap, ne.visited(neVisitShip, id)) // motor: the visit's own (neweducateoutcomes.go)
		return nil
	}, func(err error) proto.Message {
		return &protobuf.SC_29069{Result: result(err), FirstNode: proto.Uint32(node), Drop: drops}
	})
}

// handleNewEducateShopping answers NewEducateShoppingCommand: goods of the
// round's shop, paid with the buffs' discounts (as the client computes
// them), within the goods' limit; the shopping trigger's effects come on
// top.
func (game *Game) handleNewEducateShopping(client *connection.Client, req *protobuf.CS_29066) error {
	var drops *protobuf.TBDROPS
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		id, num := req.GetShop(), int64(req.GetNum())
		goods, ok := neGoods[id]
		if err := ne.mapAction(); err != nil {
			return err
		}
		if !ok || num <= 0 || !slices.Contains(ne.Site.Shops, id) {
			return errRefused
		}
		if goods.Limit != -1 && int64(ne.Site.Buys[id])+num > goods.Limit {
			return errRefused
		}
		cost := ne.goodsCost(id)
		cost.Number *= num
		if err := ne.pay([]neDrop{cost}); err != nil {
			return err
		}
		ne.Site.Buys[id] += uint32(num)
		ne.Site.StateKey, ne.Site.StateVal = neStateShop, 0
		var base []neDrop
		for range num {
			base = append(base, ne.goodsDrops(goods)...)
		}
		before := len(ne.Priority)
		drops = ne.reward(base, neTrigShop, nil)
		for i := range len(ne.Priority) - before {
			ne.Priority[i].FromShop = true
		}
		return nil
	}, func(err error) proto.Message { return &protobuf.SC_29067{Result: result(err), Drop: drops} })
}

// NewEducateGoods.TYPE
const (
	neGoodsBuff    = 1
	neGoodsAttr    = 2
	neGoodsRes     = 3
	neGoodsChoose  = 4
	neGoodsUpEntry = 5
)

// goodsDrops is what one of goods gives: a buff, attributes, resources, a
// choice among readings (goods_id_list's pool) or a reading level-up.
func (state *neState) goodsDrops(goods neGoodsConfig) []neDrop {
	switch goods.Type {
	case neGoodsBuff:
		return []neDrop{{neDropBuff, goods.Goods, max(goods.Num, 1)}}
	case neGoodsAttr:
		return []neDrop{{neDropAttr, goods.Goods, goods.Num}}
	case neGoodsRes:
		return []neDrop{{neDropRes, goods.Goods, goods.Num}}
	case neGoodsChoose:
		var pools []uint32
		_ = json.Unmarshal(goods.GoodsList, &pools)
		var drops []neDrop
		for _, pool := range pools {
			drops = append(drops, neDrop{neDropChoose, pool, max(goods.Num, 1)})
		}
		return drops
	case neGoodsUpEntry:
		return []neDrop{{neDropUpEntry, goods.Goods, max(goods.Num, 1)}}
	}
	return nil
}

// handleNewEducateRefreshShop answers NewEducateRefreshShopCommand: new
// goods, paid with a shop refresh when the character has some left, else
// with funds (gameset child2_shop_refresh_price), counted; funds refreshes
// are capped by child2_shop_refresh_count a round.
func (game *Game) handleNewEducateRefreshShop(client *connection.Client, req *protobuf.CS_29072) error {
	var shops []uint32
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		if err := ne.mapAction(); err != nil {
			return err
		}
		if len(ne.Site.Shops) == 0 && !neCharShop[ne.ID] {
			return errRefused
		}
		if res := ne.resOfType(neResRefreshShop); res != 0 && ne.Res[res] > 0 {
			ne.Res[res]--
		} else {
			if neShopRefreshCount > 0 && ne.Site.Refresh >= neShopRefreshCount {
				return errRefused
			}
			if err := ne.pay([]neDrop{{neDropRes, ne.resOfType(neResMoney), neShopRefreshPrice}}); err != nil {
				return err
			}
			ne.Site.Refresh++
		}
		ne.Site.Shops = ne.rollShops()
		ne.Site.Buys = map[uint32]uint32{}
		shops = ne.Site.Shops
		return nil
	}, func(err error) proto.Message { return &protobuf.SC_29073{Result: result(err), Shops: shops} })
}

// handleNewEducateUpgradeNormalSite answers
// NewEducateUpgradeNormalSiteCommand, sent by the map when a work / travel
// site's special_args holds: the site's next level.
func (game *Game) handleNewEducateUpgradeNormalSite(client *connection.Client, req *protobuf.CS_29070) error {
	return game.neReply(client, req.GetId(), func(tx *Tx, ne *neGame) error {
		id := req.GetWorkId()
		normal, ok := neNormals[id]
		if !ok || normal.Character != ne.ID || ne.work(normal.Type) != id || !ne.match(normal.Upgrade, nil) {
			return errRefused
		}
		var next uint32
		for nid, n := range neNormals {
			if n.Character == ne.ID && n.Type == normal.Type && n.Level == normal.Level+1 {
				next = nid
			}
		}
		if next == 0 {
			return errRefused
		}
		ne.Works = slices.DeleteFunc(ne.Works, func(w uint32) bool { return neNormals[w].Type == normal.Type })
		ne.Works = append(ne.Works, next)
		slices.Sort(ne.Works)
		return nil
	}, func(err error) proto.Message { return &protobuf.SC_29071{Result: result(err)} })
}
