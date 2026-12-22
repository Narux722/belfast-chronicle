package game

// The prizes the tables pay as items (type 2) that aren't items of the bag:
// what each one is, and that it gets there (placeholderDrop, drop_packs.json).

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_Prizes_AreHeld: no prize of a mission or of an event's points ends
// up in the bag as an item the client doesn't know.
func TestOracle_Prizes_AreHeld(t *testing.T) {
	missing := map[uint32]string{}
	look := func(drops [][]uint32, where string) {
		for _, drop := range configDrops(drops) {
			if drop.GetType() == dropTypeItem && !itemExists(drop.GetId()) {
				missing[drop.GetId()] = where
			}
		}
	}
	for id, config := range taskConfigs {
		look(config.awards, fmt.Sprint("mission ", id))
	}
	points, err := gamedata.Table[struct {
		Drops [][]uint32 `json:"drop_client"`
	}]("activity_event_pt")
	if err != nil {
		t.Fatal(err)
	}
	for id, row := range points {
		look(row.Drops, fmt.Sprint("points of ", id))
	}
	for id, where := range missing {
		t.Errorf("item %d (%s) isn't one", id, where)
	}
}

// grantConfig gives the drops of a table to a commander.
func grantConfig(t *testing.T, game *Game, commanderID uint32, drops ...[]uint32) []*protobuf.DROPINFO {
	t.Helper()
	given := configDrops(drops)
	inTx(t, game, commanderID, func(tx *Tx) error { return tx.grantDrops(given) })
	return given
}

// closeTestActivity closes an activity, whatever its dates.
func closeTestActivity(t *testing.T, id uint32) {
	t.Helper()
	old := activityConfigs[id]
	closed := old
	closed.Time = gamedata.Window{}
	activityConfigs[id] = closed
	t.Cleanup(func() { activityConfigs[id] = old })
}

// TestEngine_VirtualPrizes_Pigments: the missions of the coloring book of June
// 2023 (4891) give its pigments, which the book (4890) counts.
func TestEngine_VirtualPrizes_Pigments(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, 4890, activityTypeColoring)
	openTasks(t, 4891)
	const task = 18903
	ctx := context.Background()
	if err := game.DB.SetActivityTaskProgress(ctx, db.SetActivityTaskProgressParams{CommanderID: c.ID, ActID: 4891, TaskID: task, Progress: taskConfigs[task].TargetNum}); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(4891), TaskIds: []uint32{task}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_20206](t, client, 20206).GetResult(); r != 0 {
		t.Fatalf("claim: result %d", r)
	}
	pigments := 0
	for _, award := range taskConfigs[task].awards {
		if !virtualOnly()[award[1]] {
			continue
		}
		pigments++
		if got, err := virtualItemAmount(ctx, game.DB.Queries, c.ID, award[1]); err != nil || got != award[2] {
			t.Errorf("pigment %d: %d of %d, %v", award[1], got, award[2], err)
		}
	}
	if pigments == 0 {
		t.Fatalf("%d gives no pigment: %v", task, taskConfigs[task].awards)
	}
}

// TestEngine_VirtualPrizes_Dice: a board's extra rolls are rolls left, and
// nothing without the board.
func TestEngine_VirtualPrizes_Dice(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const board, dice = 51111, 65119
	closeTestActivity(t, board)
	grantConfig(t, game, c.ID, []uint32{dropTypeItem, dice, 2})
	config := openTestActivity(t, board, activityTypeMonopoly)
	left := func() uint32 {
		return monopolyStateOf(stateOf(t, game, c.ID, config), config, nil).Data1List[monopolyExtraRolls]
	}
	if got := left(); got != 0 {
		t.Fatalf("%d extra rolls to begin with", got)
	}
	given := grantConfig(t, game, c.ID, []uint32{dropTypeItem, dice, 2})
	if len(given) != 1 || given[0].GetType() != dropTypeVItem {
		t.Errorf("given as %v", given)
	}
	grantConfig(t, game, c.ID, []uint32{dropTypeItem, dice, 1})
	if got := left(); got != 3 {
		t.Errorf("%d extra rolls, want 3", got)
	}
}

