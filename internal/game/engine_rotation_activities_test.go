package game

// The rotations' activity types the server did not
// handle.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_HotSprings2_Ships: the second hot springs (type 100) place ships
// on their spots with cmd 1 (Spring2Activity.OPERATION_SETSHIP): every spot
// of config_data[2] is there from the start; a ship on a single spot and only
// one's own ships.
func TestEngine_HotSprings2_Ships(t *testing.T) {
	config := openTestActivity(t, 5787, activityTypeHotspring2)
	places := hotSpring2Places(config)
	if places == 0 {
		t.Fatalf("5787 without spots in config_data[2]: %s", config.ConfigData)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	var a, b *protobuf.SHIPINFO
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		if a, err = tx.AddShip(101031); err != nil {
			return err
		}
		b, err = tx.AddShip(101041)
		return err
	})
	put := func(pares ...[2]uint32) uint32 {
		req := &protobuf.CS_11202{ActivityId: proto.Uint32(5787), Cmd: proto.Uint32(1)}
		for _, p := range pares {
			req.Kvargs1 = append(req.Kvargs1, &protobuf.KVDATA{Key: proto.Uint32(p[0]), Value: proto.Uint32(p[1])})
		}
		return operate(t, game, c.ID, req).GetResult()
	}
	if r := put([2]uint32{1, a.GetId()}, [2]uint32{places, b.GetId()}); r != 0 {
		t.Fatalf("placing two ships (spots 1 and %d): result %d", places, r)
	}
	if s := stateOf(t, game, c.ID, config); len(s.Data1List) != int(places) || s.Data1List[0] != a.GetId() || s.Data1List[places-1] != b.GetId() {
		t.Errorf("data1_list %v", s.Data1List)
	}
	if r := put([2]uint32{2, a.GetId()}); r == 0 {
		t.Error("placed the same ship on two spots")
	}
	if r := put([2]uint32{places + 1, b.GetId()}); r == 0 {
		t.Error("used a spot the pool does not have")
	}
	if r := put([2]uint32{2, 999999}); r == 0 {
		t.Error("placed a ship that is not the commander's")
	}
	if r := put([2]uint32{1, 0}); r != 0 {
		t.Errorf("removing a ship: result %d", r)
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5787), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("accepted a cmd the client does not send")
	}
}

// TestEngine_EnvelopesRed: the red envelopes (type 64). A type 11 virtual
// item adds envelopes to data1; opening one (cmd 1) gives, in the 15 special
// ones, gems (8 to 48, 300 in all) and gold (888 in all) [EN wiki]; at 15
// opened, the year's skin (2000 gold if already owned); then, common
// envelopes with an item.
func TestEngine_EnvelopesRed(t *testing.T) {
	config := openTestActivity(t, 5779, activityTypeRedPackets)
	if redPacketItems()[60026] != 5779 {
		t.Fatalf("60026: link %d, the client says 5779 (virtual_type 11)", redPacketItems()[60026])
	}
	var gems, gold uint32
	for i := range redPacketGems {
		gems += redPacketGems[i]
		gold += redPacketCoins[i]
		if redPacketGems[i] < 8 || redPacketGems[i] > 48 {
			t.Errorf("special envelope %d: %d gems, the wiki says 8 to 48", i+1, redPacketGems[i])
		}
	}
	if gems != 300 || gold != 888 {
		t.Fatalf("the 15 special ones add up to %d gems and %d gold; the wiki says 300 and 888", gems, gold)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	open := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5779), Cmd: proto.Uint32(1)})
	}
	if r := open().GetResult(); r == 0 {
		t.Error("opened an envelope without having any")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 60026, 17}})) })
	if s := stateOf(t, game, c.ID, config); s.Data1 != 17 || s.Data2 != 15 || s.Data3 != 15 || len(s.Data1List) != 2 || s.Data1List[0] != 25 {
		t.Fatalf("after receiving 17 envelopes: data1 %d data2 %d data3 %d data1_list %v", s.Data1, s.Data2, s.Data3, s.Data1List)
	}
	amount := func(reply *protobuf.SC_11203, kind, id uint32) uint32 {
		for _, d := range reply.GetAwardList() {
			if d.GetType() == kind && d.GetId() == id {
				return d.GetNumber()
			}
		}
		return 0
	}
	firstOne := open()
	if firstOne.GetResult() != 0 || amount(firstOne, dropTypeResource, ResourceFreeGem) != redPacketGems[0] || amount(firstOne, dropTypeResource, ResourceGold) != redPacketCoins[0] {
		t.Fatalf("first special envelope: result %d, rewards %v", firstOne.GetResult(), firstOne.GetAwardList())
	}
	var last *protobuf.SC_11203
	for i := 2; i <= 15; i++ {
		if last = open(); last.GetResult() != 0 {
			t.Fatalf("envelope %d: result %d", i, last.GetResult())
		}
	}
	if amount(last, dropTypeSkin, 501021) != 1 {
		t.Errorf("at 15 opened skin 501021 did not come: %v", last.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != 2 || s.Data2 != 0 || s.Data1List[1] != 15 {
		t.Errorf("after 15: data1 %d data2 %d opened %d", s.Data1, s.Data2, s.Data1List[1])
	}
	common := open()
	if common.GetResult() != 0 || amount(common, dropTypeResource, ResourceFreeGem) != 0 {
		t.Errorf("common envelope: result %d, rewards %v", common.GetResult(), common.GetAwardList())
	}
	object := false
	for _, d := range common.GetAwardList() {
		object = object || d.GetType() == dropTypeItem
	}
	if !object {
		t.Errorf("the common envelope brought no item: %v", common.GetAwardList())
	}
}

// TestEngine_EventsOfABattle: the events of a map (type 112, 5265). The main
// ones go in a chain (pre_event) and stay in data1_list; the day's requests
// are asked for with cmd 2 (number) and doing one removes it from the
// pending ones.
func TestEngine_EventsOfABattle(t *testing.T) {
	config := openTestActivity(t, 5265, activityTypeSingleEvent)
	perDay := singleEventsPerDayExt
	singleEventsPerDayExt = func(official int) int { return official }
	t.Cleanup(func() { singleEventsPerDayExt = perDay })
	principales, daily := singleEventIDs(config, singleEventMain), singleEventIDs(config, singleEventDaily)
	if len(principales) != 26 || len(daily) != 14 {
		t.Fatalf("5265: %d main ones and %d requests; the client says 26 and 14", len(principales), len(daily))
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	do := func(event uint32) uint32 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(1), Arg1: proto.Uint32(event)}).GetResult()
	}
	if r := do(1002); r == 0 {
		t.Error("did 1002 without having done 1001 (its pre_event)")
	}
	if r := do(1001); r != 0 {
		t.Fatalf("1001: result %d", r)
	}
	if r := do(1001); r == 0 {
		t.Error("it did 1001 twice")
	}
	if r := do(1002); r != 0 {
		t.Fatalf("1002 after 1001: result %d", r)
	}
	if s := stateOf(t, game, c.ID, config); len(s.Data1List) != 2 {
		t.Errorf("main ones done: %v", s.Data1List)
	}
	if r := do(daily[0]); r == 0 {
		t.Error("did a request without having asked for the day's ones")
	}
	day := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	// gameset boss_single_daily; EN wiki, "Each day 3 daily quests are available"
	if day.GetResult() != 0 || len(day.GetNumber()) != 3 {
		t.Fatalf("the day's requests: result %d, %v", day.GetResult(), day.GetNumber())
	}
	other := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5265), Cmd: proto.Uint32(2)})
	if !slices.Equal(slices.Sorted(slices.Values(other.GetNumber())), day.GetNumber()) {
		t.Errorf("asking again changed the day's requests: %v and %v", day.GetNumber(), other.GetNumber())
	}
	request := day.GetNumber()[0]
	if r := do(request); r != 0 {
		t.Fatalf("request %d: result %d", request, r)
	}
	if r := do(request); r == 0 {
		t.Error("did the same daily request twice")
	}
	// missions 418 ("Finish 9 daily requests", the whole story) count each event
	// done: 1001, 1002 and the request
	contadores, err := listTaskCounters(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := contadores[taskCounterKey{taskSubSingleEvent, 0}]; n != 3 {
		t.Errorf("events done counted for 418: %d, wanted 3", n)
	}
	if n := contadores[taskCounterKey{taskSubSingleEvent, request}]; n != 1 {
		t.Errorf("request %d counted %d times", request, n)
	}
}

