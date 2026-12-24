//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_Fireworks: the fireworks (type 92). config_data 4672 = [2 per
// day, [resource 301, 350], 14 fireworks]; making one (cmd 1) costs 350 of
// the resource, goes into data1_list and adds one to the data1 of the
// fireworks' PT page (the item's link_id, 4671); on day 1 two can be made.
func TestEngine_Fireworks(t *testing.T) {
	config := openFrom(t, 4672, activityTypeFirework, 1)
	pt := openFrom(t, 4671, activityTypePTBuff, 1)
	rules := fireworkRulesOf(config)
	if rules.perDay != 2 || rules.resource != 301 || rules.cost != 350 || len(rules.fireworks) != 14 {
		t.Fatalf("config_data de 4672: %+v", rules)
	}
	if fireworkItems()[rules.fireworks[0]] != 4671 {
		t.Fatalf("firework %d links %d, the client says 4671", rules.fireworks[0], fireworkItems()[rules.fireworks[0]])
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	do := func(fire uint32) uint32 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4672), Cmd: proto.Uint32(1), Arg1: proto.Uint32(fire)}).GetResult()
	}
	if r := do(rules.fireworks[0]); r == 0 {
		t.Error("made a firework without Festive Shooting Stars")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, 301, 2000}}))
	})
	if r := do(999); r == 0 {
		t.Error("made a firework that is not the activity's")
	}
	if r := do(rules.fireworks[0]); r != 0 {
		t.Fatalf("first firework: result %d", r)
	}
	if r := do(rules.fireworks[0]); r == 0 {
		t.Error("made the same firework twice")
	}
	if r := do(rules.fireworks[1]); r != 0 {
		t.Fatalf("second firework: result %d", r)
	}
	if r := do(rules.fireworks[2]); r == 0 {
		t.Error("made a third firework on day 1 (it is 2 per day)")
	}
	if s := stateOf(t, game, c.ID, config); len(s.Data1List) != 2 {
		t.Errorf("fireworks done: %v", s.Data1List)
	}
	if s := stateOf(t, game, c.ID, pt); s.Data1 != 2 {
		t.Errorf("the fireworks' PT page counts %d, expected 2", s.Data1)
	}
	if left := fireworksLeft(config, 2, time.Now()); left != 0 {
		t.Errorf("%d left to make today, expected 0", left)
	}
}

// TestEngine_BeachEnvelopes: the board of ten envelopes (type 90, 4616). One
// per day (min(10, day) - data1); opening a spot (cmd 1, arg1) gives a
// config_client reward that has not come out yet: number[1] the reward,
// award_list what it brings; the spot goes to data2_list and the reward to
// data1_list.
func TestEngine_BeachEnvelopes(t *testing.T) {
	config := openFrom(t, 4616, activityTypePacketLottery, 3)
	rewards := packetPrizesOf(config, activityClientConfigs()[4616])
	if len(rewards.drops) != 10 || len(rewards.groups) != 4 {
		t.Fatalf("4616: %d rewards in %d groups; the client says 10 in 4", len(rewards.drops), len(rewards.groups))
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	open := func(place uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4616), Cmd: proto.Uint32(1), Arg1: proto.Uint32(place)})
	}
	won := map[uint32]bool{}
	for _, place := range []uint32{4, 9, 1} {
		reply := open(place)
		if reply.GetResult() != 0 || len(reply.GetNumber()) != 1 {
			t.Fatalf("place %d: result %d number %v rewards %v", place, reply.GetResult(), reply.GetNumber(), reply.GetAwardList())
		}
		reward := reply.GetNumber()[0]
		if won[reward] {
			t.Errorf("reward %d came out twice", reward)
		}
		won[reward] = true
		if d := rewards.drops[reward]; !paysEntries(reply.GetAwardList(), d) {
			t.Errorf("reward %d: it brought %v, config_client says %v", reward, reply.GetAwardList(), d)
		}
	}
	if r := open(4).GetResult(); r == 0 {
		t.Error("opened the same spot twice")
	}
	if r := open(2).GetResult(); r == 0 {
		t.Error("opened a fourth envelope on day 3")
	}
	if r := open(11).GetResult(); r == 0 {
		t.Error("opened a spot the board does not have")
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != 3 || len(s.Data1List) != 3 {
		t.Errorf("data1 %d, rewards %v", s.Data1, s.Data1List)
	}
}

