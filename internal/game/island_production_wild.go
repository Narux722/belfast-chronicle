package game

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The wild resources (island_wild_gather: bee nests, flowers...) and the
// collection fragments (island_collect_fragment) lying about the island's
// scenes (IslandGatherCollectAgency, model/wildcollect). A resource stands
// on one of its object_list objects (island_world_objects, which say the
// scene); taken, it grows back (refresh_time), maybe elsewhere. A
// fragment, once picked, counts toward its collection (collect_sys).
//
// motor: every resource grows back at 03:00 (BWIKI, the island's page: the
// gathered things of each area renew every day at three in the morning), and
// a development season's (activity_id) lie about while its activity is open,
// giving what the same page counts for each spot (gatherAmounts).
// no source: a resource grows back on the object_list entry picked by that
// day; only the owner takes them, visitors sign them (show 3).

// IslandGatherCollectAgency.ShowTpye
const (
	wildShowOwner = 1
	wildShowSign  = 3
)

// PB_ISLAND_GATHER_PUSH.push_type
const ( // motor: the pushes that add and take a seasonal resource
	wildPushUpdate = 1
	wildPushAdd    = 2
	wildPushDelete = 3
)

type productionGatherConfig struct {
	AbilityID      uint32   `json:"ability_id"`
	ActivityID     uint32   `json:"activity_id"`
	AutoParameters []uint32 `json:"auto_parameters"`
	Icon           string   `json:"icon"`
	ObjectList     []uint32 `json:"object_list"`
	Show           uint32   `json:"show"`
}

type productionFragmentConfig struct {
	CollectionID uint32   `json:"collection_id"`
	ObjectList   []uint32 `json:"object_list"`
	Show         uint32   `json:"show"`
	Task         uint32   `json:"task"`
}

type productionObjectConfig struct {
	MapID uint32 `json:"mapId"`
}

var (
	productionGathers   map[uint32]productionGatherConfig
	productionFragments map[uint32]productionFragmentConfig
	productionObjects   map[uint32]productionObjectConfig
)

func loadProductionWildData() error {
	return gamedata.LoadAll(
		gamedata.Load("island_wild_gather", &productionGathers),
		gamedata.Load("island_collect_fragment", &productionFragments),
		gamedata.Load("island_world_objects", &productionObjects),
	)
}

// the island's taken resources, in islandState.extra
const productionWildKey = "production_wild"

// wildTaken is a taken resource: where it stood, until when it is gone, who
// signed it.
type wildTaken struct {
	Pos   uint32 `json:"pos"`
	Until uint32 `json:"until"`
	Mark  uint32 `json:"mark"`
}

func (state *islandState) wildTaken() (map[uint32]wildTaken, error) {
	taken := map[uint32]wildTaken{}
	_, err := state.getExtra(productionWildKey, &taken)
	return taken, err
}

// motor: gatherAmounts is how many of its item a season's resource gives at
// each of its two spots, by item (BWIKI, the island's page, the seasonal
// specialties of each season). The others give one: a nest's honey is one a
// day too (the page's 13 smoothies of 4 honeys take at least 9 days of the
// island's six spots).
var gatherAmounts = map[uint32]uint32{
	4015: 4, 4016: 8, 4017: 12, 4018: 4, // spring: bamboo shoots, shepherd's purse, winter jasmine, hyacinth
	4029: 8, 4030: 8, 4031: 4, 4032: 8, // summer: jasmine, sunflower, watermelon, amaranth
	4001: 4, 4002: 8, 4003: 12, 4004: 3, // autumn: chrysanthemum, reed, peanuts, matsutake
	4043: 4, 4044: 12, 4045: 6, 4046: 6, // winter: plum blossoms, daffodils, shiitake, water chestnut
}

// gatherPos is where a resource stands once back at since.
func gatherPos(id, since uint32) uint32 {
	objects := productionGathers[id].ObjectList
	if len(objects) == 0 {
		return 0
	}
	return objects[(id+since/86400)%uint32(len(objects))]
}

// gatherVisible tells whether a resource is on the island at now for its
// owner (own) or a visitor.
func (state *islandState) gatherVisible(id uint32, own bool, now uint32) bool {
	config, ok := productionGathers[id]
	if !ok {
		return false
	}
	if config.ActivityID != 0 { // motor: a season's, while it runs
		if _, open := openActivity(config.ActivityID, time.Unix(int64(now), 0)); !open {
			return false
		}
	}
	return state.productionHasAbility(config.AbilityID) && (own || config.Show != wildShowOwner)
}

