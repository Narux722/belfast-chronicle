package game

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The Omen pages' missions pay "Mystery" items as virtual ones ([8, 54049,
// 2]): the claim gives what they stand for, as items the client can add
// without an event bag open.
func TestEngine_MysteryDrops_PaidAsVirtualItems(t *testing.T) {
	const blueprint = 54049 // T1 Mystery Retrofit Blueprint
	well := map[uint32]bool{18001: true, 18011: true, 18021: true, 18031: true}
	drops := configDrops([][]uint32{{dropTypeVItem, blueprint, 5}, {dropTypeResource, 1, 100}})
	total := uint32(0)
	for _, drop := range drops[:len(drops)-1] {
		if drop.GetType() != dropTypeItem || !well[drop.GetId()] {
			t.Errorf("got %v, not a T1 Retrofit Blueprint", drop)
		}
		total += drop.GetNumber()
	}
	if total != 5 {
		t.Errorf("drew %d blueprints, want 5", total)
	}
	if last := drops[len(drops)-1]; last.GetType() != dropTypeResource || last.GetNumber() != 100 {
		t.Errorf("the drop after it became %v", last)
	}
	// an event's currency stays the virtual item it is
	if kept := configDrops([][]uint32{{dropTypeVItem, VirtualItemWeeklyPt, 10}}); len(kept) != 1 || kept[0].GetType() != dropTypeVItem || kept[0].GetId() != VirtualItemWeeklyPt {
		t.Errorf("the weekly points became %v", kept)
	}
}

// Those counted as virtual items before are turned into what they stand for
// at login, once.
func TestEngine_MysteryDrops_TurnsTheCountedOnes(t *testing.T) {
	const part = 54016 // T3 Mystery Gear Part
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(part, 4) })
	convert := func() (n uint32) {
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			n, err = tx.convertMysteryItems()
			return err
		})
		return n
	}
	if n := convert(); n != 4 {
		t.Fatalf("turned %d, want 4", n)
	}
	rows, err := game.DB.ListItems(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	won := uint32(0)
	for _, row := range rows {
		for _, ref := range dropPools[part] {
			if ref.id == row.ItemID {
				won += row.Count
			}
		}
	}
	if won < 4 {
		t.Errorf("%d gear parts in the bag, want 4", won)
	}
	if n := convert(); n != 0 {
		t.Errorf("turned %d again", n)
	}
}

// The mission a story event ends with belongs to another activity
// (config_client.task_id): claimed, it stays in SC_20001 while the event
// runs, where its page looks for it.
func TestEngine_TaskList_KeepsTheStorysFinalMission(t *testing.T) {
	pages := eventPages()
	if pages == nil {
		t.Fatal("no event pages")
	}
	if got := pages.finals[51695]; got != 28015 {
		t.Fatalf("Prelude of the Entombed ends with %d, want 28015", got)
	}
	openTestActivity(t, 51695, activityTypeTaskList)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := context.Background()
	now := uint32(dayShop.Unix())
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{28015}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: now, CommanderID: c.ID, TaskID: 28015}); err != nil {
		t.Fatal(err)
	}
	list, err := taskList(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetInfo() {
		if proto.Equal(info, &protobuf.TASKINFO{Id: proto.Uint32(28015), Progress: info.Progress, AcceptTime: info.AcceptTime, SubmitTime: proto.Uint32(now)}) {
			return
		}
	}
	t.Error("the claimed final mission is not in SC_20001")
}