// TestEngine_Shrine: the New Year shrine page (type 63, 5142). The wish is
// made in the minigame (CMD_SPECIAL_GAME op 2 of the ships' cards) and
// counts in the page's data2; cmd 1 gives the year's invitation with the
// last day reached and seven wishes, only once.
func TestEngine_Shrine(t *testing.T) {
	const page, gameShips, gameCaptain = 5142, 61, 62
	hub := miniGames[gameShips].HubID
	if miniGames[gameShips].Type != miniGameTypeShrineShips || miniGames[gameCaptain].HubID != hub {
		t.Fatalf("games %d and %d: %+v", gameShips, gameCaptain, miniGames[gameShips])
	}
	if !shrineGameCounts(miniGames[gameShips]) || shrineGameCounts(miniGames[gameCaptain]) {
		t.Error("in a shrine with cards the cards' wish counts, not the captain's")
	}
	if !shrineGameCounts(miniGames[20]) {
		t.Error("in a shrine without cards (game 20) the captain's wish counts")
	}
	openTestActivity(t, miniGameHub[hub].ActID, activityConfigs[miniGameHub[hub].ActID].Type)
	config := openFrom(t, page, activityTypeShrine, 7)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	claim := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1)})
	}
	if r := claim().GetResult(); r == 0 {
		t.Error("gave the reward without wishes")
	}
	client := fakeClient(c.ID)
	if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(hub), Cmd: proto.Uint32(miniGameSpecial), Args1: []uint32{gameShips, miniGameRequestSave, 0, 1, 74}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_26104](t, client, 26104).GetResult(); r != 0 {
		t.Fatalf("wish in the minigame: result %d", r)
	}
	if s := stateOf(t, game, c.ID, config); s.Data2 != 1 {
		t.Fatalf("data2 %d after a wish", s.Data2)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		// the wishes of the other six days (the minigame gives one per day)
		for i := 0; i < 5; i++ {
			if err := tx.shrineWish(miniGames[gameShips], miniGameRequestSave, time.Now()); err != nil {
				return err
			}
		}
		return tx.shrineWish(miniGames[gameCaptain], miniGameRequestSave, time.Now())
	})
	if r := claim().GetResult(); r == 0 {
		t.Error("gave the reward with six wishes (the captain's does not count)")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.shrineWish(miniGames[gameShips], miniGameRequestSave, time.Now()) })
	reward := claim()
	if reward.GetResult() != 0 || len(reward.GetAwardList()) != 1 || reward.GetAwardList()[0].GetId() != shrinePrizes[page] {
		t.Fatalf("reward: result %d, %v", reward.GetResult(), reward.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != 1 {
		t.Errorf("data1 %d after the reward", s.Data1)
	}
	if r := claim().GetResult(); r == 0 {
		t.Error("gave the reward twice")
	}
	// with seven wishes and the third day, not yet
	early := openFrom(t, 4603, activityTypeShrine, 3)
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, early)
		if err != nil {
			return err
		}
		state.Data2 = 7
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4603), Cmd: proto.Uint32(1)}).GetResult(); r == 0 {
		t.Error("gave the reward on the third day")
	}
	// the five rewards are invitations the client has
	items, err := gamedata.Table[struct {
		Usage string `json:"usage"`
	}]("item_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	for page, reward := range shrinePrizes {
		if activityConfigs[page].Type != activityTypeShrine || items[reward].Usage != "usage_invitation" {
			t.Errorf("page %d (type %d): reward %d is %q", page, activityConfigs[page].Type, reward, items[reward].Usage)
		}
	}
}

