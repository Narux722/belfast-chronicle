package game

// What an event page changes and the client can't work out by itself comes with
// the operation, not at the next login.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// operateHearing sends a CS_11202 that must go well and returns the progress of
// the event missions that came with it (SC_20202), by mission.
func operateHearing(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) map[uint32]uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	heard := map[uint32]uint32{}
	for _, sent := range sentPackets(t, client) {
		switch message := sent.Msg.(type) {
		case *protobuf.SC_11203:
			if message.GetResult() != 0 {
				t.Fatalf("%d, cmd %d: result %d", req.GetActivityId(), req.GetCmd(), message.GetResult())
			}
		case *protobuf.SC_20202:
			for _, activity := range message.GetInfo() {
				for _, task := range activity.GetTasks() {
					heard[task.GetId()] = task.GetProgress()
				}
			}
		}
	}
	return heard
}

// heardOf is whether one of the missions of a sub type came.
func heardOf(heard map[uint32]uint32, subType uint32) bool {
	for id := range heard {
		if taskConfigs[id].SubType == subType {
			return true
		}
	}
	return false
}

// TestEngine_LiveEvents_InnMissions: raising a place of the Springtide Inn
// (50434) moves the mission that asks for it (50442) there and then: the
// operation spends the inn's own coins, which is no task event.
func TestEngine_LiveEvents_InnMissions(t *testing.T) {
	config := openInn(t)
	openTasks(t, 50442)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	coin := tables.configs[config.ID].coinItem()
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addTownCoins(coin, 20000, time.Now()) })
	raised := false
	for group, place := range innOf(t, game, c.ID, config).places {
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(config.ID), Cmd: proto.Uint32(2), Arg1: proto.Uint32(place)}); err != nil {
			t.Fatal(err)
		}
		if firstOne[*protobuf.SC_11203](t, client, 11203).GetResult() != 0 {
			continue
		}
		raised = true
		heard := false
		for _, sent := range sentPackets(t, client) {
			if message, ok := sent.Msg.(*protobuf.SC_20202); ok {
				for _, activity := range message.GetInfo() {
					heard = heard || activity.GetActId() == 50442 && len(activity.GetTasks()) > 0
				}
			}
		}
		if !heard {
			t.Errorf("place %d of group %d raised and no mission of 50442 came", place, group)
		}
	}
	if !raised {
		t.Error("no place could be raised")
	}
}

// TestEngine_LiveEvents_TurntableMissions: a letter of the ninja's turntable
// done (5096) moves the missions that count them (5094).
func TestEngine_LiveEvents_TurntableMissions(t *testing.T) {
	config := openFrom(t, 5096, activityTypeTurntable, 2)
	openTasks(t, 5094)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	row := turningRows()[config.ConfigID]
	reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(1), Arg1: proto.Uint32(1)})
	if reply.GetResult() != 0 {
		t.Fatalf("opening a letter: result %d", reply.GetResult())
	}
	for _, id := range row.TaskTable[reply.GetNumber()[0]-1] {
		if _, err := game.DB.SubmitTask(t.Context(), db.SubmitTaskParams{SubmitTime: uint32(time.Now().Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if heard := operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(2)}); !heardOf(heard, taskSubTurntableDays) {
		t.Errorf("a letter done and no mission that counts them came: %v", heard)
	}
}

// TestEngine_LiveEvents_PuzzleConnectMissions: a request of "Help me, Miss
// Lala!" connected (5691) moves the event's mission for it (5682).
func TestEngine_LiveEvents_PuzzleConnectMissions(t *testing.T) {
	openMissLala(t, 3)
	openTasks(t, 5682)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(441, 5000) })
	request := proto.Uint32(1)
	for _, step := range []uint32{1, 2} {
		operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5691), Cmd: proto.Uint32(step), Arg1: request})
	}
	if heard := operateHearing(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5691), Cmd: proto.Uint32(3), Arg1: request}); !heardOf(heard, taskSubPuzzleConnectReq) {
		t.Errorf("a request connected and its mission didn't come: %v", heard)
	}
}