// TestEngine_Lottery: the reward pools (type 22, 5264). Drawing (cmd 1, arg1
// how many, arg2 the pool) charges the pool's cost, gives rewards that are
// left (without going over item_list's units), records them per pool and
// returns them in number; cmd 2 saves the chosen pool and cmd 3 the
// terminal's list.
func TestEngine_Lottery(t *testing.T) {
	config := openTestActivity(t, 5264, activityTypeLottery)
	pools := lotteryPoolIDs(config)
	if len(pools) != 3 {
		t.Fatalf("5264: pools %v", pools)
	}
	pool := lotteryPools()[pools[0]]
	total := uint32(0)
	for _, e := range pool.ItemList {
		total += e[1]
	}
	if total == 0 || pool.ResourceNum == 0 {
		t.Fatalf("pool %d: %+v", pools[0], pool)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	remove := func(n uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(1), Arg1: proto.Uint32(n), Arg2: proto.Uint32(pools[0])})
	}
	shown := func() uint32 {
		list, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range list.GetActivityList() {
			if info.GetId() == config.ID {
				return info.GetData1()
			}
		}
		t.Fatal("5264 isn't among the activities")
		return 0
	}
	if got := shown(); got != pools[0] {
		t.Errorf("a new commander is shown the pool %d, want the first, %d: the window doesn't open", got, pools[0])
	}
	if r := remove(1).GetResult(); r == 0 {
		t.Error("drew without the pool's coin")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{pool.ResourceCategory, pool.ResourceType, pool.ResourceNum * (total + 5)}}))
	})
	ten := remove(10)
	if ten.GetResult() != 0 || len(ten.GetNumber()) != 10 || len(ten.GetAwardList()) == 0 {
		t.Fatalf("drawing 10: result %d, %d rewards, %d drops", ten.GetResult(), len(ten.GetNumber()), len(ten.GetAwardList()))
	}
	if r := remove(total).GetResult(); r == 0 {
		t.Error("drew more rewards than were left")
	}
	if r := remove(total - 10).GetResult(); r != 0 {
		t.Fatalf("emptying the pool: result %d", r)
	}
	if r := remove(1).GetResult(); r == 0 {
		t.Error("drew from an empty pool")
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	removed := uint32(0)
	for _, e := range lists[5264][pools[0]] {
		removed += e.GetValue()
	}
	if removed != total {
		t.Errorf("%d rewards recorded, the pool has %d", removed, total)
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5264), Cmd: proto.Uint32(2), Arg1: proto.Uint32(pools[1])}).GetResult(); r != 0 {
		t.Errorf("choosing a pool: result %d", r)
	}
	if got := shown(); got != pools[1] {
		t.Errorf("shown the pool %d, chosen %d", got, pools[1])
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != pools[1] {
		t.Errorf("data1 %d, expected %d", s.Data1, pools[1])
	}
}

// TestEngine_Cruise: the cruise (type 114, 5335) end to end. Each step is
// met with what the game sends (cmd 1: the story room, rooms to explore, the
// clues of each room in order) and data1 advances until it passes the last;
// the group rewards (cmd 2, 3 and 4) come out with the group complete and
// only once.
func TestEngine_Cruise(t *testing.T) {
	config := openTestActivity(t, 5335, activityTypeLiner)
	plan := linerPlanOf(config)
	if len(plan.steps) == 0 || len(plan.timeGroups) == 0 || len(plan.roomGroups) == 0 || len(plan.eventGroups) == 0 {
		t.Fatalf("5335: plan %+v", plan)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd, a1, a2 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5335), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), Arg2: proto.Uint32(a2)})
	}
	if r := op(2, 1, 0).GetResult(); r == 0 {
		t.Error("gave the first day's reward without doing its steps")
	}
	var theRooms []uint32
	for _, group := range plan.roomGroups {
		theRooms = append(theRooms, linerRoomGroups()[group].IDs...)
	}
	explored := 0
	for i, step := range plan.steps {
		if s := stateOf(t, game, c.ID, config); max(s.Data1, 1) != uint32(i+1) {
			t.Fatalf("step %d (time %d, type %d): data1 %d", i+1, step.ID, step.Type, s.Data1)
		}
		switch step.Type {
		case linerStepTarget, linerStepStory:
			if r := op(1, step.room()+1000, 0).GetResult(); r == 0 {
				t.Fatalf("step %d: it accepted another room", i+1)
			}
			if r := op(1, step.room(), 0).GetResult(); r != 0 {
				t.Fatalf("step %d (room %d): result %d", i+1, step.room(), r)
			}
		case linerStepExplore:
			for n := 0; n < step.explores(); n++ {
				if explored >= len(theRooms) {
					t.Fatalf("step %d: asks for more rooms than there are (%d)", i+1, len(theRooms))
				}
				if r := op(1, theRooms[explored], 0).GetResult(); r != 0 {
					t.Fatalf("step %d: exploring room %d: result %d", i+1, theRooms[explored], r)
				}
				explored++
			}
		case linerStepEvent:
			for _, theRoom := range step.rooms() {
				if !theRoom.clue {
					if r := op(1, theRoom.room, 0).GetResult(); r != 0 {
						t.Fatalf("step %d: story of room %d: result %d", i+1, theRoom.room, r)
					}
					continue
				}
				for _, theClue := range theRoom.clues {
					if r := op(1, theRoom.room, theClue).GetResult(); r != 0 {
						t.Fatalf("step %d: clue %d of room %d: result %d", i+1, theClue, theRoom.room, r)
					}
				}
			}
		default:
			t.Fatalf("step %d: type %d the client does not have", i+1, step.Type)
		}
	}
	if s := stateOf(t, game, c.ID, config); int(s.Data1) != len(plan.steps)+1 {
		t.Fatalf("at the end: data1 %d, steps %d", s.Data1, len(plan.steps))
	}
	if r := op(1, plan.steps[0].room(), 0).GetResult(); r == 0 {
		t.Error("went on after the last step")
	}
	for place, group := range plan.timeGroups {
		reward := op(2, uint32(place+1), 0)
		if reward.GetResult() != 0 || !paysEntries(reward.GetAwardList(), linerTimeGroups()[group].DropDisplay) {
			t.Errorf("reward of day %d: result %d, %v", place+1, reward.GetResult(), reward.GetAwardList())
		}
		if r := op(2, uint32(place+1), 0).GetResult(); r == 0 {
			t.Errorf("reward of day %d twice", place+1)
		}
	}
	for place, group := range plan.roomGroups {
		complete := true
		for _, theRoom := range linerRoomGroups()[group].IDs {
			complete = complete && slices.Contains(theRooms[:explored], theRoom)
		}
		if r := op(3, uint32(place+1), 0).GetResult(); (r == 0) != complete {
			t.Errorf("reward of the rooms %d: result %d with the group complete=%v", place+1, r, complete)
		}
	}
	for place := range plan.eventGroups {
		if r := op(4, uint32(place+1), 2).GetResult(); r != 0 {
			t.Errorf("reward of case %d: result %d", place+1, r)
		}
	}
	// what the game reads again on login
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{Data1: proto.Uint32(stateOf(t, game, c.ID, config).Data1)}
	linerInfo(config, info, lists[5335])
	if len(info.GetData1List()) != len(plan.timeGroups) || slices.Contains(info.GetData1List(), 0) {
		t.Errorf("data1_list %v", info.GetData1List())
	}
	if len(info.GetData3List()) != len(plan.eventGroups) || info.GetData3List()[0] != 2 {
		t.Errorf("data3_list %v (the chosen conclusion)", info.GetData3List())
	}
	if len(info.GetData4List()) != explored || len(info.GetDate1KeyValueList()) != 0 {
		t.Errorf("data4_list %d rooms (%d explored), events of the step %d", len(info.GetData4List()), explored, len(info.GetDate1KeyValueList()))
	}
	t.Logf("cruise: %d steps, %d rooms explored of %d, %d day groups, %d room groups, %d cases", len(plan.steps), explored, len(theRooms), len(plan.timeGroups), len(plan.roomGroups), len(plan.eventGroups))
}