// TestEngine_ParkShop: the amusement park shop (type 77, 4606) buys like the
// event shop: cmd 1, the item and the amount, with its cap and its price;
// data1_list and data2_list what was bought.
func TestEngine_ParkShop(t *testing.T) {
	config := openTestActivity(t, 4606, activityTypeShopProgress)
	items := gamedata.IDs(config.ConfigData)
	if len(items) != 9 {
		t.Fatalf("articulos de 4606: %v", items)
	}
	item := eventPages().goods[items[0]]
	if item.Activity != 4606 || item.ResourceCategory != dropTypeResource || item.NumLimit != 1 {
		t.Fatalf("articulo %d: %+v", items[0], item)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	buy := func(id uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4606), Cmd: proto.Uint32(1), Arg1: proto.Uint32(id), Arg2: proto.Uint32(1)})
	}
	if r := buy(items[0]).GetResult(); r == 0 {
		t.Error("bought without the shop's resource")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeResource, item.ResourceType, 5}}))
	})
	purchase := buy(items[0])
	if purchase.GetResult() != 0 || len(purchase.GetAwardList()) != 1 || purchase.GetAwardList()[0].GetId() != item.CommodityID {
		t.Fatalf("purchase: result %d, %v", purchase.GetResult(), purchase.GetAwardList())
	}
	if r := buy(items[0]).GetResult(); r == 0 {
		t.Error("bought more than the item's cap")
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4606), Cmd: proto.Uint32(2), Arg1: proto.Uint32(3)}).GetResult(); r == 0 {
		t.Error("accepted the progress reward, which client 9.3.397 does not have")
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	if err := eventPageInfo(context.Background(), game.DB.Queries, c.ID, config, stateOf(t, game, c.ID, config), info, lists); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(info.GetData1List(), []uint32{items[0]}) || !slices.Equal(info.GetData2List(), []uint32{1}) {
		t.Errorf("data1_list %v, data2_list %v", info.GetData1List(), info.GetData2List())
	}
}

// TestEngine_HotSprings_ResortVouchers: the resort's open-air onsen (4604) opens its nine
// places with the coins of its seven missions, and each gives a voucher: enough for the
// nine things of its shop (4606). Its config_data names no first places, and none could be
// opened.
func TestEngine_HotSprings_ResortVouchers(t *testing.T) {
	const voucher = 290
	pool, shop := openTestActivity(t, 4604, activityTypeHotSpring), openTestActivity(t, 4606, activityTypeShopProgress)
	rules := hotSpringRulesOf(pool)
	if rules.openable != 9 || rules.cost != 100 || rules.first != 0 || rules.gives != voucher {
		t.Fatalf("4604's config_data: %+v, the client says 9 places at 100, and the voucher %d", rules, voucher)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 59370, 6*120 + 180}}))
	})
	for place := range 9 {
		reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(pool.ID), Cmd: proto.Uint32(1)})
		if reply.GetResult() != 0 || givenOf(reply.GetAwardList(), dropTypeResource, voucher) != 1 {
			t.Fatalf("place %d: result %d, gives %v", place+1, reply.GetResult(), reply.GetAwardList())
		}
	}
	if reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(pool.ID), Cmd: proto.Uint32(1)}); reply.GetResult() == 0 {
		t.Error("a tenth place is opened")
	}
	price := uint32(0)
	for _, id := range gamedata.IDs(shop.ConfigData) {
		goods := eventPages().goods[id]
		if goods.ResourceType != voucher {
			t.Errorf("%d is sold for %d", id, goods.ResourceType)
		}
		price += goods.ResourceNum * goods.NumLimit
	}
	if price != 9 {
		t.Errorf("the whole shop takes %d vouchers, and the places give 9", price)
	}
}

