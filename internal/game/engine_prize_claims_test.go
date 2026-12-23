package game

// Every claim gives its prizes as what they are, and says the same it keeps
// (holdPrize, resolveMysteryDrops): the client adds what the answer lists.

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// strayPrizes are the prizes the package's tests left in the bag as items that
// do nothing there, with who gave them: runTests fails on any.
var strayPrizes struct {
	sync.Mutex
	list []string
}

// recordStrayPrize is strayPrize while the tests run.
func recordStrayPrize(itemID, count uint32) {
	callers := make([]uintptr, 24)
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers)])
	var path []string
	for {
		frame, more := frames.Next()
		if name, ours := strings.CutPrefix(frame.Function, "github.com/ggmolly/belfast/internal/game."); ours {
			path = append(path, fmt.Sprintf("%s (%s:%d)", name, filepath.Base(frame.File), frame.Line))
		}
		if !more {
			break
		}
	}
	strayPrizes.Lock()
	defer strayPrizes.Unlock()
	strayPrizes.list = append(strayPrizes.list, fmt.Sprintf("%d of item %d, given by %s", count, itemID, strings.Join(path, " < ")))
}

// checkGiven fails for a prize of an answer that isn't what it stands for, or
// that the bag doesn't have as the answer says.
func checkGiven(t *testing.T, game *Game, commanderID uint32, where string, given []*protobuf.DROPINFO) {
	t.Helper()
	items, err := game.DB.ListItems(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	held := map[uint32]uint32{}
	for _, item := range items {
		held[item.ItemID] = item.Count
		if item.Count > 0 && ofNoUseInTheBag(item.ItemID, time.Now()) {
			t.Errorf("%s: %d of item %d in the bag", where, item.Count, item.ItemID)
		}
	}
	for _, drop := range given {
		kind, id := drop.GetType(), drop.GetId()
		if kind != dropTypeItem {
			continue
		}
		if ofNoUseInTheBag(id, time.Now()) {
			t.Errorf("%s: the answer says item %d, which isn't one of the bag", where, id)
		} else if held[id] < drop.GetNumber() {
			t.Errorf("%s: the answer says %d of item %d and the bag has %d", where, drop.GetNumber(), id, held[id])
		}
	}
}

// TestEngine_PrizeClaims_EventPoints: claiming all the prizes of the points of
// every event.
func TestEngine_PrizeClaims_EventPoints(t *testing.T) {
	game := newGame(t)
	pages, permits := 0, uint32(0)
	for id, config := range activityConfigs {
		row, ok := eventPages().pts[config.ConfigID]
		if config.Type != activityTypePTBuff && config.Type != activityTypePTBuffMark2 || !ok || len(row.Target) == 0 {
			continue
		}
		pages++
		openTestActivity(t, id, config.Type)
		c := newTestCommander(t, game.DB, time.Now())
		var given []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) error {
			state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
			if err != nil {
				return err
			}
			state.Data1 = slices.Max(row.Target)
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
			given, _, err = tx.ptOperation(config, 4, state.Data1, 0, time.Now())
			return err
		})
		checkGiven(t, game, c.ID, fmt.Sprint("the points of ", id), given)
		for _, drop := range given {
			if drop.GetType() == dropTypeVItem && chapterTicketItems[drop.GetId()].kind != 0 {
				permits += drop.GetNumber()
			}
		}
	}
	if pages < 50 || permits == 0 {
		t.Errorf("%d pages, %d Handover Permits", pages, permits)
	}
}