// TestEngine_Villa: the holiday villa (type 125, 5951) with its tasks
// (5952) and its shop (5967). The bag starts with the materials of the first
// repair; rebuilding an area (task 1007) consumes them and notifies the bag;
// the dock's fleets cost Logistics, give their materials and repeat; the
// recorded sites count for the record tasks; at the end the leftover
// materials are exchanged for coins and the shop charges in coins.
func TestEngine_Villa(t *testing.T) {
	const villa, theTasks, shop = 5951, 5952, 5967
	config := openTestActivity(t, villa, activityTypeHolidayVilla)
	openTasks(t, theTasks)
	openTestActivity(t, shop, activityTypeEventShop)
	rules := villaRulesOf(config)
	if rules.lastTask != 23725 || len(rules.materials) != 4 || rules.coin != 66005 || len(rules.first) != 4 {
		t.Fatalf("villa rules: %+v", rules)
	}
	for _, item := range append(slices.Clone(rules.materials), rules.coin, 66006) {
		if villaItems()[item] != villa {
			t.Errorf("item %d is not the villa's", item)
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	bag := func() map[uint32]uint32 {
		lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[uint32]uint32{}
		for _, e := range lists[villa][virtualBagList] {
			out[e.GetKey()] = e.GetValue()
		}
		return out
	}
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(villa), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	claim := func(task uint32) (*protobuf.SC_20206, []sentOne) {
		client := fakeClient(c.ID)
		if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(theTasks), TaskIds: []uint32{task}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_20206](t, client, 20206), sentPackets(t, client)
	}
	// the first time: the materials of the first repair
	if r := op(2, 1).GetResult(); r != 0 {
		t.Fatalf("recording site 1: result %d", r)
	}
	if b := bag(); b[66001] != 100 || b[66002] != 100 || b[66003] != 0 {
		t.Fatalf("bag at the start: %v", b)
	}
	// the client sends it twice per area: the second is answered 0 without
	// recording it again
	if r := op(2, 1).GetResult(); r != 0 {
		t.Errorf("site 1 the second time: result %d", r)
	}
	if s := stateOf(t, game, c.ID, activityConfigs[villa]); len(slices.DeleteFunc(slices.Clone(s.Data1List), func(x uint32) bool { return x != 1 })) != 1 {
		t.Errorf("site 1 was recorded twice: %v", s.Data1List)
	}
	// rebuilding: 23721 asks for 100 wood and 100 stone; 23722, 200 and 200
	if r, _ := claim(23722); r.GetResult() == 0 {
		t.Error("rebuilt without materials")
	}
	r, notices := claim(23721)
	if r.GetResult() != 0 {
		t.Fatalf("rebuilding the first area: result %d", r.GetResult())
	}
	if b := bag(); b[66001] != 0 || b[66002] != 0 {
		t.Errorf("bag after rebuilding: %v", b)
	}
	withBag := false
	for _, m := range notices {
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == villa {
			withBag = true
		}
	}
	if !withBag {
		t.Error("did not notify the bag after rebuilding (SC_11201)")
	}
	if r, _ := claim(23721); r.GetResult() == 0 {
		t.Error("rebuilt the same area twice")
	}
	// the dock: the small fleet costs 1 Logistics and gives 200 wood and 200 stone, as many times as asked
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66006, 3}})) })
	if b := bag(); b[66006] != 3 {
		t.Fatalf("Logistics in the bag: %v", b)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		r, notices := claim(23727)
		if r.GetResult() != 0 || len(r.GetAwardList()) != 2 {
			t.Fatalf("small fleet, time %d: result %d, %v", attempt, r.GetResult(), r.GetAwardList())
		}
		again := false
		for _, m := range notices {
			if push, ok := m.Msg.(*protobuf.SC_20203); ok && len(push.GetInfo()) == 1 && push.GetInfo()[0].GetTasks()[0].GetId() == 23727 {
				again = true
			}
		}
		if !again {
			t.Errorf("time %d: the fleet's task did not come back (SC_20203)", attempt)
		}
	}
	if b := bag(); b[66006] != 1 || b[66001] != 400 || b[66002] != 400 {
		t.Errorf("bag after two fleets: %v", b)
	}
	// the book's records: 23768 asks for sites 41, 42 and 43
	for _, site := range []uint32{41, 42, 43} {
		if r := op(2, site).GetResult(); r != 0 {
			t.Fatalf("recording site %d: result %d", site, r)
		}
	}
	lists, err := game.activityTaskLists(context.Background(), game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	records := uint32(0)
	for _, a := range lists {
		for _, task := range a.tasks {
			if a.id == theTasks && task.taskID == 23768 {
				records = task.progress
			}
		}
	}
	if records != 3 {
		t.Errorf("records of 23768: %d of 3", records)
	}
	// the final exchange: only with the last area rebuilt, once
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("exchanged before rebuilding the last area")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{1005, 66001, 1000}, {1005, 66003, 1600}, {1005, 66004, 2500}}))
	})
	if r, _ := claim(rules.lastTask); r.GetResult() != 0 {
		t.Fatalf("rebuilding the last area: result %d (bag %v)", r.GetResult(), bag())
	}
	before := bag()
	extra := before[66001] + before[66002] + before[66003] + before[66004]
	exchange := op(1, 0)
	if exchange.GetResult() != 0 || len(exchange.GetNumber()) != 1 || exchange.GetNumber()[0] != extra*rules.rate {
		t.Fatalf("canje: result %d, number %v, sobraban %d", exchange.GetResult(), exchange.GetNumber(), extra)
	}
	if b := bag(); b[66001]+b[66002]+b[66003]+b[66004] != 0 || b[66005] != before[66005]+extra*rules.rate {
		t.Errorf("bag after the exchange: %v", b)
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != 1 || len(s.Data1List) != 4 {
		t.Errorf("data1 %d, sites %v", s.Data1, s.Data1List)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("it exchanged twice")
	}
	// the shop charges in villa coins (3053: 15 coins)
	coins := bag()[66005]
	purchase := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(shop), Cmd: proto.Uint32(1), Arg1: proto.Uint32(3053), Arg2: proto.Uint32(2)})
	if purchase.GetResult() != 0 || bag()[66005] != coins-30 {
		t.Errorf("shop purchase: result %d, coins %d -> %d", purchase.GetResult(), coins, bag()[66005])
	}
}