// wildGathers are the island's resources as the client gets them
// (PB_ISLAND_WILD_GATHER): there (state 0) or taken until refresh_time. A
// resource still there keeps the visitor's mark the sign push sent, until it
// is taken (takeGather clears it).
func (state *islandState) wildGathers(own bool, now uint32) []*protobuf.PB_ISLAND_WILD_GATHER {
	taken, _ := state.wildTaken()
	var list []*protobuf.PB_ISLAND_WILD_GATHER
	for _, id := range sortedKeys(productionGathers) {
		if !state.gatherVisible(id, own, now) { // motor: a seasonal resource only in its season
			continue
		}
		entry := taken[id]
		gather := &protobuf.PB_ISLAND_WILD_GATHER{
			Id: proto.Uint32(id), Pos: proto.Uint32(gatherPos(id, entry.Until)), State: proto.Uint32(0),
			Mark: proto.Uint32(entry.Mark), RefreshTime: proto.Uint32(0), // motor: as the sign push sent it
		}
		if entry.Until > now {
			gather.Pos = proto.Uint32(entry.Pos)
			gather.State = proto.Uint32(1)
			gather.Mark = proto.Uint32(entry.Mark)
			gather.RefreshTime = proto.Uint32(entry.Until)
		}
		list = append(list, gather)
	}
	return list
}

// gatherDrops is what a resource gives: the item its icon shows
// (IslandProps/item_<id>), as many as gatherAmounts says.
func gatherDrops(id uint32) []*protobuf.DROPINFO {
	icon := productionGathers[id].Icon
	index := strings.LastIndex(icon, "item_")
	if index < 0 {
		return nil
	}
	item, err := strconv.ParseUint(icon[index+len("item_"):], 10, 32)
	if err != nil {
		return nil
	}
	return []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeIslandItem), Id: proto.Uint32(uint32(item)), Number: proto.Uint32(max(gatherAmounts[uint32(item)], 1))}} // motor: by the amount of its table
}

// takeGather marks a resource taken until it grows back at the next 03:00 and
// counts it (ACTIVIEY_GATHER for an activity's); the push is what the
// others on the island get (SC_21528).
func (state *islandState) takeGather(tx *Tx, id, now uint32) (*protobuf.PB_ISLAND_GATHER_PUSH, error) {
	taken, err := state.wildTaken()
	if err != nil {
		return nil, err
	}
	until := uint32(islandTradeDay(time.Unix(int64(now), 0)).AddDate(0, 0, 1).Unix()) // motor: the market's hour too
	pos := gatherPos(id, taken[id].Until)
	taken[id] = wildTaken{Pos: pos, Until: until}
	if err := state.setExtra(productionWildKey, taken); err != nil {
		return nil, err
	}
	if activity := productionGathers[id].ActivityID; activity != 0 {
		if err := tx.islandTaskEvent(islandTaskActivityGather, 1, activity); err != nil {
			return nil, err
		}
	}
	return &protobuf.PB_ISLAND_GATHER_PUSH{
		Id: proto.Uint32(id), Pos: proto.Uint32(pos), State: proto.Uint32(1), Mark: proto.Uint32(0),
		RefreshTime: proto.Uint32(until), PushType: proto.Uint32(wildPushUpdate),
	}, nil
}

// motor: gathersBack are the pushes for the resources of scene mapID that grew
// back after since. The client of who took one only takes it off the scene: it
// still holds it as there, and an update to the same state shows nothing
// (IslandWildGatherData.UpdateData). It is deleted and added again.
func (state *islandState) gathersBack(mapID uint32, since, now int64) ([]*protobuf.PB_ISLAND_GATHER_PUSH, error) {
	taken, err := state.wildTaken()
	if err != nil {
		return nil, err
	}
	var list []*protobuf.PB_ISLAND_GATHER_PUSH
	for _, gather := range state.wildGathers(true, uint32(now)) {
		until := int64(taken[gather.GetId()].Until)
		if until > since && until <= now && productionObjects[gather.GetPos()].MapID == mapID {
			list = append(list, gatherPush(gather, wildPushDelete), gatherPush(gather, wildPushAdd))
		}
	}
	return list, nil
}

// motor: seasonGathers are the pushes for the resources of scene mapID whose
// season's activity opened (opened) or closed (closed).
func (state *islandState) seasonGathers(mapID uint32, opened, closed []uint32, now uint32) []*protobuf.PB_ISLAND_GATHER_PUSH {
	var list []*protobuf.PB_ISLAND_GATHER_PUSH
	for _, gather := range state.wildGathers(true, now) {
		if slices.Contains(opened, productionGathers[gather.GetId()].ActivityID) && gather.GetState() == 0 && productionObjects[gather.GetPos()].MapID == mapID {
			list = append(list, gatherPush(gather, wildPushAdd))
		}
	}
	for _, id := range sortedKeys(productionGathers) {
		if slices.Contains(closed, productionGathers[id].ActivityID) {
			if pos := gatherPos(id, 0); productionObjects[pos].MapID == mapID {
				list = append(list, gatherPush(&protobuf.PB_ISLAND_WILD_GATHER{Id: proto.Uint32(id), Pos: proto.Uint32(pos)}, wildPushDelete))
			}
		}
	}
	return list
}