// TestEngine_PrizeClaims_SirenStars: the prizes of the stars of every zone of
// Operation Siren.
func TestEngine_PrizeClaims_SirenStars(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	var claims []*protobuf.WORLDTARGET_FETCH
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := tx.worldState(serverNow())
		if err != nil {
			return err
		}
		state.Targets = nil
		for entrance, targets := range worldEntranceTargetIDs {
			for _, id := range targets {
				target := worldTarget{ID: id}
				for _, condition := range worldTargets[id].Condition {
					target.Process = append(target.Process, worldCount{ID: condition[0], Count: condition[1]})
				}
				state.Targets = append(state.Targets, target)
			}
			claim := &protobuf.WORLDTARGET_FETCH{Id: proto.Uint32(entrance)}
			for star := range worldTargetEntrances[entrance].stars {
				if star <= uint32(len(targets)) {
					claim.StarList = append(claim.StarList, star)
				}
			}
			if len(claim.StarList) > 0 {
				claims = append(claims, claim)
			}
		}
		return tx.saveWorldState(state)
	})
	client := fakeClient(c.ID)
	if err := game.handleWorldAchieve(client, &protobuf.CS_33602{List: claims}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_33603](t, client, 33603)
	if reply.GetResult() != 0 || len(claims) < 50 || len(reply.GetDrops()) == 0 {
		t.Fatalf("result %d, %d zones, %d prizes", reply.GetResult(), len(claims), len(reply.GetDrops()))
	}
	checkGiven(t, game, c.ID, "the stars", reply.GetDrops())
}

// TestEngine_PrizeClaims_DailyBonus: the Mystery parts and books a limited daily
// raid bonus adds (50030) are drawn: undrawn, they were left out as things that
// can't be kept.
func TestEngine_PrizeClaims_DailyBonus(t *testing.T) {
	openTestActivity(t, 50030, activityTypeDailyStageBonus)
	for level, want := range map[uint32]uint32{201: 5, 301: 2, 401: 2, 601: 50} {
		got := uint32(0)
		for _, drop := range dailyStageBonus(level, nil, time.Now()) {
			if !storableDrop(drop.GetType(), drop.GetId()) {
				t.Errorf("%d: %d/%d can't be kept", level, drop.GetType(), drop.GetId())
			}
			got += drop.GetNumber()
		}
		if got < want {
			t.Errorf("%d: %d more, want %d", level, got, want)
		}
	}
}

// TestEngine_PrizeClaims_LevelRewards: a level's Mystery Tech Pack is given with
// the rest of its rewards.
func TestEngine_PrizeClaims_LevelRewards(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	checked := 0
	for id, config := range activityConfigs {
		levels := levelAwards()[config.ConfigID]
		if config.Type != activityTypeLevelAward || len(levels) == 0 || checked > 0 {
			continue
		}
		openTestActivity(t, id, config.Type)
		if err := game.DB.SetCommanderExp(context.Background(), db.SetCommanderExpParams{ID: c.ID, Level: 120}); err != nil {
			t.Fatal(err)
		}
		for level, drops := range levels {
			if !slices.ContainsFunc(drops, func(drop []uint32) bool { return drop[0] == dropTypeItem && mysteryPlaceholder(drop[1]) }) {
				continue
			}
			checked++
			reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(id), Cmd: proto.Uint32(1), Arg1: proto.Uint32(level)})
			if reply.GetResult() != 0 || len(reply.GetAwardList()) < len(drops) {
				t.Errorf("level %d: result %d, %d of its %d rewards", level, reply.GetResult(), len(reply.GetAwardList()), len(drops))
			}
			checkGiven(t, game, c.ID, fmt.Sprint("level ", level), reply.GetAwardList())
		}
	}
	if checked == 0 {
		t.Error("no level with a Mystery reward")
	}
}