// loginInfo is an activity as the login says it.
func loginInfo(t *testing.T, game *Game, commanderID, activity uint32) *protobuf.ACTIVITYINFO {
	t.Helper()
	commander, err := game.DB.GetCommander(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := game.activityList(t.Context(), commander)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == activity {
			return info
		}
	}
	t.Fatalf("the login doesn't list %d", activity)
	return nil
}

// TestEngine_LiveEvents_ToldAsTheLogin: SC_11201 replaces the client's activity,
// so it says all the login says of it. The buff of "Castle of Celebrations"
// (142, which 4964's points give) was gone with the next points.
func TestEngine_LiveEvents_ToldAsTheLogin(t *testing.T) {
	game := newGame(t)
	for _, check := range []struct {
		name     string
		activity uint32
		before   func(tx *Tx) error
		after    func(tx *Tx) error
	}{
		{"points on a page with a buff", 4964,
			func(tx *Tx) error { return tx.addActivityBuff(142, time.Now()) },
			func(tx *Tx) error {
				return tx.creditResourcePT(eventPages().pts[activityConfigs[4964].ConfigID].Pt, 100)
			}},
		{"points of a ranking", 51218,
			func(tx *Tx) error { return tx.AddVirtualItem(66141, 500) },
			func(tx *Tx) error { return tx.spendPTItem(66141, 100, time.Now()) }},
		{"a castle's dice", 5055, nil,
			func(tx *Tx) error { return tx.addCastleDice(59496, 2, time.Now()) }},
		{"a dojo's points", 5099, nil,
			func(tx *Tx) error { return tx.addTrainPoints(59507, 3, time.Now()) }},
		{"a letter of the OPA", 51131, nil,
			func(tx *Tx) error { return tx.addPacmanItem(68694, 1, time.Now()) }},
		{"a frontier town", 5523, nil,
			func(tx *Tx) error { return tx.pushFrontier(activityConfigs[5523]) }},
		{"a pass bought with bonus levels claimed", 7020,
			func(tx *Tx) error { return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 7020, passPaidList, 100, 1) },
			func(tx *Tx) error { _, err := tx.UnlockCruisePaid(1019); return err }},
		// the ones the login says otherwise than as they are kept
		{"the month's log-in", 6, nil,
			func(tx *Tx) error {
				state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, activityConfigs[6])
				if err != nil {
					return err
				}
				return tx.tellActivity(activityConfigs[6], state, time.Now())
			}},
		{"a list of missions by day", 50296,
			func(tx *Tx) error {
				_, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, gamedata.IDs(activityConfigs[50296].ConfigData), uint32(time.Now().Unix()))
				return err
			},
			func(tx *Tx) error {
				state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, activityConfigs[50296])
				if err != nil {
					return err
				}
				return tx.tellActivity(activityConfigs[50296], state, time.Now())
			}},
	} {
		t.Run(check.name, func(t *testing.T) {
			openTestActivity(t, check.activity, activityConfigs[check.activity].Type)
			if check.activity == 51218 {
				openTestActivity(t, 51217, activityConfigs[51217].Type)
			}
			c := newTestCommander(t, game.DB, time.Now())
			if check.before != nil {
				inTx(t, game, c.ID, check.before)
			}
			tx, _ := inTx(t, game, c.ID, check.after)
			told := false
			for _, push := range slices.Concat(tx.pushes, tx.pushesAfterReply) {
				if message, ok := push.(*protobuf.SC_11201); ok && message.GetActivityInfo().GetId() == check.activity {
					told = true
					if login := loginInfo(t, game, c.ID, check.activity); !proto.Equal(message.GetActivityInfo(), login) {
						t.Errorf("told   %v\nlogin  %v", message.GetActivityInfo(), login)
					}
				}
			}
			if !told {
				t.Error("nothing told")
			}
		})
	}
}