// No mission, points milestone, login day or shop of any event pays a virtual
// item the client can't take: one without a page of its own (virtual_type 0) is an
// album's sticker or medal, a placeholder the server draws, the mall's
// Random Manjuu or one of the few an open bag or page keeps.
func TestEngine_VirtualPrizes_AllResolved(t *testing.T) {
	kept := map[uint32]string{
		65104:  "the Ninja Castle's bag",
		65105:  "the Ninja Castle's bag",
		65682:  "the UR exchange of the same event",
		66005:  "the holiday villa",
		66006:  "the holiday villa",
		970002: "the auction's points page",
	}
	items, err := gamedata.Table[struct {
		Name        string          `json:"name"`
		VirtualType uint32          `json:"virtual_type"`
		Album       json.RawMessage `json:"album_config"`
	}]("item_virtual_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint32]bool{}
	look := func(where string, id uint32, drops [][]uint32) {
		for _, drop := range drops {
			if len(drop) < 3 || drop[0] != dropTypeVItem || seen[drop[1]] {
				continue
			}
			item := items[drop[1]]
			var album []uint32
			_ = json.Unmarshal(item.Album, &album)
			if item.VirtualType != 0 || len(album) > 0 || drop[1] == vitemRandomManjuu || mysteryPlaceholder(drop[1]) || kept[drop[1]] != "" {
				continue
			}
			seen[drop[1]] = true
			t.Errorf("%s %d pays %d (%s), which nothing resolves", where, id, drop[1], item.Name)
		}
	}
	for id, config := range taskConfigs {
		look("mission", id, config.awards)
	}
	points, err := gamedata.Table[struct {
		Drops json.RawMessage `json:"drop_client"`
	}]("activity_event_pt")
	if err != nil {
		t.Fatal(err)
	}
	for id, page := range points {
		var drops [][]uint32
		_ = json.Unmarshal(page.Drops, &drops)
		look("points page", id, drops)
	}
	logins, err := gamedata.Table[struct {
		Drops json.RawMessage `json:"front_drops"`
	}]("activity_7_day_sign")
	if err != nil {
		t.Fatal(err)
	}
	for id, page := range logins {
		var drops [][]uint32
		_ = json.Unmarshal(page.Drops, &drops)
		look("login page", id, drops)
	}
	goods, err := gamedata.Table[struct {
		Type uint32 `json:"commodity_type"`
		ID   uint32 `json:"commodity_id"`
	}]("activity_shop_template")
	if err != nil {
		t.Fatal(err)
	}
	for id, row := range goods {
		look("shop item", id, [][]uint32{{row.Type, row.ID, 1}})
	}
	t.Logf("%d missions, %d points pages, %d login pages and %d shop items looked at", len(taskConfigs), len(points), len(logins), len(goods))
}

// Luxury Bay's points pay "Random Manjuu" by threes: each is a different one
// of the mall's, none of those it starts with, and the reply gives each its
// own id, which the client keeps it under.
func TestEngine_RandomManjuu(t *testing.T) {
	const mall = 50602
	openTestActivity(t, mall, activityTypeMall)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	drops := configDrops([][]uint32{{dropTypeVItem, vitemRandomManjuu, 3}})
	if len(drops) != 3 {
		t.Fatalf("drew %d Manjuu, want 3", len(drops))
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
	items, ids := map[uint32]bool{}, map[uint32]bool{}
	for _, drop := range drops {
		items[drop.GetId()], ids[drop.GetNumber()] = true, true
		if mallItems()[drop.GetId()] != mall || drop.GetNumber() <= 6 {
			t.Errorf("gave %v: not a new Manjuu of the mall", drop)
		}
	}
	if len(items) != 3 || len(ids) != 3 {
		t.Errorf("gave %v: three different Manjuu with an id each", drops)
	}
}

// An event album's medal counts the stickers held, as they come and at login.
func TestEngine_AlbumMedal_CountsStickers(t *testing.T) {
	const medal, first, second = 200201, 66066, 66067 // Astrarium Medal and two of its stickers
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	progress := func() uint32 {
		state, err := loadTrophyState(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return state.info(medal).GetProgress()
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, first, 1}}))
	})
	if got := progress(); got != 1 {
		t.Errorf("progress %d after a sticker, want 1", got)
	}
	// one kept before the medals were counted
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(second, 1) })
	if _, err := refreshTrophies(context.Background(), game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := progress(); got != 2 {
		t.Errorf("progress %d at login, want 2", got)
	}
}