// TestEngine_PrizeClaims_HeldAsAnswered: whatever the claim, grantDrops makes a
// prize that isn't an item of the bag what it is on the entry the answer
// carries; one that waits for its event stays an item in both.
func TestEngine_PrizeClaims_HeldAsAnswered(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	closeTestActivity(t, 51217)
	drops := []*protobuf.DROPINFO{dropInfo(dropTypeItem, 60327, 3), dropInfo(dropTypeItem, 59001, 9), dropInfo(dropTypeItem, 68714, 5), dropInfo(dropTypeItem, 20001, 2)}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
	want := [][3]uint32{{dropTypeVItem, 60327, 3}, {dropTypeResource, ResourceGold, 9}, {dropTypeItem, 68714, 5}, {dropTypeItem, 20001, 2}}
	for i, drop := range drops {
		if got := [3]uint32{drop.GetType(), drop.GetId(), drop.GetNumber()}; got != want[i] {
			t.Errorf("answered %v, want %v", got, want[i])
		}
	}
	checkGiven(t, game, c.ID, "the claim", drops)
}

// TestEngine_PrizeClaims_AnotherYearsEnvelope: the log-in of the Manjuu Resort
// of 2025 (5782) gives the Red Envelopes of 2024 (60025, of 5188). The client
// adds them to the envelopes that run (5779), and so does the server; the ones
// it kept aside before are there at the next login, once.
func TestEngine_PrizeClaims_AnotherYearsEnvelope(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for _, id := range []uint32{4665, 5188, 50416} {
		closeTestActivity(t, id)
	}
	envelopes := openTestActivity(t, 5779, activityTypeRedPackets)
	login := openTestActivity(t, 5782, activityType7DaysLogin)
	toOpen := func() uint32 {
		t.Helper()
		state, err := activityState(context.Background(), game.DB.Queries, c.ID, envelopes)
		if err != nil {
			t.Fatal(err)
		}
		return state.Data1
	}
	given := uint32(0)
	for range sevenDaySignConfigs[login.ConfigID].FrontDrops {
		reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(login.ID), Cmd: proto.Uint32(1)})
		if reply.GetResult() != 0 {
			t.Fatalf("the log-in: result %d", reply.GetResult())
		}
		for _, drop := range reply.GetAwardList() {
			if drop.GetType() == dropTypeVItem && drop.GetId() == 60025 {
				given += drop.GetNumber()
			}
		}
		// the next day
		inTx(t, game, c.ID, func(tx *Tx) error {
			state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, login)
			if err != nil {
				return err
			}
			state.Data2 -= uint32(day / time.Second)
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		})
	}
	if given != 5 || toOpen() != given {
		t.Errorf("%d envelopes given, %d to open", given, toOpen())
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(60025, 3) })
	for range 2 {
		inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.convertMysteryItems(); return err })
	}
	if toOpen() != given+3 {
		t.Errorf("%d envelopes to open with 3 kept aside before, want %d", toOpen(), given+3)
	}
}

// TestEngine_PrizeClaims_LoginOfSeveralPrizes: the login of Best Wishes to Azur Lane!
// (30258, November 2019) gives each day all the EN wiki lists, Enterprise and what came
// with her the first one, and the client's table is of as many days.
func TestEngine_PrizeClaims_LoginOfSeveralPrizes(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	login := openTestActivity(t, 30258, activityType7DaysLogin)
	days := loginDays(login)
	if want := len(sevenDaySignConfigs[login.ConfigID].FrontDrops); len(days) != want {
		t.Fatalf("%d days of prizes, and the page has %d", len(days), want)
	}
	for n, want := range []int{4, 6, 4, 3} {
		reply := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(login.ID), Cmd: proto.Uint32(1)})
		if reply.GetResult() != 0 || len(reply.GetAwardList()) != want {
			t.Fatalf("day %d: result %d with %d prizes, want %d: %v", n+1, reply.GetResult(), len(reply.GetAwardList()), want, reply.GetAwardList())
		}
		if first := reply.GetAwardList()[0]; n == 0 && (first.GetType() != dropTypeShip || first.GetId() != 107061) {
			t.Errorf("the first day gives %v, want Enterprise", first)
		}
		checkGiven(t, game, c.ID, fmt.Sprintf("day %d", n+1), reply.GetAwardList())
		if again := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(login.ID), Cmd: proto.Uint32(1)}); again.GetResult() == 0 {
			t.Errorf("day %d is given twice", n+1)
		}
		inTx(t, game, c.ID, func(tx *Tx) error { // the next day
			state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, login)
			if err != nil {
				return err
			}
			state.Data2 -= uint32(day / time.Second)
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		})
	}
	if last := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(login.ID), Cmd: proto.Uint32(1)}); last.GetResult() == 0 {
		t.Error("there is a fifth day")
	}
}