// TestEngine_DelegationLetters: the 2026 Valentine delegation (type 133,
// 50400). cmd 1 picks the character (data1, up to config_data[3] times); the
// item with a limit (config_data[1]) gives experience to its medal up to
// config_data[2] per day since the start, the others without that limit, and
// never more than the medal's cap.
func TestEngine_DelegationLetters(t *testing.T) {
	const page = 50400
	config := openFrom(t, page, activityTypeLoveLetterUp, 2)
	rules := loveLetterUpRulesOf(config)
	if rules.limited != 120001 || rules.perDay == 0 || rules.changes == 0 {
		t.Fatalf("rules %+v", rules)
	}
	var free uint32
	for item, act := range loveLetterExpItems() {
		if act == page && item != rules.limited {
			free = item
		}
	}
	if loveLetterExpItems()[rules.limited] != page || free == 0 {
		t.Fatalf("experience items: %v", loveLetterExpItems())
	}
	var groups []uint32
	for group, character := range loverCharacters {
		if character.ExpUp > 0 && character.ExpUpperLimit > 3*rules.perDay {
			groups = append(groups, group)
		}
	}
	slices.Sort(groups)
	if len(groups) < 2 {
		t.Fatalf("characters with a medal: %d", len(groups))
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	pick := func(group uint32) uint32 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(group)}).GetResult()
	}
	give := func(item, n uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, item, n}})) })
	}
	exp := func(group uint32) uint32 {
		medals, err := game.DB.ListLoveLetterMedals(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range medals {
			if m.GroupID == group {
				return m.Exp
			}
		}
		return 0
	}
	if r := pick(999999999); r == 0 {
		t.Error("picked a character without a medal")
	}
	if r := pick(groups[0]); r != 0 {
		t.Fatalf("choosing: result %d", r)
	}
	if r := pick(groups[0]); r == 0 {
		t.Error("picked the same character again")
	}
	// the item with a limit: on the second day up to 2 x perDay count
	give(rules.limited, 3*rules.perDay)
	if e := exp(groups[0]); e != 2*rules.perDay {
		t.Errorf("experience with the limited item: %d, expected %d", e, 2*rules.perDay)
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != groups[0] || s.Data2 != 2*rules.perDay || s.Data3 != 1 {
		t.Errorf("state %+v", s)
	}
	give(rules.limited, 10)
	if e := exp(groups[0]); e != 2*rules.perDay {
		t.Errorf("the limited item kept counting: %d", e)
	}
	// the other item does not have that limit, but it has the medal's cap
	give(free, 50)
	if e := exp(groups[0]); e != 2*rules.perDay+50 {
		t.Errorf("experience with the unlimited item: %d", e)
	}
	give(free, loverCharacters[groups[0]].ExpUpperLimit)
	if e := exp(groups[0]); e != loverCharacters[groups[0]].ExpUpperLimit {
		t.Errorf("went over the medal's cap: %d of %d", e, loverCharacters[groups[0]].ExpUpperLimit)
	}
	// on changing character the experience goes to the new one
	if r := pick(groups[1]); r != 0 {
		t.Fatalf("changing character: result %d", r)
	}
	give(free, 7)
	if e := exp(groups[1]); e != 7 {
		t.Errorf("experience of the second character: %d", e)
	}
	// the changes have a cap
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data3 = rules.changes
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if r := pick(groups[0]); r == 0 {
		t.Error("changed character more times than the cap")
	}
}

// TestEngine_PuzzleOfLetters: the card puzzle page (type 102, 4887). cmd 1
// records a won stage (the fight is the client's); cmd 2 gives the reward
// with every stage, once: the gear the page names.
func TestEngine_PuzzleOfLetters(t *testing.T) {
	config := openTestActivity(t, 4887, activityTypeCardPuzzle)
	rules := cardPuzzleRulesOf(config)
	if len(rules.stages) != 5 || len(rules.prizes) != 1 || len(cardPuzzleDrops[rules.prizes[0][1]]) != 1 {
		t.Fatalf("rules %+v", rules)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4887), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	if r := op(1, 999).GetResult(); r == 0 {
		t.Error("recorded a stage that is not the page's")
	}
	all := rules.prizes[0][0]
	if r := op(2, all).GetResult(); r == 0 {
		t.Error("gave the reward without stages")
	}
	for _, stage := range rules.stages {
		if r := op(1, stage).GetResult(); r != 0 {
			t.Fatalf("stage %d: result %d", stage, r)
		}
	}
	if r := op(1, rules.stages[0]).GetResult(); r != 0 {
		t.Errorf("repeating a won stage: result %d", r)
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	cardPuzzleInfo(info, lists[4887])
	if !slices.Equal(info.GetData2List(), rules.stages) {
		t.Errorf("data2_list %v, stages %v", info.GetData2List(), rules.stages)
	}
	reward := op(2, all)
	if reward.GetResult() != 0 || len(reward.GetAwardList()) != 1 || reward.GetAwardList()[0].GetType() != dropTypeEquip || reward.GetAwardList()[0].GetId() != 3980 {
		t.Fatalf("reward: result %d, %v", reward.GetResult(), reward.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, config); !slices.Equal([]uint32(s.Data1List), []uint32{all}) {
		t.Errorf("data1_list %v", s.Data1List)
	}
	if r := op(2, all).GetResult(); r == 0 {
		t.Error("gave the reward twice")
	}
	gears, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("equip_data_statistics")
	if err != nil || gears[3980].Name != "Anti-EM Commands" {
		t.Errorf("gear 3980: %q (%v)", gears[3980].Name, err)
	}
}

// TestEngine_SignatureWithManual: the sign-in the player does by hand (type
// 109, 5082). cmd 1 signs the day (once per day); cmd 2 gives, in order, the
// reward of each signed day still to claim (activity_event_sign).
func TestEngine_SignatureWithManual(t *testing.T) {
	config := openFrom(t, 5082, activityTypeManualSign, 1)
	days := manualSignDrops()[5082]
	if len(days) != 3 || days[0] == nil {
		t.Fatalf("rewards of 5082: %v", days)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5082), Cmd: proto.Uint32(cmd)})
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("gave a reward without signing")
	}
	if r := op(1).GetResult(); r != 0 {
		t.Fatalf("signing: result %d", r)
	}
	if r := op(1).GetResult(); r == 0 {
		t.Error("signed the same day twice")
	}
	reward := op(2)
	if reward.GetResult() != 0 || !paysEntries(reward.GetAwardList(), days[0]) {
		t.Fatalf("reward of the first day: result %d, %v", reward.GetResult(), reward.GetAwardList())
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("gave the first day's reward twice")
	}
	// two more days signed (the third and the fifth since the start): rewards 2 and 3
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1, state.Data1List = 3, append(state.Data1List, 3, 5)
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	reward = op(2)
	if reward.GetResult() != 0 || !paysEntries(reward.GetAwardList(), days[1], days[2]) {
		t.Fatalf("rewards of days 2 and 3: result %d, %v", reward.GetResult(), reward.GetAwardList())
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	manualSignInfo(info, lists[5082])
	if s := stateOf(t, game, c.ID, config); s.Data2 != 3 || !slices.Equal(info.GetData2List(), []uint32{1, 2, 3}) {
		t.Errorf("data2 %d, data2_list %v", s.Data2, info.GetData2List())
	}
	if r := op(2).GetResult(); r == 0 {
		t.Error("gave more rewards than the sign-in has days")
	}
}

// TestEngine_BonusOfDailyStage: with the bonus page open (type 126, 50030),
// winning the daily stage it names adds its drop to the rewards; without it,
// or on another stage, it does not.
func TestEngine_BonusOfDailyStage(t *testing.T) {
	now := time.Now()
	if d := dailyStageBonus(201, nil, now); len(d) != 0 {
		t.Fatalf("bonus with the page closed: %v", d)
	}
	openTestActivity(t, 50030, activityTypeDailyStageBonus)
	// five Mystery Gear Parts, each drawn
	d, parts := dailyStageBonus(201, nil, now), uint32(0)
	for _, drop := range d {
		if !slices.Contains(dropPools[54016], dropRef{drop.GetType(), drop.GetId()}) {
			t.Errorf("bonus of stage 201: %d/%d isn't one of the parts", drop.GetType(), drop.GetId())
		}
		parts += drop.GetNumber()
	}
	if parts != 5 {
		t.Fatalf("bonus of stage 201: %v", d)
	}
	if d := dailyStageBonus(501, nil, now); len(d) != 0 {
		t.Errorf("bonus on a stage the page does not name: %v", d)
	}
	others := dailyStageBonus(601, configDrops([][]uint32{{dropTypeItem, 15008, 10}}), now)
	if len(others) != 1 || others[0].GetNumber() != 60 {
		t.Errorf("the bonus was not added to the same item: %v", others)
	}
}

// TestEngine_Zuma: the Zuma rounds of the Youkai Resort (type 105, 4990).
// Story: the next one, one per day since the start; exclusive ones: with
// their item in the bag; endless: with the story done and a new record, it
// gives the steps it passes; the invitation, with the story done and once.
func TestEngine_Zuma(t *testing.T) {
	official(t)
	config := openFrom(t, 4990, activityTypeZuma, 3)
	rules := zumaRulesOf(config)
	if len(rules.story) != 7 || len(rules.exclusiveItems) != 3 || len(rules.scores) != 8 || rules.invitation == 0 {
		t.Fatalf("rules %+v", rules)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	round := func(kind, n uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(1), Arg1: proto.Uint32(kind), Arg2: proto.Uint32(n)})
	}
	pt := func(r *protobuf.SC_11203) uint32 {
		for _, d := range r.GetAwardList() {
			if d.GetType() == dropTypeResource && d.GetId() == 369 {
				return d.GetNumber()
			}
		}
		return 0
	}
	if r := round(zumaRoundStory, 2).GetResult(); r == 0 {
		t.Error("played the second round before the first")
	}
	for n := uint32(1); n <= 3; n++ {
		r := round(zumaRoundStory, n)
		if r.GetResult() != 0 || pt(r) == 0 {
			t.Fatalf("story round %d: result %d, %v", n, r.GetResult(), r.GetAwardList())
		}
	}
	if r := round(zumaRoundStory, 4).GetResult(); r == 0 {
		t.Error("played the fourth round on the third day")
	}
	if r := round(zumaRoundEndless, 5000).GetResult(); r == 0 {
		t.Error("recorded a record without finishing the story")
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("gave the invitation without finishing the story")
	}
	// exclusive ones: with their item
	if r := round(zumaRoundExclusive, 1).GetResult(); r == 0 {
		t.Error("played an exclusive round without its item")
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddItem(rules.exclusiveItems[0], 1) })
	if r := round(zumaRoundExclusive, 1); r.GetResult() != 0 || pt(r) == 0 {
		t.Fatalf("exclusive round: result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if r := round(zumaRoundExclusive, 1); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("repeating the exclusive one: result %d, rewards %v", r.GetResult(), r.GetAwardList())
	}
	// the whole story (the days left)
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 = 7
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	one := pt(round(zumaRoundEndless, rules.scores[0][0]+200))
	if one == 0 {
		t.Fatal("the first score step gave nothing")
	}
	if r := round(zumaRoundEndless, rules.scores[0][0]+100).GetResult(); r == 0 {
		t.Error("accepted a score lower than the record")
	}
	// from 1200 to 3500 it passes three steps (1500, 2000, 3000)
	three := round(zumaRoundEndless, 3500)
	expected := uint32(0)
	for _, e := range rules.scores[1:4] {
		for _, d := range zumaDrops()[e[1]] {
			if d[0] == dropTypeResource && d[1] == 369 {
				expected += d[2]
			}
		}
	}
	if three.GetResult() != 0 || pt(three) != expected {
		t.Errorf("three steps: result %d, PT %d, expected %d", three.GetResult(), pt(three), expected)
	}
	inv := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)})
	if inv.GetResult() != 0 || len(inv.GetAwardList()) == 0 {
		t.Fatalf("invitacion: result %d, %v", inv.GetResult(), inv.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, config); s.Data1 != 7 || s.Data2 != 3500 || s.Data3 != 1 || !slices.Equal([]uint32(s.Data1List), []uint32{1}) {
		t.Errorf("state %+v", s)
	}
	if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(2)}).GetResult(); r == 0 {
		t.Error("gave the invitation twice")
	}
}