// TestEngine_WorldInPainting: World Within the Painting (type 79, 4667). The
// points arrive as drops of the board's items; cmd 1 discovers a cell (the
// first anywhere, the others next to a discovered one) and the chests give
// a red envelope; cmd 2 places a milestone on discovered cells. All the
// cells give Hai Chi and all the milestones Hai Tien.
func TestEngine_WorldInPainting(t *testing.T) {
	config := openTestActivity(t, 4667, activityTypeWorldInPicture)
	envelopes := openTestActivity(t, 4665, activityTypeRedPackets)
	id, board := worldPictureGridOf(config)
	if id != 2 || len(board.Map) != 2 || board.Map[0]*board.Map[1] != 35 || len(board.Box) != 9 || len(board.Zone) != 7 {
		t.Fatalf("board %d: %+v", id, board)
	}
	if p := worldPictureItems()[board.TicketItem]; p.activity != 4667 || p.landmark {
		t.Fatalf("item de exploracion: %+v", p)
	}
	rows, columns := board.Map[0], board.Map[1]
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4667), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	if r := op(worldPictureTurn, 3, 4).GetResult(); r == 0 {
		t.Error("discovered a cell without points")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, board.TicketItem, 35}, {dropTypeVItem, board.ExploreItem, 7}}))
	})
	if s := stateOf(t, game, c.ID, config); s.Data2 != 35 || s.Data3 != 7 {
		t.Fatalf("points: exploration %d, milestones %d", s.Data2, s.Data3)
	}
	// the first cell, a chest: a red envelope
	first := op(worldPictureTurn, 3, 4)
	if first.GetResult() != 0 || len(first.GetAwardList()) != 1 || first.GetAwardList()[0].GetType() != dropTypeVItem || redPacketItems()[first.GetAwardList()[0].GetId()] != 4665 {
		t.Fatalf("first cell (chest): result %d, %v", first.GetResult(), first.GetAwardList())
	}
	if r := op(worldPictureTurn, 1, 1).GetResult(); r == 0 {
		t.Error("discovered a cell that touches no discovered one")
	}
	if r := op(worldPictureTurn, 3, 4).GetResult(); r == 0 {
		t.Error("discovered the same cell twice")
	}
	if r := op(worldPictureDraw, 1, 0).GetResult(); r == 0 {
		t.Error("placed a milestone on an undiscovered cell")
	}
	discovered := map[[2]uint32]bool{{3, 4}: true}
	var last *protobuf.SC_11203
	for len(discovered) < 35 {
		progress := false
		for f := uint32(1); f <= rows; f++ {
			for col := uint32(1); col <= columns; col++ {
				if discovered[[2]uint32{f, col}] || !(discovered[[2]uint32{f + 1, col}] || discovered[[2]uint32{f - 1, col}] || discovered[[2]uint32{f, col + 1}] || discovered[[2]uint32{f, col - 1}]) {
					continue
				}
				last = op(worldPictureTurn, f, col)
				if last.GetResult() != 0 {
					t.Fatalf("cell (%d, %d): result %d", f, col, last.GetResult())
				}
				discovered[[2]uint32{f, col}] = true
				progress = true
			}
		}
		if !progress {
			t.Fatal("the board cannot be walked")
		}
	}
	withShip := false
	for _, d := range last.GetAwardList() {
		withShip = withShip || d.GetType() == dropTypeShip && d.GetId() == worldPictureShips[2][0]
	}
	if !withShip {
		t.Errorf("the last cell did not give the ship: %v", last.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, envelopes); s.Data1 != 9 {
		t.Errorf("red envelopes from the nine chests: %d", s.Data1)
	}
	for milestone := uint32(1); milestone <= 7; milestone++ {
		r := op(worldPictureDraw, milestone, 0)
		if r.GetResult() != 0 {
			t.Fatalf("milestone %d: result %d", milestone, r.GetResult())
		}
		if milestone == 7 && (len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetId() != worldPictureShips[2][1]) {
			t.Errorf("the last milestone did not give the ship: %v", r.GetAwardList())
		}
	}
	if r := op(worldPictureDraw, 1, 0).GetResult(); r == 0 {
		t.Error("placed the same milestone twice")
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	worldPictureInfo(config, info, lists[4667])
	if s := stateOf(t, game, c.ID, config); info.GetData1() != 2 || len(info.GetData2List()) != 7 || len(s.Data1List) != 35 || s.Data2 != 0 || s.Data3 != 0 {
		t.Errorf("data1 %d, milestones %v, cells %d, points %d and %d", info.GetData1(), info.GetData2List(), len(s.Data1List), s.Data2, s.Data3)
	}
}

// TestEngine_IslandCamp: Uncharted Summer's island camp: buildings (type 97,
// 4850) with the squad's daily handout, workbench (type 96, 4862) and gifts
// (type 99, 4851), on the materials bag (type 41, 4852, drop type 1002).
func TestEngine_IslandCamp(t *testing.T) {
	const bag, camp, workbench, gifts, typeDrop = 4852, 4850, 4862, 4851, 1002
	openTestActivity(t, bag, activityTypeVirtualBag)
	config := openTestActivity(t, camp, activityTypeBuildingBuff2)
	openTestActivity(t, workbench, activityTypeWorkbench)
	openTestActivity(t, gifts, activityTypeSculpture)
	if buildingIDs, daily := campRulesOf(config); len(buildingIDs) != 4 || buildingIDs[0] != 23 || len(daily) != 2 || daily[0][2] != 100 || config.ConfigID != 27 {
		t.Fatalf("camp rules: %v %v, config_id %d", buildingIDs, daily, config.ConfigID)
	}
	if len(workbenchRecipes()) != 31 || len(sculptureGifts()) != 8 || benefitEffects()[127] != 10 {
		t.Fatalf("tables: %d recipes, %d gifts, buff 127's effect %d", len(workbenchRecipes()), len(sculptureGifts()), benefitEffects()[127])
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	lists := func(act, list uint32) map[uint32]uint32 {
		all, err := activityKeyValues(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[uint32]uint32{}
		for _, e := range all[act][list] {
			out[e.GetKey()] = e.GetValue()
		}
		return out
	}
	op := func(act, cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	// the day's handout: 100 wood and 10 ore, once per day
	r := op(camp, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 2 || r.GetAwardList()[0].GetNumber() != 100 || r.GetAwardList()[1].GetNumber() != 10 {
		t.Fatalf("the day's handout: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if b := lists(bag, virtualBagList); b[1] != 100 || b[3] != 10 {
		t.Fatalf("bag after the handout: %v", b)
	}
	if r := op(camp, 2, 0, 0); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("second handout of the day: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	// recipe 1 asks for the workbench (24) at level 2
	if r := op(workbench, 1, 1, 1); r.GetResult() == 0 {
		t.Error("made a locked recipe")
	}
	// the even buildings: 20 wood each
	if r := op(camp, 1, 23, 0); r.GetResult() != 0 {
		t.Fatalf("raising building 23: result %d", r.GetResult())
	}
	if r := op(camp, 1, 23, 0); r.GetResult() == 0 {
		t.Error("raised a building above the camp's level")
	}
	if r := op(camp, 1, 1, 0); r.GetResult() == 0 {
		t.Error("a building of another page went up")
	}
	for _, e := range []uint32{24, 25, 26} {
		if r := op(camp, 1, e, 0); r.GetResult() != 0 {
			t.Fatalf("raising building %d: result %d", e, r.GetResult())
		}
	}
	if n := lists(camp, buildingLevelList); n[23] != 2 || n[26] != 2 || n[27] != 2 {
		t.Fatalf("levels: %v", n)
	}
	if b := lists(bag, virtualBagList); b[1] != 20 {
		t.Fatalf("wood after four upgrades: %v", b)
	}
	if r := op(camp, 1, 23, 0); r.GetResult() == 0 {
		t.Error("raised a building without the quality wood")
	}
	// what the game reads: the levels of the four and the camp's (27)
	info := &protobuf.ACTIVITYINFO{}
	all, _ := activityKeyValues(ctx, game.DB.Queries, c.ID)
	campInfo(config, info, all[camp])
	if l := info.GetDate1KeyValueList(); len(l) != 2 || len(l[1].GetValueList()) != 5 || l[1].GetValueList()[4].GetKey() != 27 || l[1].GetValueList()[4].GetValue() != 2 {
		t.Fatalf("camp info: %v", info)
	}
	// the workbench: 4 wood for each quality wood
	r = op(workbench, 1, 1, 5)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != typeDrop || r.GetAwardList()[0].GetId() != 2 || r.GetAwardList()[0].GetNumber() != 5 {
		t.Fatalf("making 5 quality wood: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if b, done := lists(bag, virtualBagList), lists(workbench, workbenchUseList); b[1] != 0 || b[2] != 5 || done[1] != 5 {
		t.Fatalf("bag %v, made %v", b, done)
	}
	if r := op(workbench, 1, 1, 1); r.GetResult() == 0 {
		t.Error("made a recipe without materials")
	}
	if r := op(workbench, 1, 7, 1); r.GetResult() == 0 {
		t.Error("made a recipe that asks for the workbench at level 3")
	}
	// a gift: 10 red gems, four steps, the reward at the end
	if r := op(gifts, 1, 1, 1); r.GetResult() == 0 {
		t.Error("started a gift without gems")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{typeDrop, 6, 10}})) })
	if r := op(gifts, 1, 1, 2); r.GetResult() == 0 {
		t.Error("skipped a step of the gift")
	}
	for step := uint32(1); step <= 4; step++ {
		r := op(gifts, 1, 1, step)
		if r.GetResult() != 0 || (step == 4) != (len(r.GetAwardList()) == 3) {
			t.Fatalf("gift, step %d: result %d, %v", step, r.GetResult(), r.GetAwardList())
		}
	}
	if b, e := lists(bag, virtualBagList), lists(gifts, sculptureStateList); b[6] != 0 || e[1] != 4 {
		t.Fatalf("gems %v, state %v", b, e)
	}
	if r := op(gifts, 1, 1, 5); r.GetResult() == 0 {
		t.Error("an extra step on a finished gift")
	}
	// the next day, with the four buildings at level 2: 40 % more
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 = uint32(time.Now().Add(-48 * time.Hour).Unix())
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	r = op(camp, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 2 || r.GetAwardList()[0].GetNumber() != 140 || r.GetAwardList()[1].GetNumber() != 14 {
		t.Fatalf("handout with the buildings at level 2: result %d, %v", r.GetResult(), r.GetAwardList())
	}
}

// TestEngine_Delivery1006: a mission that delivers an item of an activity's
// bag (sub_type 1006, types 6 and 16) counts what is in the bag up to
// target_num and deducts it on claiming: the island's hot springs (18800)
// and the Atelier of Ryza's materials (24185) never advanced.
func TestEngine_Delivery1006(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	for _, id := range []uint32{18800, 24185} {
		config, ok := taskConfigs[id]
		if !ok {
			t.Fatalf("no task %d", id)
		}
		ryza, activity, item, countRows, ok := vitemTask(config)
		if !ok || countRows == 0 {
			t.Fatalf("%d: not read as a 1006 delivery", id)
		}
		give := func(n uint32) {
			inTx(t, game, c.ID, func(tx *Tx) error {
				if ryza {
					return tx.addAtelierItem(item, n)
				}
				return tx.addActivityItem(activity, item, n)
			})
		}
		give(countRows - 1)
		if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != countRows-1 {
			t.Fatalf("%d with %d of %d: progress %d (computed %v, %v)", id, countRows-1, countRows, p, ok, err)
		}
		give(5)
		if p, _, _ := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); p != countRows {
			t.Fatalf("%d with more than enough: progress %d, wanted %d", id, p, countRows)
		}
		inTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.spendVitemTask(config)
			return err
		})
		if p, _, _ := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); p != 4 {
			t.Errorf("%d after claiming: %d left, wanted 4", id, p)
		}
	}
}