// prizeTables are the tables that pay an item that isn't one of the bag, and
// where its prizes become what they are. A table that isn't here is a claim
// nobody looked at.
var prizeTables = map[string]string{
	"activity_7_day_sign":                 "configDrops (activities.go)",
	"activity_event_pt":                   "resolveMysteryDrops (eventpages.go)",
	"activity_event_pt_consume":           "resolveMysteryDrops (train.go)",
	"activity_event_sign":                 "resolveMysteryDrops (manualsign.go)",
	"activity_level_award":                "configDrops (levelaward.go)",
	"activity_liner_time_group":           "configDrops (liner.go)",
	"activity_series_enemy":               "resolveContent (bossrush.go)",
	"activity_template":                   "configDrops (dailystagebonus.go); the rest only shows them",
	"activity_vote":                       "resolveMysteryDrops (voting.go)",
	"battlepass_event_award":              "resolveMysteryDrops (passes.go)",
	"black_friday_battlepass_event_award": "resolveMysteryDrops (passes.go)",
	"chapter_defense":                     "configDrops, chapterharbour.go harbourPrize",
	"commander_home":                      "its own list (meowfficerdata.go)",
	"expedition_data_template":            "only shows them: the server draws a battle's",
	"extraenemy_challenge_template":       "resolveMysteryDrops (bosschallenge.go)",
	"gameset":                             "configDrops (weekly.go); the rest only shows them",
	"guild_base_event":                    "configDrops (guildevents.go)",
	"guild_boss_event":                    "configDrops (guildevents.go)",
	"item_data_statistics":                "resolveContent (items.go)",
	"item_virtual_data_statistics":        "resolveContent (items.go)",
	"mini_game":                           "resolveMysteryDrops (minigamestagedrops.go)",
	"return_pt_template":                  "configDrops (reflux.go)",
	"return_sign_template":                "configDrops (reflux.go)",
	"return_task_template":                "configDrops (reflux.go)",
	"ship_strengthen_meta":                "configDrops (metapt.go)",
	"task_data_template":                  "configDrops (tasks.go)",
	"technology_data_template":            "only shows them: the server draws a project's (technology.go)",
	"world_chapter_colormask":             "resolveMysteryDrops (worldachieve.go)",
	"world_expedition_data":               "resolveContent (worldloot.go)",
	"world_task_data":                     "configDrops (worldtask.go)",
}

