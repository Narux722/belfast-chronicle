package game

// What the island changes on its own while its owner is on it.
// The official server pushes it (IslandPlayerDataMonitor); belfast only sent
// it with the replies and at the next entry. Of the nine pushes the client
// listens to:
//   - SC_21242, the market day's price (UpdateTradePrice): the own price only
//     comes at entry (SC_21201) or through it, so a player on the island when
//     the market day starts (03:00, islandTradeDay) kept seeing yesterday's;
//     pushed here once refreshIslandTrade drew the new one;
//   - SC_21422 and SC_21407, the restaurants' openings and event of the new
//     server day and the orders that come with it (IslandOrderAgency only
//     starts its own counts over): pushed here at the day's change, they came
//     with the next order or restaurant request before, which a client with
//     no openings left doesn't make;
//   - SC_21407 too, an urgent order: every order_special_refresh_time on the
//     island may bring one (maybeUrgentOrder);
//   - SC_21528, the wild resources: they grow back at 03:00 too, and a season's
//     come and go with it (gathersBack, seasonGathers); the client only draws
//     the scene's when it enters it;
//   - SC_21228, the event characters (UpdateActivityNpc: refresh_list of
//     {type 1 update / 2 add / 3 delete, id the activity, object_id}): pushed when
//     the set an EnterMap reply would list for the scene (islandMapNpcs)
//     changes, an activity opening or closing;
//   - SC_21043 (HandleRandomTaskData): the day's and week's offers, which the
//     client asks for itself at each server day change (CS_21030); not
//     pushed;
//   - SC_21227 (an ability): abilities come as drops in the replies
//     (dropTypeIslandAbility), the engine grants none on its own; not pushed;
//   - SC_21222 (production slots reset): nothing in the engine resets a slot
//     on its own; not pushed;
//   - SC_21226 and SC_21535: the client's handlers can't run in 9.3.397
//     (SyncEndDelegation reads fields of the monitor itself and globals that
//     don't exist; HandleWildCollectInData reads gather_list, a field
//     SC_21535 doesn't have), so they are never sent;
//   - SC_21515: not in the engine's protocol.
// The watch looks every islandWatchEvery while the commander is on its own
// island, and stops when it leaves or the connection closes.

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	islandWatchEvery = time.Minute
	// IslandConst.ACTIVITY_NPC_OP_TYPE_UPDATE / _ADD / _DEL
	islandNpcUpdate = 1
	islandNpcAdd    = 2
	islandNpcDel    = 3
)

// islandWatch is a commander on its own island: what the client was last
// told.
type islandWatch struct {
	mu       sync.Mutex
	timer    *time.Timer
	closed   bool
	day      int64             // the server day the client has the orders and restaurants of
	tradeDay int64             // the market day the client has the price of
	seasons  []uint32          // the seasons whose resources the client has
	urgent   time.Time         // since when its time on the island counts for an urgent order
	mapID    uint32            // the scene the characters below are of
	npcs     map[uint32]uint32 // the event characters shown: activity -> object
}

// islandWatches are the watched clients.
var islandWatches sync.Map

// watchIsland starts watching a client that entered its own island.
func (game *Game) watchIsland(client *connection.Client, islandID uint32) {
	if islandID != client.CommanderID {
		return
	}
	now := serverNow()
	watch := &islandWatch{day: startOfDay(now).Unix(), tradeDay: islandTradeDay(now).Unix(), seasons: openGatherSeasons(now), urgent: now}
	if _, known := islandWatches.LoadOrStore(client, watch); known {
		return
	}
	client.OnClose(func() { stopIslandWatch(client, watch) })
	game.scheduleIslandWatch(client, watch)
}

func stopIslandWatch(client *connection.Client, watch *islandWatch) {
	islandWatches.CompareAndDelete(client, watch)
	watch.mu.Lock()
	defer watch.mu.Unlock()
	watch.closed = true
	if watch.timer != nil {
		watch.timer.Stop()
	}
}

// motor: islandWatchWait is how long until the watch looks again: every
// islandWatchEvery, and a second into a new server day and a new market day.
func islandWatchWait(now time.Time) time.Duration {
	return min(islandWatchEvery, nextDay(now).Sub(now)+time.Second, islandTradeDay(now).AddDate(0, 0, 1).Sub(now)+time.Second)
}

func (game *Game) scheduleIslandWatch(client *connection.Client, watch *islandWatch) {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if watch.closed {
		return
	}
	// motor: at the day's change and at 03:00 too, not up to a minute after
	watch.timer = time.AfterFunc(islandWatchWait(serverNow()), func() {
		if island, here := game.islandOf(client); !here || island != client.CommanderID {
			stopIslandWatch(client, watch)
			return
		}
		err := client.Run(func(client *connection.Client) error { return game.islandWatchTick(client, watch, serverNow()) })
		if err == nil {
			game.scheduleIslandWatch(client, watch)
		}
	})
}

