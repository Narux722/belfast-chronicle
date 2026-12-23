package game

// The returning player campaign's missions (task_data_template type 15,
// reflux.go) and the ones that ask for gear.

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	homecomingLevelCap  = 56041 // Raise the Level Cap of Unicorn to 105 or higher
	homecomingBuyShell  = 56051 // Buy one Type 1 AP Shell from the Core Shop
	homecomingEliteGear = 56052 // Own 3 pieces of Elite or higher gear upgraded to +6
	homecomingT4Parts   = 56062 // Buy 5 General T4 Parts from the Guild Shop
	homecomingShellAt11 = 56063 // Upgrade the Type 1 AP Shell to +11
	homecomingBlueprint = 56072 // Enhance any blueprint ship in the Shipyard 7 times
	homecomingZone      = 56082 // Sortie and secure any Zone in Operation Siren
	homecomingAugment   = 56092 // Upgrade any Augment Module of Elite or higher rarity to +10
	homecomingConvert   = 56093 // Convert any Augment Module of Elite or higher rarity

	typeOneShell = 600   // its +0
	generalParts = 17004 // General T4 Parts
)

// TestEngine_Homecoming_MilestonesAskForEveryMission: the last milestone is
// worth the points of all the missions, so one that can't be done closes it.
func TestEngine_Homecoming_MilestonesAskForEveryMission(t *testing.T) {
	points, last := uint32(0), uint32(0)
	for _, mission := range refluxTasks {
		points += mission.PtAward
	}
	for _, milestone := range refluxPts {
		last = max(last, milestone.PtRequire)
	}
	if points != last {
		t.Errorf("the missions give %d points and the last milestone asks for %d", points, last)
	}
}

// TestEngine_Homecoming_States: the missions that are a state of the
// commander, at the step before and at the one they ask for.
func TestEngine_Homecoming_States(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	gear := func(id, count uint32) func(tx *Tx) error {
		return func(tx *Tx) error { return tx.AddEquipment(id, count) }
	}
	augment := func(id uint32) func(tx *Tx) error {
		return func(tx *Tx) error {
			_, err := tx.CreateSpWeapon(ctx, db.CreateSpWeaponParams{CommanderID: tx.commanderID, TemplateID: id})
			return err
		}
	}
	unicornAt := func(maxLevel uint32) func(tx *Tx) error {
		return func(tx *Tx) error {
			ship, err := tx.AddShip(206034)
			if err != nil {
				return err
			}
			return tx.UpdateShipGrowth(ctx, db.UpdateShipGrowthParams{TemplateID: 206034, Level: 100, MaxLevel: maxLevel, ID: ship.GetId(), CommanderID: tx.commanderID})
		}
	}
	for _, test := range []struct {
		name    string
		mission uint32
		do      func(tx *Tx) error
		want    uint32
	}{
		{"the cap at 100", homecomingLevelCap, unicornAt(100), 100},
		{"the cap at 105", homecomingLevelCap, unicornAt(105), 105},
		{"another gear", homecomingBuyShell, gear(1260, 1), 0},
		{"the shell owned", homecomingBuyShell, gear(typeOneShell, 1), 1},
		{"the shell owned and enhanced", homecomingBuyShell, gear(typeOneShell+13, 1), 1},
		{"the shell at +10", homecomingShellAt11, gear(typeOneShell+10, 1), 0},
		{"the shell at +11", homecomingShellAt11, gear(typeOneShell+11, 1), 1},
		{"the shell at +13", homecomingShellAt11, gear(typeOneShell+13, 1), 1},
		{"Super Rare at +5", homecomingEliteGear, gear(typeOneShell+5, 3), 0},
		{"Super Rare at +6", homecomingEliteGear, gear(typeOneShell+6, 3), 3},
		{"an Elite augment at +9", homecomingAugment, augment(1010129), 0},
		{"an Elite augment at +10", homecomingAugment, augment(1010130), 1},
		{"a Rare augment at its most", homecomingAugment, augment(1010110), 0},
	} {
		c := newTestCommander(t, game.DB, time.Now())
		inTx(t, game, c.ID, test.do)
		if got := progressOf(t, game, c.ID, test.mission); got != test.want {
			t.Errorf("%s: mission %d at %d, %d was expected", test.name, test.mission, got, test.want)
		}
	}
}

