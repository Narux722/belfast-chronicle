package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// islandSeasonOpen leaves only one season's resources open from a day ago.
func islandSeasonOpen(t *testing.T, season uint32) {
	t.Helper()
	for _, id := range sortedKeys(productionGathers) {
		activity := productionGathers[id].ActivityID
		old, ok := activityConfigs[activity]
		if activity == 0 || !ok {
			continue
		}
		t.Cleanup(func() { activityConfigs[activity] = old })
		config := old
		config.Time.Always, config.Time.Start, config.Time.End = false, time.Now().AddDate(-1, 0, 0), time.Now().AddDate(0, 0, -30)
		if activity == season {
			config.Time.Start, config.Time.End = time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 30)
		}
		activityConfigs[activity] = config
	}
}

// seasonResources are a season's resources by the item they give.
func seasonResources(season uint32) map[uint32][]uint32 {
	byItem := map[uint32][]uint32{}
	for _, id := range sortedKeys(productionGathers) {
		if productionGathers[id].ActivityID == season {
			item := gatherDrops(id)[0].GetId()
			byItem[item] = append(byItem[item], id)
		}
	}
	return byItem
}

// TestEngine_Island_SeasonResources: a development season's resources lie
// about the island while it runs, two spots of each of its four, with the
// amount of each spot; one taken is gone until the next 03:00 and counts for
// the season's gathering missions. Another season's aren't there.
func TestEngine_Island_SeasonResources(t *testing.T) {
	want := map[uint32]map[uint32]uint32{ // by season: the item and how many a day its two spots give
		990007: {4015: 8, 4016: 16, 4017: 24, 4018: 8},
		990018: {4029: 16, 4030: 16, 4031: 8, 4032: 16},
		990024: {4001: 8, 4002: 16, 4003: 24, 4004: 6},
		990029: {4043: 8, 4044: 24, 4045: 12, 4046: 12},
	}
	for season, items := range want {
		byItem := seasonResources(season)
		if len(byItem) != len(items) {
			t.Errorf("season %d has %v, want the items %v", season, byItem, items)
		}
		for item, amount := range items {
			got := uint32(0)
			for _, id := range byItem[item] {
				got += gatherDrops(id)[0].GetNumber()
			}
			if len(byItem[item]) != 2 || got != amount {
				t.Errorf("season %d, item %d: %d a day from %d spots, want %d from 2", season, item, got, len(byItem[item]), amount)
			}
		}
	}
	if got := gatherDrops(1)[0]; got.GetId() != 2606 || got.GetNumber() != 1 {
		t.Errorf("a bee nest gives %v, want one honey", got)
	}

	const season, other = 990029, 990024
	islandSeasonOpen(t, season)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	there := func() []uint32 {
		t.Helper()
		var ids []uint32
		inTx(t, game, commander, func(tx *Tx) error {
			state, err := tx.island()
			if err != nil {
				return err
			}
			for _, gather := range state.wildGathers(true, productionNow()) {
				if gather.GetState() == 0 {
					ids = append(ids, gather.GetId())
				}
			}
			return nil
		})
		return ids
	}
	var mission uint32 // one that counts the season's resources
	for _, id := range sortedKeys(islandTasks) {
		for _, target := range islandTasks[id].Targets {
			if config := islandTaskTargets[target]; mission == 0 && config.Type == islandTaskActivityGather && slices.Contains(config.params, season) {
				mission = id
			}
		}
	}
	if mission == 0 {
		t.Fatal("no mission counts the season's resources")
	}
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		info := state.public().TaskInfo
		info.TaskList = append(info.TaskList, &protobuf.PB_TASK{Id: proto.Uint32(mission), Timestamp: proto.Uint32(1)})
		return nil
	})
	before := there()
	for _, id := range sortedKeys(productionGathers) {
		if activity := productionGathers[id].ActivityID; activity != 0 && slices.Contains(before, id) != (activity == season) {
			t.Errorf("resource %d of season %d: there %v while season %d runs", id, activity, slices.Contains(before, id), season)
		}
	}
	take := func(id uint32) *protobuf.SC_21525 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleIslandWildGather(client, &protobuf.CS_21524{IslandId: proto.Uint32(commander), GatherId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_21525](t, client, 21525)
	}
	id := seasonResources(season)[4044][0]
	if got := take(id); got.GetResult() != 0 || len(got.DropList) != 1 || got.DropList[0].GetId() != 4044 || got.DropList[0].GetNumber() != 12 {
		t.Fatalf("daffodils taken: %v, want 12", got)
	}
	if got := take(id); got.GetResult() == 0 {
		t.Fatal("the same daffodils taken twice")
	}
	if got := take(seasonResources(other)[4003][0]); got.GetResult() == 0 {
		t.Fatal("another season's peanuts taken")
	}
	if slices.Contains(there(), id) {
		t.Fatal("the daffodils taken are still there")
	}
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		if n := state.islandItemCount(4044); n != 12 {
			t.Errorf("%d daffodils in the storage, want 12", n)
		}
		if n := islandTaskProgress(islandTask(state, mission), islandTasks[mission].Targets[0]).GetTargetCount(); n != 1 {
			t.Errorf("mission %d counts %d, want one time", mission, n)
		}
		taken, err := state.wildTaken()
		if err != nil {
			return err
		}
		back := time.Unix(int64(taken[id].Until), 0)
		if wait := time.Until(back); wait <= 0 || wait > 24*time.Hour || back.Sub(startOfDay(back)) != 3*time.Hour {
			t.Errorf("they grow back at %v, want the next 03:00 of the server", back)
		}
		return nil
	})
}