// calledName is the name of the function expr calls, "" if it is no call.
func calledName(expr ast.Expr) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return ""
	}
	switch name := call.Fun.(type) {
	case *ast.Ident:
		return name.Name
	case *ast.SelectorExpr:
		return name.Sel.Name
	}
	return ""
}

// TestEngine_LiveEvents_OneWayToTell: every SC_11201 is built whole
// (wholeActivityInfo), so none can leave out what another keeps. What each one
// carries has to be what that function gave, straight or through a variable, and
// nothing else in the package calls activityInfo, the part of it the state has.
func TestEngine_LiveEvents_OneWayToTell(t *testing.T) {
	const whole = "wholeActivityInfo"
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	set, told := token.NewFileSet(), 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			// what each variable of the declaration is given
			given := map[string][]string{}
			ast.Inspect(decl, func(node ast.Node) bool {
				assign, ok := node.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for i, left := range assign.Lhs {
					variable, ok := left.(*ast.Ident)
					if !ok {
						continue
					}
					from := assign.Rhs[min(i, len(assign.Rhs)-1)]
					given[variable.Name] = append(given[variable.Name], calledName(from))
				}
				return true
			})
			ast.Inspect(decl, func(node ast.Node) bool {
				if expr, ok := node.(ast.Expr); ok && calledName(expr) == "activityInfo" {
					if function, ok := decl.(*ast.FuncDecl); !ok || function.Name.Name != whole {
						t.Errorf("%s builds an activity without what is kept elsewhere", set.Position(node.Pos()))
					}
				}
				message, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				kind, ok := message.Type.(*ast.SelectorExpr)
				if !ok || kind.Sel.Name != "SC_11201" {
					return true
				}
				told++
				from := []string{""}
				for _, element := range message.Elts {
					field, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if key, ok := field.Key.(*ast.Ident); !ok || key.Name != "ActivityInfo" {
						continue
					}
					from = []string{calledName(field.Value)}
					if variable, ok := field.Value.(*ast.Ident); ok {
						from = given[variable.Name]
					}
				}
				if len(from) == 0 || slices.ContainsFunc(from, func(name string) bool { return name != whole }) {
					t.Errorf("%s tells an activity that %s didn't build (%q)", set.Position(node.Pos()), whole, from)
				}
				return true
			})
		}
	}
	if told == 0 {
		t.Error("nothing in the package sends SC_11201")
	}
}

// toldData1 are the data1 a request tells of an activity, in order.
func toldData1(tx *Tx, activity uint32) (told []uint32) {
	for _, push := range slices.Concat(tx.pushes, tx.pushesAfterReply) {
		if message, ok := push.(*protobuf.SC_11201); ok && message.GetActivityInfo().GetId() == activity {
			told = append(told, message.GetActivityInfo().GetData1())
		}
	}
	return told
}