// TestOracle_PrizeClaims_Tables: no other table of the client pays one.
func TestOracle_PrizeClaims_Tables(t *testing.T) {
	prize := regexp.MustCompile(`\[\s*2,\s*(\d+),\s*\d+\s*[,\]]`)
	found := map[string]bool{}
	for _, dir := range []string{"ShareCfg", "sharecfgdata", filepath.Join("server", "overlay")} {
		err := filepath.WalkDir(filepath.Join(dataTest, "EN", dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".json" {
				return err
			}
			table := strings.TrimSuffix(entry.Name(), ".json")
			if found[table] {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range prize.FindAllSubmatch(raw, -1) {
				id, err := strconv.ParseUint(string(bytes.TrimSpace(match[1])), 10, 32)
				if err != nil {
					continue
				}
				if _, virtual := virtualItemIDs[uint32(id)]; virtual && !itemExists(uint32(id)) {
					found[table] = true
					if prizeTables[table] == "" {
						t.Errorf("%s pays item %d, which isn't one of the bag: see that its claim turns it into what it is (configDrops, resolveMysteryDrops) and add it to prizeTables", table, id)
					}
					break
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for table := range prizeTables {
		if !found[table] {
			t.Errorf("%s pays none", table)
		}
	}
}

// TestEngine_Collection_CountsAsTheGame: what a collection page (type 103) asks
// for counts as got when it is given, whatever it is, and still does after
// logging in again and once it is used up.
func TestEngine_Collection_CountsAsTheGame(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	pages, rows := 0, 0
	for id, config := range activityConfigs {
		guides := eventPages().guides[id]
		if config.Type != activityTypeLinkCollect || len(guides) == 0 {
			continue
		}
		pages++
		openTestActivity(t, id, config.Type)
		c := newTestCommander(t, game.DB, time.Now())
		said := map[uint32]uint32{} // by row, what the answer says of two
		for _, guide := range guides {
			drops := []*protobuf.DROPINFO{dropInfo(guide.Type, guide.DropID, 2)}
			inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
			if drops[0].GetType() == guide.Type && drops[0].GetId() == guide.DropID {
				said[guide.ID] = drops[0].GetNumber()
			}
		}
		// the ships are gone
		if err := game.DB.AdminDeleteShips(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		commander, err := game.DB.GetCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		list, err := game.activityList(ctx, commander)
		if err != nil {
			t.Fatal(err)
		}
		got := map[uint32]uint32{}
		for _, info := range list.GetActivityList() {
			if info.GetId() != id {
				continue
			}
			for _, values := range info.GetDate1KeyValueList() {
				if values.GetKey() == 1 {
					for _, entry := range values.GetValueList() {
						got[entry.GetKey()] = entry.GetValue()
					}
				}
			}
		}
		for _, guide := range guides {
			rows++
			if said[guide.ID] == 0 || got[guide.ID] != said[guide.ID] {
				t.Errorf("page %d, row %d: %d of %d/%d answered and %d at login", id, guide.ID, said[guide.ID], guide.Type, guide.DropID, got[guide.ID])
			}
		}
	}
	if pages < 10 {
		t.Errorf("%d pages, %d rows", pages, rows)
	}
}

// TestEngine_EventShop_LeavesThePointsTotal: buying with an event's points that
// are an item takes nothing from the total earned. The client takes the price
// from the points' page and from their ranking, which the maps' "Total" and the
// "Collect N PT" missions read: both come back after the reply.
func TestEngine_EventShop_LeavesThePointsTotal(t *testing.T) {
	const page, ranking, shop, goods, points = 51217, 51218, 51216, 4504, 66141
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	for _, id := range []uint32{page, ranking, shop} {
		openTestActivity(t, id, activityConfigs[id].Type)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(points, 5000) })
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(shop), Cmd: proto.Uint32(1), Arg1: proto.Uint32(goods), Arg2: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	told := map[uint32]uint32{}
	replied := false
	for _, sent := range sentPackets(t, client) {
		switch message := sent.Msg.(type) {
		case *protobuf.SC_11203:
			replied = message.GetResult() == 0
		case *protobuf.SC_11201:
			if !replied {
				t.Errorf("%d comes before the reply", message.GetActivityInfo().GetId())
			}
			told[message.GetActivityInfo().GetId()] = message.GetActivityInfo().GetData1()
		}
	}
	if !replied || told[page] != 5000 || told[ranking] != 5000 {
		t.Errorf("replied %v, the page's total %d, the ranking's %d, want 5000", replied, told[page], told[ranking])
	}
}

// TestEngine_Collection_NeverGoesBack: the game adds what it receives to what the
// login told it. With three of a ship from before, one that comes makes four, and
// it is still four after retiring two and logging in again.
func TestEngine_Collection_NeverGoesBack(t *testing.T) {
	const page = 51117 // row 217: Santa Clara, up to 4
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, page, activityTypeLinkCollect)
	guide := eventPages().guides[page][slices.IndexFunc(eventPages().guides[page], func(guide limitItemGuide) bool { return guide.Type == dropTypeShip })]
	var ships []uint32
	for range 3 {
		inTx(t, game, c.ID, func(tx *Tx) error {
			ship, err := tx.AddShip(guide.DropID)
			ships = append(ships, ship.GetId())
			return err
		})
	}
	logIn := func() uint32 {
		t.Helper()
		commander, err := game.DB.GetCommander(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := game.engineOnLogin(t.Context(), commander, time.Now()); err != nil {
			t.Fatal(err)
		}
		list, err := game.activityList(t.Context(), commander)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range list.GetActivityList() {
			for _, values := range info.GetDate1KeyValueList() {
				for _, entry := range values.GetValueList() {
					if info.GetId() == page && values.GetKey() == 1 && entry.GetKey() == guide.ID {
						return entry.GetValue()
					}
				}
			}
		}
		return 0
	}
	if got := logIn(); got != 3 {
		t.Fatalf("with three, the page says %d", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeShip, guide.DropID, 1)})
	})
	for _, ship := range ships[:2] {
		if err := game.DB.DeleteShip(t.Context(), db.DeleteShipParams{ID: ship, CommanderID: c.ID}); err != nil {
			t.Fatal(err)
		}
	}
	for login := range 2 {
		if got := logIn(); got != 4 {
			t.Errorf("login %d after one more and two retired: the page says %d and the game said 4", login+1, got)
		}
	}
}

// TestEngine_PrizeClaims_CurrencyFaces: the auction's missions (970001) pay its
// points by their face, 8/970002, which the client can't count: the claim says
// the resource, and the points' page (970003) goes up.
func TestEngine_PrizeClaims_CurrencyFaces(t *testing.T) {
	const page, points = 970003, 970002
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, page, activityTypePTBuff)
	given := configDrops([][]uint32{{dropTypeVItem, points, 500}})
	if len(given) != 1 || given[0].GetType() != dropTypeResource || given[0].GetId() != points || given[0].GetNumber() != 500 {
		t.Fatalf("the claim says %v", given)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(given) })
	if got := stateOf(t, game, c.ID, activityConfigs[page]).Data1; got != 500 {
		t.Errorf("the page counts %d of 500 points", got)
	}
	// a medal is not one, though a resource has its face too
	if kind, _ := placeholderDrop(dropTypeVItem, 65510); kind != dropTypeVItem {
		t.Error("the Spring Fashion Festa Medal is taken for a currency")
	}
}

// TestEngine_Collection_ShipOfTheMainScreen: Hestia joins at the main screen
// (24501, 50154's npc). The client's command for it shows the ship and leaves the
// collection page as it was, so the page is told after the answer.
func TestEngine_Collection_ShipOfTheMainScreen(t *testing.T) {
	const missions, task, page, row = 50154, 24501, 50155, 151
	openTasks(t, missions)
	openTestActivity(t, page, activityTypeLinkCollect)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	client := fakeClient(c.ID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(missions), TaskIds: []uint32{task}}); err != nil {
		t.Fatal(err)
	}
	answered, told := false, uint32(0)
	for _, sent := range sentPackets(t, client) {
		switch message := sent.Msg.(type) {
		case *protobuf.SC_20206:
			answered = true
			if message.GetResult() != 0 {
				t.Fatalf("refused: %d", message.GetResult())
			}
		case *protobuf.SC_11201:
			info := message.GetActivityInfo()
			if info.GetId() != page {
				continue
			}
			if !answered {
				t.Error("told before the answer")
			}
			for _, values := range info.GetDate1KeyValueList() {
				for _, entry := range values.GetValueList() {
					if values.GetKey() == 1 && entry.GetKey() == row {
						told = entry.GetValue()
					}
				}
			}
		}
	}
	if told != 1 {
		t.Errorf("the page is told %d of the ship", told)
	}
}