// motor: openedGathers are the pushes for the resources of scene mapID that the
// abilities among drops open: the client only draws the scene's when it enters
// it.
func (state *islandState) openedGathers(drops []*protobuf.DROPINFO, mapID, now uint32) []*protobuf.PB_ISLAND_GATHER_PUSH {
	opened := map[uint32]bool{}
	for _, drop := range drops {
		if drop.GetType() == dropTypeIslandAbility {
			opened[drop.GetId()] = true
		}
	}
	if len(opened) == 0 {
		return nil
	}
	var list []*protobuf.PB_ISLAND_GATHER_PUSH
	for _, gather := range state.wildGathers(true, now) {
		if opened[productionGathers[gather.GetId()].AbilityID] && productionObjects[gather.GetPos()].MapID == mapID {
			list = append(list, gatherPush(gather, wildPushAdd))
		}
	}
	return list
}

func gatherPush(gather *protobuf.PB_ISLAND_WILD_GATHER, kind uint32) *protobuf.PB_ISLAND_GATHER_PUSH {
	return &protobuf.PB_ISLAND_GATHER_PUSH{
		Id: proto.Uint32(gather.GetId()), Pos: proto.Uint32(gather.GetPos()), State: proto.Uint32(gather.GetState()),
		Mark: proto.Uint32(gather.GetMark()), RefreshTime: proto.Uint32(gather.GetRefreshTime()), PushType: proto.Uint32(kind),
	}
}

// motor: openGatherSeasons are the activities with resources on the island
// that are open at now.
func openGatherSeasons(now time.Time) []uint32 {
	var open []uint32
	for _, id := range sortedKeys(productionGathers) {
		activity := productionGathers[id].ActivityID
		if activity == 0 || slices.Contains(open, activity) {
			continue
		}
		if _, ok := openActivity(activity, now); ok {
			open = append(open, activity)
		}
	}
	return open
}

// fragmentVisible tells whether a fragment lies about the island: its
// collection not done nor the fragment picked (IslandGatherCollectAgency.
// ExistFragment), for the owner or, unless show 1, a visitor. no source: those
// a task puts there (task) are left out.
func (state *islandState) fragmentVisible(id uint32, own bool) bool {
	config, ok := productionFragments[id]
	if !ok || config.Task != 0 || (!own && config.Show == wildShowOwner) || len(config.ObjectList) == 0 {
		return false
	}
	collect := state.private().GetCollectSys()
	if slices.Contains(collect.GetFinishList(), config.CollectionID) {
		return false
	}
	for _, item := range collect.GetCollectItem() {
		if item.GetId() == config.CollectionID && slices.Contains(item.GetHadFragment(), id) {
			return false
		}
	}
	return true
}

// islandMapGathers adds to an EnterMapCommand reply (SC_21214) the wild
// resources and collection fragments of scene mapID on island state.
func islandMapGathers(tx *Tx, state *islandState, mapID uint32, reply *protobuf.SC_21214) error {
	own := state.commanderID == tx.commanderID
	for _, gather := range state.wildGathers(own, productionNow()) {
		if productionObjects[gather.GetPos()].MapID == mapID {
			reply.GatherList = append(reply.GatherList, gather)
		}
	}
	for _, id := range sortedKeys(productionFragments) {
		pos := productionFragments[id].ObjectList
		if state.fragmentVisible(id, own) && productionObjects[pos[0]].MapID == mapID {
			reply.FragmentList = append(reply.FragmentList, &protobuf.PB_ISLAND_COLLECT_FRAGMENT{
				Id: proto.Uint32(id), Pos: proto.Uint32(pos[0]), Mark: proto.Uint32(0),
			})
		}
	}
	return nil
}

// handleIslandWildGather answers IslandWildGatherCommand (CS_21524): the
// commander takes a wild resource of its own island that is there; the
// reply's drop_list has what it gives (gatherDrops), and the others on the
// island see it go (SC_21528).
func (game *Game) handleIslandWildGather(client *connection.Client, req *protobuf.CS_21524) error {
	reply := &protobuf.SC_21525{}
	var push *protobuf.PB_ISLAND_GATHER_PUSH
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		now := productionNow()
		id := req.GetGatherId()
		taken, err := state.wildTaken()
		if err != nil {
			return err
		}
		if req.GetIslandId() != client.CommanderID || !state.gatherVisible(id, true, now) || taken[id].Until > now { // motor: a seasonal resource only in its season
			reply.Result = result(errRefused)
			return nil
		}
		if push, err = state.takeGather(tx, id, now); err != nil {
			return err
		}
		drops := gatherDrops(id)
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.Result = result(nil)
		reply.DropList = drops
		return nil
	})
	if err != nil {
		return err
	}
	if push != nil {
		game.tellIsland(client, client.CommanderID, &protobuf.SC_21528{IslandId: proto.Uint32(client.CommanderID), GatherList: []*protobuf.PB_ISLAND_GATHER_PUSH{push}})
	}
	return client.Send(islandStamped(reply))
}