// TestEngine_VirtualPrizes_Permits: To You, My Hero's points give Handover
// Permits, which last as long as the event.
func TestEngine_VirtualPrizes_Permits(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	openTestActivity(t, 51217, activityConfigs[51217].Type)
	grantConfig(t, game, c.ID, []uint32{dropTypeItem, 68714, 5})
	tickets, err := validChapterTickets(context.Background(), game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != 1 || tickets[0].Type != chapterTicketMain || tickets[0].Count != 5 {
		t.Errorf("permits %+v", tickets)
	}
}

// TestEngine_VirtualPrizes_Sets: the prizes that stand for several give what
// the client's text says.
func TestEngine_VirtualPrizes_Sets(t *testing.T) {
	for id, want := range map[uint32][][3]uint32{
		59339: {{dropTypeFurniture, 92306, 1}, {dropTypeFurniture, 92307, 1}},
		59343: {{dropTypeFurniture, 92103, 1}, {dropTypeFurniture, 92106, 2}, {dropTypeFurniture, 92203, 1}, {dropTypeFurniture, 92204, 1}},
		59355: {{dropTypeEquip, 3720, 2}, {dropTypeEquip, 3740, 1}, {dropTypeEquip, 3760, 1}},
		59483: {{dropTypeIconFrame, 603, 1}, {dropTypeChatFrame, 603, 1}},
		// the ones that show amounts: "Get 3 stars in stage 14-1" (3053) and the
		// points of Black Friday 2024
		51001: {{dropTypeItem, 15012, 25}, {dropTypeItem, 15008, 250}},
		58998: {{dropTypeVItem, 65045, 1}, {dropTypeItem, 20001, 10}},
	} {
		var got [][3]uint32
		for _, drop := range configDrops([][]uint32{{dropTypeItem, id, 1}}) {
			got = append(got, [3]uint32{drop.GetType(), drop.GetId(), drop.GetNumber()})
		}
		if !slices.Equal(got, want) {
			t.Errorf("%d gives %v, want %v", id, got, want)
		}
	}
}

// TestEngine_VirtualPrizes_GearSkinBox: the Spring Auspices box, whose list the
// table breaks in two, gives one of its eighteen gear skins.
func TestEngine_VirtualPrizes_GearSkinBox(t *testing.T) {
	drops := configDrops([][]uint32{{dropTypeItem, 65520, 1}})
	if len(drops) != 1 || drops[0].GetType() != dropTypeEquipSkin || drops[0].GetId() < 4095 || drops[0].GetId() > 4112 {
		t.Errorf("gives %v", drops)
	}
	// and a list like its own is still read, without what isn't an entry
	if icons := displayIcons([]byte(`[[9, 4095, 1], [9, 4096, 1], 1]`)); len(icons) != 2 {
		t.Errorf("a list with a lone number: %v", icons)
	}
}

// TestEngine_VirtualPrizes_MetaCoordinates: the META Coordinates a Siren mission
// shows go to the ones that summon.
func TestEngine_VirtualPrizes_MetaCoordinates(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	given := grantConfig(t, game, c.ID, worldTasks[210000].Show...)
	if len(given) == 0 || given[0].GetType() != dropTypeVItem || given[0].GetId() != vitemWorldBossPt {
		t.Fatalf("210000 gives %v", given)
	}
	items, err := game.DB.ListItems(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ItemID == vitemWorldBossPt {
			t.Error("kept as an item of the bag")
		}
	}
	boss, err := game.DB.GetWorldBoss(context.Background(), c.ID)
	if err != nil || boss.SummonPt < given[0].GetNumber() {
		t.Errorf("%d coordinates of %d, %v", boss.SummonPt, given[0].GetNumber(), err)
	}
}

// TestEngine_VirtualPrizes_ResearchMission: the daily mission "Complete 1
// Research Project" (7209) gives a gear design.
func TestEngine_VirtualPrizes_ResearchMission(t *testing.T) {
	designs := uint32(0)
	for _, drop := range configDrops(taskConfigs[7209].awards) {
		if drop.GetType() == dropTypeItem && slices.Contains(researchT2Designs, drop.GetId()) {
			designs += drop.GetNumber()
		}
	}
	if designs != 1 {
		t.Errorf("%d designs of %v", designs, configDrops(taskConfigs[7209].awards))
	}
}

// TestEngine_VirtualPrizes_InTheBag: the ones a commander got as items before
// are turned into what they are at login; the ones of an event that isn't on
// wait for it.
func TestEngine_VirtualPrizes_InTheBag(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const pigment = 60327
	closeTestActivity(t, 51217)
	inTx(t, game, c.ID, func(tx *Tx) error {
		// as they were left there before
		if err := tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: pigment, Count: 7}); err != nil {
			return err
		}
		if err := tx.AddItem(68714, 30); err != nil {
			return err
		}
		return tx.AddItem(20001, 2)
	})
	turn := func() (turned uint32) {
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			turned, err = tx.convertMysteryItems()
			return err
		})
		return turned
	}
	if n := turn(); n != 7 {
		t.Errorf("%d turned, want 7", n)
	}
	openTestActivity(t, 51217, activityConfigs[51217].Type)
	if n := turn(); n != 30 {
		t.Errorf("%d turned with their event on, want the 30 permits", n)
	}
	if n := turn(); n != 0 {
		t.Errorf("%d turned again", n)
	}
	if got, err := virtualItemAmount(context.Background(), game.DB.Queries, c.ID, pigment); err != nil || got != 7 {
		t.Errorf("%d pigments, %v", got, err)
	}
	items, err := game.DB.ListItems(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ItemID == pigment || item.ItemID == 68714 {
			t.Errorf("%d of %d still in the bag", item.Count, item.ItemID)
		}
	}
}