// TestEngine_Manual_GearMissions: the Commander's Manual counts a gear by the
// rarity of its base, enhanced or not ("Possess 3 pieces of gear of Elite
// rarity or higher"), and by the level the game shows ("enhanced to Level 8
// or higher").
func TestEngine_Manual_GearMissions(t *testing.T) {
	const elite, levelEight = 22032, 22074
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	eliteBefore, eightBefore := progressOf(t, game, c.ID, elite), progressOf(t, game, c.ID, levelEight)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(typeOneShell+7, 1) })
	if got := progressOf(t, game, c.ID, elite); got != eliteBefore+1 {
		t.Errorf("a Super Rare gear at +7: %d pieces of Elite or higher, %d expected", got, eliteBefore+1)
	}
	if got := progressOf(t, game, c.ID, levelEight); got != eightBefore {
		t.Errorf("a gear at +7: %d at Level 8 or higher, %d expected", got, eightBefore)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(typeOneShell+8, 1) })
	if got := progressOf(t, game, c.ID, levelEight); got != eightBefore+1 {
		t.Errorf("a gear at +8: %d at Level 8 or higher, %d expected", got, eightBefore+1)
	}
}

// storedProgress is a task's stored progress.
func storedProgress(t *testing.T, game *Game, commanderID, id uint32) uint32 {
	t.Helper()
	task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: commanderID, TaskID: id})
	if err != nil {
		t.Fatal(err)
	}
	return task.Progress
}

// TestEngine_Homecoming_AugmentsMoveTheirMissions: converting an augment and
// taking one to +10, with the game open.
func TestEngine_Homecoming_AugmentsMoveTheirMissions(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	startTask(t, game, c.ID, homecomingConvert)
	startTask(t, game, c.ID, homecomingAugment)
	add := func(template uint32) (row db.Spweapon) {
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			for _, item := range spweapons[template].upgrade().ResetItems {
				if err := tx.AddItem(item[0], item[1]); err != nil {
					return err
				}
			}
			row, err = tx.CreateSpWeapon(ctx, db.CreateSpWeaponParams{CommanderID: c.ID, TemplateID: template})
			return err
		})
		return row
	}
	convert := func(row db.Spweapon) {
		client := fakeClient(c.ID)
		if err := game.handleReforgeSpWeapon(client, &protobuf.CS_14205{SpweaponId: proto.Uint32(row.ID)}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_14206](t, client, 14206).GetResult(); got != 0 {
			t.Fatalf("converting %d: result %d", row.TemplateID, got)
		}
	}
	rare := uint32(0)
	for id, config := range spweapons {
		if config.Rarity == 2 && config.Random1 > 0 && (rare == 0 || id < rare) {
			rare = id
		}
	}
	if rare != 0 {
		convert(add(rare))
		if got := storedProgress(t, game, c.ID, homecomingConvert); got != 0 {
			t.Errorf("a Rare augment converted: %d, 0 was expected", got)
		}
	}
	convert(add(1010120))
	if got := storedProgress(t, game, c.ID, homecomingConvert); got != 1 {
		t.Errorf("an Elite augment converted: %d, 1 was expected", got)
	}
	// one step from +10, its points already in
	last := add(1010129)
	config := spweapons[last.TemplateID].upgrade()
	inTx(t, game, c.ID, func(tx *Tx) error {
		last.Pt = config.UpgradePt
		if err := tx.saveSpWeapon(last); err != nil {
			return err
		}
		for _, item := range config.UpgradeItems {
			if err := tx.AddItem(item[0], item[1]); err != nil {
				return err
			}
		}
		return tx.AddResource(ResourceGold, config.UpgradeGold)
	})
	client := fakeClient(c.ID)
	if err := game.handleUpgradeSpWeapon(client, &protobuf.CS_14203{SpweaponId: proto.Uint32(last.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_14204](t, client, 14204).GetResult(); got != 0 {
		t.Fatalf("upgrading to +10: result %d", got)
	}
	var pushes []proto.Message
	for _, sent := range sentPackets(t, client) {
		pushes = append(pushes, sent.Msg)
	}
	if got := taskPushed(pushes, homecomingAugment); got != 1 {
		t.Errorf("an augment taken to +10: the progress sent is %d, 1 was expected", got)
	}
}

// TestEngine_Homecoming_ShopsCountWhatIsNamed: buying the General T4 Parts in
// the Guild Shop counts by parts, and another purchase there doesn't.
func TestEngine_Homecoming_ShopsCountWhatIsNamed(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	startTask(t, game, c.ID, homecomingT4Parts)
	next := nextGuildShopRefresh(time.Now()).Unix()
	slot, goods, refreshes := uint32(0), uint32(0), uint32(0)
	for ; refreshes < 500 && slot == 0; refreshes++ {
		for i, id := range guildShopGoods(c.ID, next, refreshes) {
			if row := guildGoods[id]; row.GoodsType == guildGoodsSelectable && slices.Contains(row.Goods, generalParts) && len(row.Goods) > 1 {
				slot, goods = uint32(i+1), id
			}
		}
		if slot != 0 {
			break
		}
	}
	if slot == 0 {
		t.Fatal("no stock of the Guild Shop has the General T4 Parts")
	}
	other := guildGoods[goods].Goods[slices.IndexFunc(guildGoods[goods].Goods, func(id uint32) bool { return id != generalParts })]
	inTx(t, game, c.ID, func(tx *Tx) error {
		guild, err := tx.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: 100})
		if err != nil {
			return err
		}
		if err := tx.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: guild, Duty: guildDutyCommander, JoinTime: 100}); err != nil {
			return err
		}
		if err := tx.resetGuildShop(db.CommanderGuildShop{CommanderID: c.ID, NextRefreshTime: next, RefreshCount: refreshes}); err != nil {
			return err
		}
		return tx.AddResource(ResourceGuildCoin, guildGoods[goods].Price*2)
	})
	for _, buy := range []struct{ id, want uint32 }{{other, 0}, {generalParts, guildGoods[goods].Num}} {
		client := fakeClient(c.ID)
		if err := game.handleGuildShopPurchase(client, &protobuf.CS_60035{
			Goodsid: proto.Uint32(goods), Index: proto.Uint32(slot),
			Selected: []*protobuf.GUILD_SHOP_INFO{{Id: proto.Uint32(buy.id), Count: proto.Uint32(1)}},
		}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_60036](t, client, 60036).GetResult(); got != 0 {
			t.Fatalf("buying %d: result %d", buy.id, got)
		}
		if got := storedProgress(t, game, c.ID, homecomingT4Parts); got != buy.want {
			t.Errorf("after buying %d: %d General T4 Parts counted, %d expected", buy.id, got, buy.want)
		}
	}
	// the Core Shop's mission names the shell: another purchase there isn't it
	startTask(t, game, c.ID, homecomingBuyShell)
	inTx(t, game, c.ID, func(tx *Tx) error { tx.event(manualEvent(taskSubManualCoreShop, 42030, 1)); return nil })
	if got := storedProgress(t, game, c.ID, homecomingBuyShell); got != 0 {
		t.Errorf("another item of the Core Shop counts as the shell: %d", got)
	}
}