// TestEngine_LiveEvents_OutfitsBought: each of the outfits of Akashi's Fire Sale
// bought unlocks a tier, and the year's lucky bags count as one each: both of 2024
// (153 and 154, its convert_pay and the EN notice of 2024-11-14), as the skin a
// voucher of that year gives. The page's own claim pays it.
func TestEngine_LiveEvents_OutfitsBought(t *testing.T) {
	const page, voucher = 5653, 59558
	config := openTestActivity(t, page, activityTypePTBuff)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	shops := gamedata.IDs(config.ConfigData)
	if bags := outfitBags(config); len(shops) < 2 || len(bags) != 2 || bags[153] != 1 || bags[154] != 1 {
		t.Fatalf("the page lists %d outfits and the bags %v", len(shops), bags)
	}
	buy := func(shop uint32) []uint32 {
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.outfitBought(shop, false, time.Now()) })
		return toldData1(tx, page)
	}
	if told := buy(shops[0]); !slices.Equal(told, []uint32{1}) {
		t.Errorf("the first outfit tells %v", told)
	}
	if told := buy(1); told != nil {
		t.Errorf("an outfit it doesn't list tells %v", told)
	}
	for i, bag := range []uint32{153, 154, 145} { // the last, the bag of another year
		want := []uint32{uint32(i + 2)}
		if bag == 145 {
			want = nil
		}
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.CountCouponPack(bag); return err })
		if told := toldData1(tx, page); !slices.Equal(told, want) {
			t.Errorf("the bag %d tells %v, want %v", bag, told, want)
		}
	}
	// the voucher: its skin counts, and one that gives none doesn't
	use := itemUses[voucher]
	if use.usage != usageSkinSelect || len(use.skin.skins) == 0 {
		t.Fatalf("the voucher %+v", use)
	}
	var used *Tx
	redeem := func(skin uint32) error {
		return game.DB.InTx(t.Context(), func(queries *db.Queries) error {
			used = newTx(t.Context(), queries, c.ID)
			_, err := used.skinItemDrops(1, []uint32{skin}, use)
			return err
		})
	}
	if err := redeem(use.skin.skins[0]); err != nil || !slices.Equal(toldData1(used, page), []uint32{4}) {
		t.Errorf("the voucher's skin: %v, tells %v", err, toldData1(used, page))
	}
	if err := redeem(1); err == nil || toldData1(used, page) != nil {
		t.Errorf("a skin it doesn't have: %v, tells %v", err, toldData1(used, page))
	}
	if login := loginInfo(t, game, c.ID, page).GetData1(); login != 4 {
		t.Errorf("%d outfits at the login, want 4", login)
	}
}

// TestEngine_LiveEvents_OutfitFromTheShop: an outfit counts for Akashi's Fire Sale
// when it is bought in the skin shop (CS_16001) and with a coupon of the event
// (5080, CS_11202), which are two purchases of their own; the page comes with
// each. One the shop refuses doesn't count.
func TestEngine_LiveEvents_OutfitFromTheShop(t *testing.T) {
	const page, coupons = 5081, 5080
	game := newGame(t)
	openTestActivity(t, page, activityTypePTBuff)
	discount := eventPages().discounts[coupons]
	c := newTestCommander(t, game.DB, time.Now())
	var outfits []uint32
	for _, id := range gamedata.IDs(activityConfigs[page].ConfigData) {
		goods := shopTemplate[id]
		if len(outfits) == 2 || goods.Genre != genreSkinShop || goods.level > 1 || !slices.Contains(discount.ShopList, id) {
			continue
		}
		old := goods
		goods.Time = gamedata.Window{Always: true}
		shopTemplate[id] = goods
		t.Cleanup(func() { shopTemplate[id] = old })
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(goods.ResourceType, uint32(goods.ResourceNum)) })
		outfits = append(outfits, id)
	}
	if len(outfits) != 2 {
		t.Fatalf("the page and the coupon share %d outfits of the shop", len(outfits))
	}
	// what the page is told after the answer, whose result it gives
	hear := func(client *connection.Client) (result uint32, told []uint32) {
		t.Helper()
		result = ^uint32(0)
		for _, sent := range sentPackets(t, client) {
			switch message := sent.Msg.(type) {
			case *protobuf.SC_16002:
				result = message.GetResult()
			case *protobuf.SC_11203:
				result = message.GetResult()
			case *protobuf.SC_11201:
				if message.GetActivityInfo().GetId() == page && result == 0 {
					told = append(told, message.GetActivityInfo().GetData1())
				}
			}
		}
		return result, told
	}
	shop := func(id uint32) (uint32, []uint32) {
		client := fakeClient(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		return hear(client)
	}
	if result, told := shop(outfits[0]); result != 0 || !slices.Equal(told, []uint32{1}) {
		t.Errorf("bought in the shop: result %d, the page is told %v", result, told)
	}
	if result, told := shop(outfits[0]); result == 0 || told != nil {
		t.Errorf("bought again: result %d, the page is told %v", result, told)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(discount.ItemID, 1) })
	openTestActivity(t, coupons, activityTypeSkinCoupon)
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(coupons), Cmd: proto.Uint32(1), Arg1: proto.Uint32(outfits[1])}); err != nil {
		t.Fatal(err)
	}
	if result, told := hear(client); result != 0 || !slices.Equal(told, []uint32{2}) {
		t.Errorf("bought with a coupon: result %d, the page is told %v", result, told)
	}
	if login := loginInfo(t, game, c.ID, page).GetData1(); login != 2 {
		t.Errorf("%d outfits at the login, want 2", login)
	}
}