// TestEngine_Island_ResourcesBackWhileThere: with the owner on the island, the
// resources it took come back at 03:00, and a season's come and go with it,
// once each.
func TestEngine_Island_ResourcesBackWhileThere(t *testing.T) {
	const season = 990029
	islandSeasonOpen(t, season)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	id := seasonResources(season)[4044][0]
	scene := productionObjects[gatherPos(id, 0)].MapID
	now := serverNow()
	entered := fakeClient(commander)
	if err := game.handleIslandEnter(entered, &protobuf.CS_21202{IslandId: proto.Uint32(commander), Code: proto.String("0")}); err != nil {
		t.Fatal(err)
	}
	if err := game.handleIslandEnterMap(entered, &protobuf.CS_21213{IslandId: proto.Uint32(commander), MapId: proto.Uint32(scene)}); err != nil {
		t.Fatal(err)
	}
	if got := game.islandMapOf(commander); got != scene {
		t.Fatalf("on scene %d, want %d", got, scene)
	}
	if err := game.handleIslandWildGather(fakeClient(commander), &protobuf.CS_21524{IslandId: proto.Uint32(commander), GatherId: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	pushed := func(watch *islandWatch, at time.Time) [][2]uint32 {
		t.Helper()
		client := fakeClient(commander)
		if err := game.islandWatchTick(client, watch, at); err != nil {
			t.Fatal(err)
		}
		var list [][2]uint32
		for _, e := range sentPackets(t, client) {
			if msg, ok := e.Msg.(*protobuf.SC_21528); ok {
				for _, gather := range msg.GatherList {
					list = append(list, [2]uint32{gather.GetId(), gather.GetPushType()})
				}
			}
		}
		return list
	}
	watch := &islandWatch{day: startOfDay(now).Unix(), tradeDay: islandTradeDay(now).Unix(), seasons: openGatherSeasons(now)}
	if got := pushed(watch, now); len(got) != 0 {
		t.Fatalf("pushed before 03:00: %v", got)
	}
	back := islandTradeDay(now).AddDate(0, 0, 1).Add(time.Second)
	if got, want := pushed(watch, back), [][2]uint32{{id, wildPushDelete}, {id, wildPushAdd}}; !slices.Equal(got, want) {
		t.Fatalf("pushed at 03:00: %v, want %v", got, want)
	}
	if got := pushed(watch, back.Add(time.Minute)); len(got) != 0 {
		t.Fatalf("pushed again: %v", got)
	}
	if wait := islandWatchWait(back.Add(-2 * time.Second)); wait != 2*time.Second {
		t.Errorf("just before 03:00 the watch waits %v", wait)
	}

	here := 0
	for _, ids := range seasonResources(season) {
		for _, id := range ids {
			if productionObjects[gatherPos(id, 0)].MapID == scene {
				here++
			}
		}
	}
	closing := activityConfigs[season]
	config := closing
	config.Time.End = back.Add(2 * time.Minute)
	activityConfigs[season] = config
	kinds := func(list [][2]uint32, kind uint32) int {
		n := 0
		for _, push := range list {
			if push[1] == kind {
				n++
			}
		}
		return n
	}
	if got := pushed(watch, back.Add(3*time.Minute)); len(got) != here || kinds(got, wildPushDelete) != here {
		t.Fatalf("the season closed: %v, want its %d resources of the scene gone", got, here)
	}
	activityConfigs[season] = closing
	if got := pushed(watch, back.Add(4*time.Minute)); len(got) != here || kinds(got, wildPushAdd) != here {
		t.Fatalf("the season opened: %v, want its %d resources of the scene", got, here)
	}
}