// TestEngine_VirtualPrizes_TaihouOutfit: the voucher of "A Text From Taihou"
// (59332, July 2022) is her "Sweet Time After School" for two days, as the
// notices of the time say, and one kept in the bag becomes it at login. Owned
// for good, it stays for good.
func TestEngine_VirtualPrizes_TaihouOutfit(t *testing.T) {
	const voucher, outfit, twoDays = 59332, 307074, 2 * 24 * 60 * 60
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	until := func() int64 {
		t.Helper()
		owned, err := ownedSkins(t.Context(), game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return owned[outfit] - time.Now().Unix()
	}
	given := grantConfig(t, game, c.ID, []uint32{dropTypeItem, voucher, 1})
	if len(given) != 1 || given[0].GetType() != dropTypeSkinTimeLimit || given[0].GetId() != outfit || given[0].GetNumber() != twoDays {
		t.Errorf("the claim says %v", given)
	}
	if left := until(); left < twoDays-60 || left > twoDays {
		t.Errorf("the outfit is lent for %d seconds, want two days", left)
	}
	// one claimed before
	if err := game.DB.AddItem(t.Context(), db.AddItemParams{CommanderID: c.ID, ItemID: voucher, Count: 1}); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.convertMysteryItems()
		return err
	})
	if left := until(); left < 2*twoDays-60 || left > 2*twoDays {
		t.Errorf("with the kept one the outfit is lent for %d seconds, want four days", left)
	}

	// the outfit is one's own
	if err := game.DB.SetSkin(t.Context(), db.SetSkinParams{CommanderID: c.ID, SkinID: outfit}); err != nil {
		t.Fatal(err)
	}
	grantConfig(t, game, c.ID, []uint32{dropTypeItem, voucher, 1})
	owned, err := ownedSkins(t.Context(), game.DB.Queries, c.ID, time.Now().Add(365*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if end, ok := owned[outfit]; !ok || end != 0 {
		t.Errorf("the outfit owned for good now ends at %d (owned %v)", end, ok)
	}
}