// TestEngine_LiveEvents_CouponEarned: an outfit bought at its full price, or a
// lucky bag, earns a coupon to claim on the page (50239, Black Friday 2025),
// which the client reads only from the activity.
func TestEngine_LiveEvents_CouponEarned(t *testing.T) {
	const page = 50239
	game := newGame(t)
	openTestActivity(t, page, activityTypeSkinCouponCounting)
	lists := configDataLists(activityConfigs[page].ConfigData)
	c := newTestCommander(t, game.DB, time.Now())
	tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.outfitBought(lists[1][0], false, time.Now()) })
	if told := toldData1(tx, page); !slices.Equal(told, []uint32{1}) {
		t.Errorf("an outfit tells %v", told)
	}
	tx, _ = inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.CountCouponPack(lists[0][0]); return err })
	if told := toldData1(tx, page); !slices.Equal(told, []uint32{2}) {
		t.Errorf("a lucky bag tells %v", told)
	}
	if login := loginInfo(t, game, c.ID, page).GetData1(); login != 2 {
		t.Errorf("%d coupons at the login", login)
	}
}

// TestEngine_LiveEvents_CouponsOfTheEvent: the outfits bought before the event, or with a
// coupon, earn none in it; the coupons claimed stay claimed, and the next outfit gives one.
func TestEngine_LiveEvents_CouponsOfTheEvent(t *testing.T) {
	const page = 50239
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	lists := configDataLists(activityConfigs[page].ConfigData)
	closeTestActivity(t, page)
	buy := func(shop uint32, coupon bool) {
		t.Helper()
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.outfitBought(shop, coupon, time.Now()) })
	}
	buy(lists[1][0], false)
	buy(lists[1][1], false)
	config := openTestActivity(t, page, activityTypeSkinCouponCounting)
	left := func() uint32 { return loginInfo(t, game, c.ID, page).GetData1() }
	claim := func() uint32 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1)}).GetResult()
	}
	if left() != 0 || claim() == 0 {
		t.Errorf("%d coupons for the outfits of before", left())
	}
	buy(lists[1][2], true)
	if left() != 0 {
		t.Errorf("%d coupons for an outfit bought with one", left())
	}
	// two claimed as they were counted before
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data2 = 2
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if left() != 0 {
		t.Errorf("%d coupons with the two of before claimed", left())
	}
	buy(lists[1][3], false)
	if left() != 1 || claim() != 0 || left() != 0 || claim() == 0 {
		t.Errorf("an outfit of the event: %d left after claiming its coupon", left())
	}
}