// TestEngine_Zuma_StoryRewards: the seven story rounds give what the wiki EN says
// of each day, and their four Onsen Notes reach the resort's onsen (4981), whose
// last four places they open. Every other round has its drop.
func TestEngine_Zuma_StoryRewards(t *testing.T) {
	official(t)
	config := openFrom(t, 4990, activityTypeZuma, 8)
	onsen := openTestActivity(t, 4981, activityTypeHotSpring)
	const talismans, notes = 369, 59486
	days := [][][3]uint32{
		{{dropTypeItem, 16003, 1}, {dropTypeVItem, notes, 1}},
		{{dropTypeItem, 50004, 5}},
		{{dropTypeResource, ResourceOil, 300}, {dropTypeVItem, notes, 1}},
		{{dropTypeItem, 30034, 1}},
		{{dropTypeItem, 20013, 1}, {dropTypeVItem, notes, 1}},
		{{dropTypeItem, 18023, 1}},
		{{dropTypeFurniture, 303112, 1}, {dropTypeVItem, notes, 1}},
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	for day, want := range days {
		r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(4990), Cmd: proto.Uint32(1), Arg1: proto.Uint32(zumaRoundStory), Arg2: proto.Uint32(uint32(day + 1))})
		got := map[[2]uint32]uint32{}
		for _, drop := range r.GetAwardList() {
			got[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
		}
		for _, drop := range append(want, [3]uint32{dropTypeResource, talismans, 150}) {
			if got[[2]uint32{drop[0], drop[1]}] != drop[2] {
				t.Errorf("day %d gives %v, want %v", day+1, r.GetAwardList(), drop)
			}
		}
		if r.GetResult() != 0 || len(got) != len(want)+1 {
			t.Errorf("day %d answers %d with %v", day+1, r.GetResult(), r.GetAwardList())
		}
	}
	if coins := hotSpringsOf(t, game, c.ID, onsen).Data2; coins != 4 {
		t.Errorf("the onsen has %d notes, want 4", coins)
	}
	rules := zumaRulesOf(config)
	given := append(slices.Clone(rules.story), rules.exclusiveDrop, rules.invitation)
	for _, step := range rules.scores {
		given = append(given, step[1])
	}
	for _, id := range given {
		if len(zumaDrops()[id]) == 0 {
			t.Errorf("nothing says what drop %d gives", id)
		}
	}
}

// TestEngine_Dreamland: the park (type 118, 5560). cmd 3 records an
// explored thing; cmd 1 gives a map's opening reward and cmd 2 the
// exploration one with a recorded thing of each group of the map; once each.
func TestEngine_Dreamland(t *testing.T) {
	config := openTestActivity(t, 5560, activityTypeDreamland)
	chapterMap := dreamlandMaps()[1]
	if len(dreamlandMaps()) != 6 || len(chapterMap.Explore) == 0 || len(chapterMap.UnlockDropDisplay) != 1 || len(chapterMap.ExploreDropDisplay) != 1 {
		t.Fatalf("park maps: %d, map 1: %+v", len(dreamlandMaps()), chapterMap)
	}
	ofGroup := map[uint32]uint32{}
	for objectID, group := range dreamlandGroups() {
		if ofGroup[group] == 0 || objectID < ofGroup[group] {
			ofGroup[group] = objectID
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5560), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	open := op(dreamlandMapAward, 1)
	if open.GetResult() != 0 || len(open.GetAwardList()) != 1 || open.GetAwardList()[0].GetId() != chapterMap.UnlockDropDisplay[0][1] {
		t.Fatalf("opening reward: result %d, %v", open.GetResult(), open.GetAwardList())
	}
	if r := op(dreamlandMapAward, 1).GetResult(); r == 0 {
		t.Error("gave the opening reward twice")
	}
	if r := op(dreamlandMapAward, 99).GetResult(); r == 0 {
		t.Error("gave the reward of a map that does not exist")
	}
	if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
		t.Error("gave the exploration reward without exploring")
	}
	if r := op(dreamlandRecord, 9999).GetResult(); r == 0 {
		t.Error("recorded a thing that does not exist")
	}
	for i, group := range chapterMap.Explore {
		if r := op(dreamlandRecord, ofGroup[group]).GetResult(); r != 0 {
			t.Fatalf("recording thing %d: result %d", ofGroup[group], r)
		}
		if i < len(chapterMap.Explore)-1 {
			if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
				t.Error("gave the exploration reward with groups unexplored")
			}
		}
	}
	explore := op(dreamlandExploreAward, 1)
	if explore.GetResult() != 0 || len(explore.GetAwardList()) != 1 || explore.GetAwardList()[0].GetNumber() != chapterMap.ExploreDropDisplay[0][2] {
		t.Fatalf("exploration reward: result %d, %v", explore.GetResult(), explore.GetAwardList())
	}
	if r := op(dreamlandExploreAward, 1).GetResult(); r == 0 {
		t.Error("gave the exploration reward twice")
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := &protobuf.ACTIVITYINFO{}
	dreamlandInfo(info, lists[5560])
	if s := stateOf(t, game, c.ID, config); !slices.Equal([]uint32(s.Data1List), []uint32{1}) || !slices.Equal(info.GetData2List(), []uint32{1}) || len(info.GetData3List()) != len(chapterMap.Explore) {
		t.Errorf("data1_list %v, data2_list %v, data3_list %v", s.Data1List, info.GetData2List(), info.GetData3List())
	}
}