// TestEngine_Homecoming_ShipyardAndSiren: each development of a research ship
// counts, and so does a zone of Operation Siren secured, once.
func TestEngine_Homecoming_ShipyardAndSiren(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	startTask(t, game, c.ID, homecomingBlueprint)
	startTask(t, game, c.ID, homecomingZone)
	var ids []uint32
	for id, config := range blueprintConfigs {
		if config.itemExp() > 0 && config.StrengthenItem != 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	config := blueprintConfigs[ids[0]]
	var shipID uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(config.ID*10 + 1)
		if err != nil {
			return err
		}
		shipID = ship.GetId()
		if err := tx.UpdateShipGrowth(ctx, db.UpdateShipGrowthParams{TemplateID: config.ID*10 + 1, Level: 100, MaxLevel: 100, ID: shipID, CommanderID: c.ID}); err != nil {
			return err
		}
		if err := tx.saveBlueprint(db.CommanderBlueprint{CommanderID: c.ID, BlueprintID: config.ID, ShipID: shipID}); err != nil {
			return err
		}
		return tx.AddItem(config.StrengthenItem, 2)
	})
	for want := uint32(1); want <= 2; want++ {
		client := fakeClient(c.ID)
		if err := game.handleModBlueprint(client, &protobuf.CS_63204{ShipId: proto.Uint32(shipID), Count: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_63205](t, client, 63205).GetResult(); got != 0 {
			t.Fatalf("developing %d: result %d", config.ID, got)
		}
		if got := storedProgress(t, game, c.ID, homecomingBlueprint); got != want {
			t.Errorf("%d developments: %d counted", want, got)
		}
	}
	zone := uint32(0)
	for id, row := range worldRandomMaps {
		if row.CompleteEffect != 0 && worldZones[id] == worldZoneExplorable && (zone == 0 || id < zone) {
			zone = id
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		m := generateWorldMap(zone, worldRandomMaps[zone].Templates[0][0], 1)
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool {
			return a.Type == worldAttachEvent && worldEvents[a.ID].InfectionValue > 0
		})
		op := &worldOp{tx: tx, m: m, state: &worldState{MapID: zone}, rng: rand.New(rand.NewPCG(1, 1)), reply: &protobuf.SC_33104{}}
		return op.pressing(zone)
	})
	if got := storedProgress(t, game, c.ID, homecomingZone); got != 1 {
		t.Errorf("a zone secured: %d, 1 was expected", got)
	}
}