// TestEngine_LiveEvents_SaleTiersOnce: "During the event, each purchase [...]
// will unlock one tier of rewards, up to six tiers": the outfits bought before
// it don't count, each tier is claimed once, and there is no seventh.
func TestEngine_LiveEvents_SaleTiersOnce(t *testing.T) {
	const page = 5081
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	shops := gamedata.IDs(activityConfigs[page].ConfigData)
	buy := func(shops ...uint32) {
		for _, shop := range shops {
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.outfitBought(shop, false, time.Now()) })
		}
	}
	claim := func(tier uint32) uint32 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(tier)}).GetResult()
	}
	closeTestActivity(t, page)
	buy(shops[:3]...)
	openTestActivity(t, page, activityTypePTBuff)
	if counted := loginInfo(t, game, c.ID, page).GetData1(); counted != 0 {
		t.Errorf("%d outfits counted from before the event", counted)
	}
	if claim(1) == 0 {
		t.Error("the first tier claimed with nothing bought in the event")
	}
	buy(shops[3:10]...)
	for tier := range uint32(6) {
		if result := claim(tier + 1); result != 0 {
			t.Errorf("tier %d: result %d", tier+1, result)
		}
		if claim(tier+1) == 0 {
			t.Errorf("tier %d claimed twice", tier+1)
		}
	}
	if claim(7) == 0 {
		t.Error("a seventh tier, with seven outfits bought")
	}
	if claimed := loginInfo(t, game, c.ID, page).GetData1List(); len(claimed) != 6 {
		t.Errorf("claimed at the login: %v", claimed)
	}
}

// TestEngine_LiveEvents_StartedToldWhole: an event the commander starts, from the
// War Archives or the mini-events (CS_11206) and a rerun picked in its period
// (CS_11214), comes in the request as the login lists it from then on.
func TestEngine_LiveEvents_StartedToldWhole(t *testing.T) {
	game := newGame(t)
	compare := func(name string, commanderID uint32, client *connection.Client) (told int) {
		t.Helper()
		for _, sent := range sentPackets(t, client) {
			message, ok := sent.Msg.(*protobuf.SC_11201)
			if !ok {
				continue
			}
			told++
			got := message.GetActivityInfo()
			if want := loginInfo(t, game, commanderID, got.GetId()); !proto.Equal(got, want) {
				t.Errorf("%s: told  %v\nthe login says %v", name, got, want)
			}
		}
		return told
	}

	started := 0
	for _, id := range sortedKeys(activityConfigs) {
		if permanentType(id) == 0 {
			continue
		}
		c := newTestCommander(t, game.DB, time.Now())
		client := fakeClient(c.ID)
		if err := game.handlePermanentStart(client, &protobuf.CS_11206{ActivityId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if result := firstOne[*protobuf.SC_11207](t, client, 11207).GetResult(); result != 0 {
			t.Errorf("%d not started: result %d", id, result)
			continue
		}
		started++
		if told := compare(fmt.Sprint(id), c.ID, client); told != 1 {
			t.Errorf("%d started and %d activities told", id, told)
		}
	}
	if started < 5 {
		t.Errorf("only %d events to start", started)
	}

	now := time.Now()
	for id, timer := range rerunTimers {
		old := timer
		timer.Timer = gamedata.Window{Start: now.Add(-time.Hour), End: now.AddDate(0, 0, 7)}
		rerunTimers[id] = timer
		t.Cleanup(func() { rerunTimers[id] = old })
	}
	reruns := 0
	for _, id := range sortedKeys(rerunConfigs) {
		if !slices.ContainsFunc(rerunConfigs[id].ActID, func(act uint32) bool {
			_, open := openActivity(act, now)
			return activityConfigs[act].ID == act && !open // one that already runs is left alone
		}) {
			continue
		}
		c := newTestCommander(t, game.DB, time.Now())
		client := fakeClient(c.ID)
		if err := game.handleRerunActivate(client, &protobuf.CS_11214{ActivityReId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if result := firstOne[*protobuf.SC_11215](t, client, 11215).GetResult(); result != 0 {
			t.Errorf("rerun %d not started: result %d", id, result)
			continue
		}
		if compare(fmt.Sprint("rerun ", id), c.ID, client) == 0 {
			t.Errorf("rerun %d started and nothing told", id)
		}
		reruns++
	}
	if reruns == 0 {
		t.Error("no rerun to start")
	}
}