// TestEngine_Castle: the castle investigation (type 106, 5055). The first
// story gives a die; the die also arrives as a placeholder item of the sunk
// enemies page. Each roll (d100): 50 or less opens the whole chapter and
// spends the die; more, only up to its "game over" and the die stays. With
// eight successes the castle is fully open.
func TestEngine_Castle(t *testing.T) {
	config := openTestActivity(t, 5055, activityTypeCastle)
	rules := castleRulesOf(config)
	if rules.first != 4561 || len(rules.stories) != 24 || rules.stories[0] != 4564 || rules.stories[1] != 4565 || rules.stories[2] != 4566 {
		t.Fatalf("rules %+v", rules)
	}
	if castleDice()[59496] != 5055 {
		t.Fatalf("dice: %v", castleDice())
	}
	if kind, id := placeholderDrop(dropTypeItem, 59496); kind != dropTypeVItem || id != 59496 {
		t.Errorf("the die paid as an item: (%d, %d)", kind, id)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	op := func(cmd, a1 uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5055), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1)})
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("rolled without dice")
	}
	if r := op(3, 4564).GetResult(); r == 0 {
		t.Error("gave the first die for another story")
	}
	if r := op(3, rules.first).GetResult(); r != 0 {
		t.Fatalf("first story: result %d", r)
	}
	if s := stateOf(t, game, c.ID, config); s.Data2 != 1 {
		t.Fatalf("dice after the first story: %d", s.Data2)
	}
	// asked again (the game closed during the intro): 0, without another die
	if r := op(3, rules.first).GetResult(); r != 0 {
		t.Errorf("the first story again: result %d", r)
	}
	if s := stateOf(t, game, c.ID, config); s.Data2 != 1 {
		t.Errorf("gave the first die twice: %d dice", s.Data2)
	}
	// the dice of the sunk enemies page arrive as item [2, 59496, n]
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 59496, 20}})) })
	if s := stateOf(t, game, c.ID, config); s.Data2 != 21 {
		t.Fatalf("dice after the reward: %d", s.Data2)
	}
	// the first story's room is open from the start (CastleMainScene:InitData),
	// the second only with a roll
	if r := op(2, rules.stories[0]).GetResult(); r != 0 {
		t.Errorf("the first story before rolling: result %d", r)
	}
	if r := op(2, rules.stories[1]).GetResult(); r == 0 {
		t.Error("opened the second story before the first roll")
	}
	exitos, rolls := 0, 0
	for chapter := 1; chapter <= 8; {
		before := stateOf(t, game, c.ID, config)
		r := op(1, 0)
		rolls++
		if r.GetResult() != 0 || len(r.GetNumber()) != 2 || r.GetNumber()[0] < 1 || r.GetNumber()[0] > 100 {
			t.Fatalf("roll %d: result %d, number %v", rolls, r.GetResult(), r.GetNumber())
		}
		now := stateOf(t, game, c.ID, config)
		if r.GetNumber()[1] != now.Data1 {
			t.Fatalf("roll %d: number[2] %d, data1 %d", rolls, r.GetNumber()[1], now.Data1)
		}
		if r.GetNumber()[0] <= castleRollSuccess {
			if now.Data1 != rules.stories[chapter*3-1] || now.Data2 != before.Data2-1 {
				t.Fatalf("success in chapter %d: data1 %d (expected %d), dice %d -> %d", chapter, now.Data1, rules.stories[chapter*3-1], before.Data2, now.Data2)
			}
			exitos++
			chapter++
		} else if now.Data1 != rules.stories[chapter*3-2] || now.Data2 != before.Data2 {
			t.Fatalf("failure in chapter %d: data1 %d (expected %d), dice %d -> %d", chapter, now.Data1, rules.stories[chapter*3-2], before.Data2, now.Data2)
		}
		if rolls > 400 {
			t.Fatal("400 rolls without opening the castle")
		}
	}
	final := stateOf(t, game, c.ID, config)
	if exitos != 8 || final.Data1 != rules.stories[23] || final.Data2 != 13 {
		t.Errorf("at the end: %d successes, data1 %d, dice %d", exitos, final.Data1, final.Data2)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("rolled with the castle fully open")
	}
	if r := op(2, rules.stories[10]); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != final.Data1 {
		t.Errorf("opening a story: result %d, number %v", r.GetResult(), r.GetNumber())
	}
	if r := op(2, 1).GetResult(); r == 0 {
		t.Error("opened a story that is not the castle's")
	}
	t.Logf("castle open in %d rolls (%d successes)", rolls, exitos)
}

// TestEngine_ChristmasUS: the EN server's 2024 Christmas page (type 121,
// 30890) with its token counter (type 122, 30891). Its daily tasks arrive
// with the other activity ones (SC_20201) and are claimed with CS_20205; each
// one gives a Gacha Token (86409, virtual_type 101), which adds to 30891's
// data1, what the page shows in awardNum.
func TestEngine_ChristmasUS(t *testing.T) {
	const page, counterAct, tokenItem = 30890, 30891, 86409
	openTasks(t, page)
	countRows := openTestActivity(t, counterAct, 122)
	if islandDraw.tickets[tokenItem] != counterAct {
		t.Fatalf("token %d adds to %d, the client says %d", tokenItem, islandDraw.tickets[tokenItem], counterAct)
	}
	var theTasks []uint32
	for _, a := range openTaskActivities(time.Now()) {
		if a.id == page {
			for _, task := range a.tasks {
				theTasks = append(theTasks, task.taskID)
			}
		}
	}
	if len(theTasks) != 16 || !slices.Contains(theTasks, 20995) || !slices.Contains(theTasks, 21061) {
		t.Fatalf("the page's tasks: %v", theTasks)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	claim := func(task uint32) *protobuf.SC_20206 {
		client := fakeClient(c.ID)
		if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(page), TaskIds: []uint32{task}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_20206](t, client, 20206)
	}
	// "Log in to the game" is done on login; "Build 3 ships" is not
	if r := claim(20996); r.GetResult() == 0 {
		t.Error("claimed 'Build 3 ships' without building")
	}
	r := claim(20995)
	if r.GetResult() != 0 || len(r.GetAwardList()) != 1 || r.GetAwardList()[0].GetType() != dropTypeVItem || r.GetAwardList()[0].GetId() != tokenItem {
		t.Fatalf("claiming 'Log in to the game': result %d, %v", r.GetResult(), r.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, countRows); s.Data1 != 1 {
		t.Errorf("tokens after one task: %d", s.Data1)
	}
	if r := claim(20995); r.GetResult() == 0 {
		t.Error("claimed the same task twice")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubBuild, Count: 3})
		return nil
	})
	if r := claim(20996); r.GetResult() != 0 {
		t.Fatalf("claiming 'Build 3 ships' with 3 built: result %d", r.GetResult())
	}
	if s := stateOf(t, game, c.ID, countRows); s.Data1 != 2 {
		t.Errorf("tokens after two tasks: %d", s.Data1)
	}
}