// islandEventNpcsShown are the event characters of scene mapID at now, as
// islandMapNpcs lists them: activity -> object.
func islandEventNpcsShown(mapID uint32, now time.Time) map[uint32]uint32 {
	shown := map[uint32]uint32{}
	for _, npc := range islandEventNpcs {
		if npc.mapID != mapID {
			continue
		}
		if _, open := openActivity(npc.activityID, now); open {
			shown[npc.activityID] = npc.objectID
		}
	}
	return shown
}

// islandWatchTick pushes what changed since the last look.
func (game *Game) islandWatchTick(client *connection.Client, watch *islandWatch, now time.Time) error {
	var pushes []proto.Message
	islandID := proto.Uint32(client.CommanderID)
	if day := startOfDay(now).Unix(); day > watch.day {
		tx, _, err := game.commit(context.Background(), client.CommanderID, func(tx *Tx) error {
			_, err := tx.ownIslandOrders(now)
			return err
		})
		if err != nil {
			return err
		}
		watch.day = day
		pushes = append(pushes, tx.pushes...)
	}
	if every := time.Duration(islandSetInt("order_special_refresh_time")) * time.Second; every > 0 && !watch.urgent.IsZero() && now.Sub(watch.urgent) >= every {
		tx, _, err := game.commit(context.Background(), client.CommanderID, func(tx *Tx) error { // motor: playing for a while may bring an urgent order
			state, err := tx.ownIslandOrders(now)
			if err != nil {
				return err
			}
			return state.maybeUrgentOrder(tx, now, urgentOrderTime)
		})
		if err != nil {
			return err
		}
		watch.urgent = now
		pushes = append(pushes, tx.pushes...)
	}
	var gathers []*protobuf.PB_ISLAND_GATHER_PUSH // motor: the resources back or gone
	if day := islandTradeDay(now).Unix(); day > watch.tradeDay {
		var latest *protobuf.PB_TRE_HISTORY_PRICE
		_, _, err := game.commit(context.Background(), client.CommanderID, func(tx *Tx) error {
			state, err := tx.island()
			if err != nil {
				return err
			}
			refreshIslandTrade(state, now)
			if treasure := state.public().Treasure; treasure != nil {
				latest = islandTradeLatest(treasure)
			}
			gathers, err = state.gathersBack(game.islandMapOf(client.CommanderID), watch.tradeDay, now.Unix())
			return err
		})
		if err != nil {
			return err
		}
		watch.tradeDay = day
		if latest != nil {
			pushes = append(pushes, &protobuf.SC_21242{IslandId: islandID, TodayPrice: latest})
		}
	}
	mapID := game.islandMapOf(client.CommanderID)
	if seasons := openGatherSeasons(now); !slices.Equal(seasons, watch.seasons) { // motor: a season opened or closed
		opened := slices.DeleteFunc(slices.Clone(seasons), func(id uint32) bool { return slices.Contains(watch.seasons, id) })
		closed := slices.DeleteFunc(slices.Clone(watch.seasons), func(id uint32) bool { return slices.Contains(seasons, id) })
		_, _, err := game.commit(context.Background(), client.CommanderID, func(tx *Tx) error {
			state, err := tx.island()
			if err != nil {
				return err
			}
			gathers = append(gathers, state.seasonGathers(mapID, opened, closed, uint32(now.Unix()))...)
			return nil
		})
		if err != nil {
			return err
		}
		watch.seasons = seasons
	}
	if len(gathers) > 0 {
		pushes = append(pushes, &protobuf.SC_21528{IslandId: islandID, GatherList: gathers})
	}
	shown := islandEventNpcsShown(mapID, now)
	if mapID != watch.mapID || watch.npcs == nil {
		watch.mapID, watch.npcs = mapID, shown // what the scene's EnterMap reply listed
	} else if refresh := islandNpcChanges(watch.npcs, shown); len(refresh) > 0 {
		watch.npcs = shown
		pushes = append(pushes, &protobuf.SC_21228{IslandId: islandID, RefreshList: refresh})
	}
	for _, push := range pushes {
		if err := client.Push(push); err != nil {
			return err
		}
	}
	return nil
}

// islandNpcChanges are the characters to add and delete going from before
// to after.
func islandNpcChanges(before, after map[uint32]uint32) []*protobuf.PB_ISLAND_NPC_PUSH {
	var list []*protobuf.PB_ISLAND_NPC_PUSH
	for _, id := range slices.Sorted(maps.Keys(after)) {
		object, ok := before[id]
		switch {
		case !ok:
			list = append(list, &protobuf.PB_ISLAND_NPC_PUSH{Type: proto.Uint32(islandNpcAdd), Id: proto.Uint32(id), ObjectId: proto.Uint32(after[id])})
		case object != after[id]:
			list = append(list, &protobuf.PB_ISLAND_NPC_PUSH{Type: proto.Uint32(islandNpcUpdate), Id: proto.Uint32(id), ObjectId: proto.Uint32(after[id])})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(before)) {
		if _, ok := after[id]; !ok {
			list = append(list, &protobuf.PB_ISLAND_NPC_PUSH{Type: proto.Uint32(islandNpcDel), Id: proto.Uint32(id), ObjectId: proto.Uint32(before[id])})
		}
	}
	return list
}