// handleIslandWildGatherSign answers IslandWildGatherSignCommand (CS_21526):
// a visitor signs a wild resource of the island it is on that its owner
// lets friends sign (show 3). no source: the mark is the visitor's id, kept
// until the resource is taken, and the island's players see it (SC_21528).
func (game *Game) handleIslandWildGatherSign(client *connection.Client, req *protobuf.CS_21526) error {
	islandID, id := req.GetIslandId(), req.GetGatherId()
	current, here := game.islandOf(client)
	reply := &protobuf.SC_21527{}
	var push *protobuf.PB_ISLAND_GATHER_PUSH
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := tx.otherIsland(islandID)
		if err != nil {
			return err
		}
		now := productionNow()
		if state == nil || !here || current != islandID || islandID == client.CommanderID ||
			!state.gatherVisible(id, false, now) || productionGathers[id].Show != wildShowSign { // motor: a seasonal resource only in its season
			reply.Result = result(errRefused)
			return nil
		}
		taken, err := state.wildTaken()
		if err != nil {
			return err
		}
		entry := taken[id]
		if entry.Until > now || entry.Mark != 0 {
			reply.Result = result(errRefused)
			return nil
		}
		entry.Pos = gatherPos(id, entry.Until)
		entry.Mark = client.CommanderID
		taken[id] = entry
		if err := state.setExtra(productionWildKey, taken); err != nil {
			return err
		}
		// another commander's island: Tx only saves the commander's own
		if err := saveIsland(tx.ctx, tx.Queries, state); err != nil {
			return err
		}
		push = &protobuf.PB_ISLAND_GATHER_PUSH{
			Id: proto.Uint32(id), Pos: proto.Uint32(entry.Pos), State: proto.Uint32(0), Mark: proto.Uint32(entry.Mark),
			RefreshTime: proto.Uint32(0), PushType: proto.Uint32(wildPushUpdate),
		}
		reply.Result = result(nil)
		return nil
	})
	if err != nil {
		return err
	}
	if push != nil {
		game.tellIsland(client, islandID, &protobuf.SC_21528{IslandId: proto.Uint32(islandID), GatherList: []*protobuf.PB_ISLAND_GATHER_PUSH{push}})
	}
	return client.Send(islandStamped(reply))
}

// handleIslandWildCollect answers IslandWildCollectCommand (CS_21529): the
// commander picks a collection fragment of its own island, which counts
// toward its collection (collect_sys.collect_item, added by the client).
// Completing the collection is not done here (no reply field says so).
func (game *Game) handleIslandWildCollect(client *connection.Client, req *protobuf.CS_21529) error {
	reply := &protobuf.SC_21530{}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		id := req.GetFragmentId()
		if req.GetIslandId() != client.CommanderID || !state.fragmentVisible(id, true) {
			reply.Result = result(errRefused)
			return nil
		}
		collection := productionFragments[id].CollectionID
		collect := state.private().CollectSys
		if collect == nil {
			collect = &protobuf.PB_ISLAND_COLLECT_SYS{}
			state.private().CollectSys = collect
		}
		var item *protobuf.PB_ISLAND_COLLECT_ITEM
		for _, entry := range collect.CollectItem {
			if entry.GetId() == collection {
				item = entry
			}
		}
		if item == nil {
			item = &protobuf.PB_ISLAND_COLLECT_ITEM{Id: proto.Uint32(collection)}
			collect.CollectItem = append(collect.CollectItem, item)
		}
		item.HadFragment = append(item.HadFragment, id)
		reply.Result = result(nil)
		return nil
	})
	if err != nil {
		return err
	}
	return client.Send(islandStamped(reply))
}

// handleIslandWildCollectSign answers IslandWildCollectSignCommand
// (CS_21531): a visitor signs a fragment. The client sends the fragment as
// gather_id, a field CS_21531 doesn't have, so the server never learns
// which: accepted, nothing kept.
//
//belfast:static
func (game *Game) handleIslandWildCollectSign(client *connection.Client, req *protobuf.CS_21531) error {
	return client.Send(&protobuf.SC_21532{Result: result(nil)})
}