// TestEngine_TownOfWest: the frontier town (type 116, 5523) with its tasks
// (5534 and 5536). Gold accumulates over time; upgrading a site collects it,
// gives Prosperity and counts for "Reach Ranch Lv. N"; raising the town asks
// for Prosperity and gold; the pioneers give bubbles and more affection;
// "Submit 1,000,000 ingots" spends the gold and opens again; the oil ones do
// not. Two bubbles give 1500 and 1350 ingots.
func TestEngine_TownOfWest(t *testing.T) {
	official(t)
	const town, tasks, tasksOil, prosperityRes, ingotsRes = 5523, 5534, 5536, 65010, 65011
	config := openTestActivity(t, town, activityTypeFrontierTown)
	openTasks(t, tasks)
	openTasks(t, tasksOil)
	tables, err := frontierTables()
	if err != nil {
		t.Fatal(err)
	}
	if len(tables.levels) != 15 || len(tables.places) != 53 || tables.interval != 5400 || tables.bubbles != 3 || tables.favor != 1 || tables.exp[prosperityRes] != town || tables.gold[ingotsRes] != town {
		t.Fatalf("town tables: %d levels, %d sites, bubble %d s x%d, affection %d, items %v %v", len(tables.levels), len(tables.places), tables.interval, tables.bubbles, tables.favor, tables.exp, tables.gold)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	theState := func() frontierState {
		state := stateOf(t, game, c.ID, config)
		lists, err := activityKeyValues(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return frontierStateOf(config, state, lists[town], tables)
	}
	op := func(when time.Time, cmd, a1 uint32, list []uint32, kv []*protobuf.KVDATA) ([]uint32, []*protobuf.DROPINFO, error) {
		var number []uint32
		var drops []*protobuf.DROPINFO
		var opErr error
		inTx(t, game, c.ID, func(tx *Tx) error {
			number, drops, opErr = tx.operateFrontier(config, &protobuf.CS_11202{ActivityId: proto.Uint32(town), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(a1), ArgList: list, Kvargs1: kv}, when)
			if opErr != nil {
				return nil
			}
			return tx.grantDrops(drops)
		})
		return number, drops, opErr
	}
	claim := func(act, task uint32) (*protobuf.SC_20206, []sentOne) {
		client := fakeClient(c.ID)
		if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(act), TaskIds: []uint32{task}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_20206](t, client, 20206), sentPackets(t, client)
	}
	// at the start: level 1, the ranch at level 0, no gold
	if s := theState(); s.level != 1 || s.places[1] != 1 || s.gold != 0 || s.exp != 0 {
		t.Fatalf("new town: %+v", s)
	}
	t0 := time.Now().Add(-2 * time.Hour)
	// the ranch to level 1: free, gives 10 Prosperity and counts for its task
	number, drops, opErr := op(t0, 2, 1, nil, nil)
	if opErr != nil || len(number) != 1 || number[0] != uint32(t0.Unix()) || len(drops) != 1 || drops[0].GetId() != prosperityRes || drops[0].GetNumber() != 10 {
		t.Fatalf("upgrading the ranch: %v, number %v, drops %v", opErr, number, drops)
	}
	if s := theState(); s.places[1] != 2 || s.exp != 10 {
		t.Fatalf("after upgrading the ranch: %+v", s)
	}
	if _, _, opErr := op(t0, 2, 1, nil, nil); opErr == nil {
		t.Error("upgraded a site with the old row")
	}
	r, notices := claim(tasks, 20442) // "Reach Ranch Lv. 1": 100 Ingots
	if r.GetResult() != 0 {
		t.Fatalf("claiming 'Reach Ranch Lv. 1': result %d", r.GetResult())
	}
	withTown := false
	for _, m := range notices {
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == town {
			withTown = true
		}
	}
	if s := theState(); s.gold != 100*frontierIngot || !withTown {
		t.Fatalf("the task's 100 Ingots: gold %d, town notice %v", s.gold, withTown)
	}
	if r, _ := claim(tasks, 20443); r.GetResult() == 0 {
		t.Error("claimed 'Reach Ranch Lv. 2' with the ranch at level 1")
	}
	// 100 s later the ranch made 1000 per second: 100,000 more
	t1 := t0.Add(100 * time.Second)
	if s := theState(); s.usable(tables, uint32(t1.Unix())) != 200000 {
		t.Fatalf("gold at 100 s: %d", s.usable(tables, uint32(t1.Unix())))
	}
	if _, _, opErr := op(t1, 1, 0, nil, nil); opErr == nil {
		t.Error("raised the town without the Prosperity")
	}
	if _, _, opErr := op(t1, 2, 2, nil, nil); opErr != nil { // costs 50,000
		t.Fatal(opErr)
	}
	if _, _, opErr := op(t1, 2, 3, nil, nil); opErr != nil { // costs 100,000
		t.Fatal(opErr)
	}
	if s := theState(); s.gold != 50000 || s.exp != 30 || s.places[1] != 4 {
		t.Fatalf("after two upgrades: %+v", s)
	}
	if _, _, opErr := op(t1, 2, 4, nil, nil); opErr == nil {
		t.Error("upgraded the ranch to level 4 with the town at level 1")
	}
	// the town to level 2: 30 Prosperity and 50,000 gold
	if number, _, opErr := op(t1, 1, 0, nil, nil); opErr != nil || len(number) != 1 {
		t.Fatalf("raising the town: %v %v", opErr, number)
	}
	if s := theState(); s.level != 2 || s.gold != 0 || s.exp != 30 {
		t.Fatalf("town at level 2: %+v", s)
	}
	if r, _ := claim(tasks, 20446); r.GetResult() != 0 { // "Reach Town Level 2"
		t.Errorf("claiming 'Reach Town Level 2': result %d", r.GetResult())
	}
	if _, _, opErr := op(t1, 2, 4, nil, nil); opErr == nil {
		t.Error("upgraded without gold")
	}
	t2 := t1.Add(250 * time.Second) // 1200 per second: 300,000
	if _, _, opErr := op(t2, 2, 4, nil, nil); opErr != nil {
		t.Fatal(opErr)
	}
	if s := theState(); s.gold != 0 || s.places[1] != 5 {
		t.Fatalf("ranch at level 4: %+v", s)
	}
	// pioneers: three spots at level 2; a bubble every 5400 s, up to 3
	ships, err := game.DB.Queries.ListShipsByCommander(ctx, c.ID)
	if err != nil || len(ships) == 0 {
		t.Fatalf("the commander's ships: %v %d", err, len(ships))
	}
	ship := ships[0].ID
	kv := func(place, id uint32) []*protobuf.KVDATA {
		return []*protobuf.KVDATA{{Key: proto.Uint32(place), Value: proto.Uint32(id)}}
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(4, ship)); opErr == nil {
		t.Error("placed a pioneer on a spot the level does not open")
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(1, ship)); opErr != nil {
		t.Fatal(opErr)
	}
	if _, _, opErr := op(t2, 3, 0, nil, kv(2, ship)); opErr == nil {
		t.Error("placed the same ship on two spots")
	}
	t3 := t2.Add(2*5400*time.Second + 10*time.Second)
	before := theState().gold
	number, drops, opErr = op(t3, 4, 0, []uint32{1}, nil)
	// the drop goes in town units (the client shows number / 1000)
	if opErr != nil || len(number) != 1 || len(drops) != 1 || drops[0].GetId() != ingotsRes || drops[0].GetNumber() != (1500+1350)*frontierIngot {
		t.Fatalf("two bubbles: %v, number %v, drops %v", opErr, number, drops)
	}
	if s := theState(); s.gold != before+2850*frontierIngot || s.clocks[1] != uint32(t3.Unix()) {
		t.Fatalf("gold after the bubbles: %d (before %d)", s.gold, before)
	}
	// extra affection for the pioneer on a win
	exps := battleShips{exps: []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(ship), Intimacy: proto.Uint32(maxIntimacy + 4)}}, updated: []db.Ship{{ID: ship, Intimacy: 5000}}}
	if err := game.frontierPioneerAffinity(ctx, c.ID, &exps, true, time.Now()); err != nil || exps.exps[0].GetIntimacy() != maxIntimacy+5 || exps.updated[0].Intimacy != 5001 {
		t.Errorf("the pioneer's affection: %v, %d, %d", err, exps.exps[0].GetIntimacy(), exps.updated[0].Intimacy)
	}
	// up to her own cap, 200 oathed, and never less than she has
	for _, pioneer := range []struct{ has, propose, want uint32 }{{maxIntimacy, 0, maxIntimacy}, {15000, 1, 15001}, {20000, 1, 20000}} {
		exps.updated[0] = db.Ship{ID: ship, Intimacy: pioneer.has, Propose: pioneer.propose}
		if err := game.frontierPioneerAffinity(ctx, c.ID, &exps, true, time.Now()); err != nil || exps.updated[0].Intimacy != pioneer.want {
			t.Errorf("a pioneer with %d (oathed %d): %v, %d, want %d", pioneer.has, pioneer.propose, err, exps.updated[0].Intimacy, pioneer.want)
		}
	}
	// settling the gold: number[2] is the time
	t4 := t3.Add(10 * time.Second)
	if number, _, opErr := op(t4, 5, 0, nil, nil); opErr != nil || len(number) != 2 || number[1] != uint32(t4.Unix()) {
		t.Fatalf("asentar: %v %v", opErr, number)
	}
	// what the game reads: level, sites, spots and the split gold
	info := &protobuf.ACTIVITYINFO{}
	lists, _ := activityKeyValues(ctx, game.DB.Queries, c.ID)
	frontierInfo(config, stateOf(t, game, c.ID, config), info, lists[town])
	s := theState()
	if info.GetData2() != 2 || info.GetData1() != s.exp || len(info.GetDate1KeyValueList()) != 3 || info.GetDate1KeyValueList()[0].GetValueList()[0].GetKey() != 5 || info.GetDate1KeyValueList()[1].GetValueList()[0].GetKey() != ship {
		t.Fatalf("town info: %v", info)
	}
	parts := info.GetDate1KeyValueList()[2].GetValueList()
	if uint64(parts[0].GetValue())+uint64(parts[1].GetValue())*townMillion+uint64(parts[2].GetValue())*townBillion != s.gold {
		t.Errorf("split gold %v, gold %d", parts, s.gold)
	}
	// "Submit 1,000,000 ingots": with level 2's cap it is not enough
	if r, _ := claim(tasks, 20460); r.GetResult() == 0 {
		t.Error("submitted 1,000,000 ingots without having them")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, state, s, err := tx.loadFrontier(config)
		if err != nil {
			return err
		}
		s.level, s.gold = 10, 2*townBillion
		return tx.saveFrontier(config, state, s)
	})
	r, notices = claim(tasks, 20460)
	if r.GetResult() != 0 {
		t.Fatalf("delivering 1,000,000 ingots: result %d", r.GetResult())
	}
	again, withTown := false, false
	for _, m := range notices {
		if push, ok := m.Msg.(*protobuf.SC_20203); ok && len(push.GetInfo()) == 1 && push.GetInfo()[0].GetTasks()[0].GetId() == 20460 {
			again = true
		}
		if push, ok := m.Msg.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == town {
			withTown = true
		}
	}
	if s := theState(); s.gold < townBillion || s.gold > townBillion+100_000_000 || !again || !withTown {
		t.Errorf("after submitting: gold %d, open again %v, town notice %v", s.gold, again, withTown)
	}
	// the spent-oil ones give ingots only once
	inTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(TaskEvent{SubType: TaskSubSpendOil, Count: 250})
		return nil
	})
	before = theState().gold
	r, notices = claim(tasksOil, 20486)
	if r.GetResult() != 0 {
		t.Fatalf("claiming 'Spent a total of 250 Oil': result %d", r.GetResult())
	}
	for _, m := range notices {
		if _, ok := m.Msg.(*protobuf.SC_20203); ok {
			t.Error("the oil task opened again")
		}
	}
	if s := theState(); s.gold != before+100000*frontierIngot {
		t.Errorf("the oil task's 100,000 Ingots: gold %d (before %d)", s.gold, before)
	}
	if r, _ := claim(tasksOil, 20486); r.GetResult() == 0 {
		t.Error("claimed the oil task twice")
	}
}

// TestEngine_TwoEventsTogether: what the game asks for a single activity of
// a type when a rotation opens two. Random missions (110): asking for one
// draws those of all. Research catch-up (69): the blueprints go to the one
// with the lowest id that is not complete.
func TestEngine_TwoEventsTogether(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	// two events with random missions
	var random []activityConfig
	for _, id := range slices.Sorted(maps.Keys(randomDailyPools())) {
		if len(randomDailyPools()[id]) > 0 && activityConfigs[id].Type == activityTypeRandomDailyTask && len(random) < 2 {
			random = append(random, openTestActivity(t, id, activityTypeRandomDailyTask))
		}
	}
	if len(random) < 2 {
		t.Fatalf("two random-mission activities with a list are needed: %d", len(random))
	}
	var notices []proto.Message
	tx, _ := inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.drawRandomDailies(random[0], 1, time.Now())
		notices = tx.pushesAfterReply
		return err
	})
	_ = tx
	for _, config := range random {
		if s := stateOf(t, game, c.ID, config); s.Data1 == 0 {
			t.Errorf("%d's random missions were not drawn", config.ID)
		}
	}
	other := false
	for _, m := range notices {
		if push, ok := m.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == random[1].ID {
			other = true
		}
	}
	if !other {
		t.Errorf("did not notify the other random-mission activity (%d)", random[1].ID)
	}
	// two research catch-ups
	acts := blueprintCatchupActs()
	var ids []uint32
	for _, id := range slices.Sorted(maps.Keys(acts)) {
		if len(ids) < 2 {
			openTestActivity(t, id, activityTypeBlueprintCatchup)
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		t.Fatalf("two catch-ups are needed: %v", ids)
	}
	give := func(n uint32) []*protobuf.DROPINFO {
		var drops []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.researchActivityCatchupDrop(n, time.Now())
			return err
		})
		return drops
	}
	firstOne, second := acts[ids[0]], acts[ids[1]]
	if d := give(firstOne.max); len(d) != 1 || d[0].GetId() != firstOne.item || d[0].GetNumber() != firstOne.max {
		t.Fatalf("blueprints of the first catch-up: %v", d)
	}
	if d := give(2); len(d) != 1 || d[0].GetId() != second.item || d[0].GetNumber() != 2 {
		t.Fatalf("with the first one complete, the blueprints go to the second: %v", d)
	}
	if s := stateOf(t, game, c.ID, activityConfigs[ids[1]]); s.Data1 != 2 {
		t.Errorf("data1 of the second catch-up: %d", s.Data1)
	}
}

// TestEngine_RouletteNinja: The Ninja Scrolls' mission roulette (type 61,
// 5096, activity_event_turning 2: 7 letters of 2 missions). Opening a letter
// (cmd 1, arg1 = cell) draws an unopened one, answers it in number[1] and
// delivers its missions; one per day (data3 < day); cmd 2 closes it when its
// missions are claimed; with the 7 done, cmd 1 without a cell gives
// furniture 305118 only once (EN wiki).
func TestEngine_RouletteNinja(t *testing.T) {
	config := openFrom(t, 5096, activityTypeTurntable, 2)
	row := turningRows()[config.ConfigID]
	if row.TotalNum != 7 || len(row.TaskTable) != 7 {
		t.Fatalf("activity_event_turning %d: %+v", config.ConfigID, row)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	op := func(cmd, cell uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5096), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(cell)})
	}
	claim := func(index uint32) {
		for _, id := range row.TaskTable[index-1] {
			if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(time.Now().Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	open := func(cell uint32) uint32 {
		t.Helper()
		r := op(1, cell)
		if r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] < 1 || r.GetNumber()[0] > 7 {
			t.Fatalf("opening cell %d: result %d, number %v", cell, r.GetResult(), r.GetNumber())
		}
		index := r.GetNumber()[0]
		for _, id := range row.TaskTable[index-1] {
			if _, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatalf("mission %d of letter %d was not delivered: %v", id, index, err)
			}
		}
		return index
	}
	first := open(1)
	if r := op(1, 2).GetResult(); r == 0 {
		t.Error("opened another letter with one in progress")
	}
	if r := op(2, 0).GetResult(); r == 0 {
		t.Error("closed the letter without claiming its missions")
	}
	claim(first)
	// on logging in again the game must still see the letter's claimed missions
	// (otherwise Activity.readyToAchieve gives a Lua error)
	list, err := taskList(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range row.TaskTable[first-1] {
		if !slices.ContainsFunc(list.GetInfo(), func(i *protobuf.TASKINFO) bool { return i.GetId() == id && i.GetSubmitTime() != 0 }) {
			t.Errorf("claimed mission %d is not in SC_20001", id)
		}
	}
	if r := op(2, 0).GetResult(); r != 0 {
		t.Fatalf("closing the letter: result %d", r)
	}
	if r := op(1, 1).GetResult(); r == 0 {
		t.Error("opened the same cell twice")
	}
	second := open(2)
	if second == first {
		t.Errorf("letter %d came out twice", first)
	}
	claim(second)
	if r := op(2, 0).GetResult(); r != 0 {
		t.Fatalf("closing the second: result %d", r)
	}
	if r := op(1, 3).GetResult(); r == 0 {
		t.Error("opened a third letter on the second day")
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("gave the final reward with 2 letters")
	}
	// the 7 done: the final reward, once
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data3, state.Data4, state.Data1List = 7, 0, []uint32{first, second, 1, 1, 1, 1, 1}
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	reward := op(1, 0)
	if reward.GetResult() != 0 || len(reward.GetAwardList()) != 1 || reward.GetAwardList()[0].GetType() != dropTypeFurniture || reward.GetAwardList()[0].GetId() != 305118 {
		t.Fatalf("final reward: result %d, %v", reward.GetResult(), reward.GetAwardList())
	}
	if s := stateOf(t, game, c.ID, config); s.Data2 != 1 || s.Data3 != 8 {
		t.Errorf("after the reward: data2 %d, data3 %d", s.Data2, s.Data3)
	}
	if r := op(1, 0).GetResult(); r == 0 {
		t.Error("gave the final reward twice")
	}
	// the page gets its start day and one cell per spot
	info := &protobuf.ACTIVITYINFO{}
	turntableInfo(config, db.CommanderActivity{}, info)
	if info.GetData1() == 0 || len(info.GetData1List()) != 7 {
		t.Errorf("the page's ACTIVITYINFO: data1 %d, data1_list %v", info.GetData1(), info.GetData1List())
	}
}
