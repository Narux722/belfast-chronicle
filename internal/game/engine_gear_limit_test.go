package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_LimitOfGear: of the J-class Crown (group 3660, maximum 2) 2 are
// kept and each extra copy gives 800 Core Data (59900); when none fits, the
// drop the client sees is the Core Data.
func TestEngine_LimitOfGear(t *testing.T) {
	limits, groups := equipLimits()
	if groups[3660] != 3660 || limits[3660].max != 2 || limits[3660].restoreItem != 59900 || limits[3660].restoreCount != 800 {
		t.Fatalf("equip_data_limit 3660: %+v (group %d)", limits[3660], groups[3660])
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	crowns := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(3)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{crowns}); err != nil {
		t.Fatal(err)
	}
	if crowns.GetNumber() != 2 {
		t.Errorf("%d crowns are shown", crowns.GetNumber())
	}
	other := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(1)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{other}); err != nil {
		t.Fatal(err)
	}
	if other.GetType() != dropTypeItem || other.GetId() != 59900 || other.GetNumber() != 800 {
		t.Errorf("the extra crown is shown as %d/%d x%d", other.GetType(), other.GetId(), other.GetNumber())
	}
	gear, err := store.Queries.ListEquipments(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range gear {
		if row.EquipID == 3660 && row.Count != 2 {
			t.Errorf("crowns kept: %d", row.Count)
		}
	}
	items, err := store.Queries.ListItems(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ItemID == 59900 && item.Count != 1600 {
			t.Errorf("Core Data: %d, expected 1600", item.Count)
		}
	}
}

// TestEngine_Mail_LimitOfGear: two mails with a J-class Crown and one with a
// few more, claimed together by a commander with one: the crown that fits and
// the Core Data of the others are both in the answer, which is all the client
// adds, and a second claim gives nothing.
func TestEngine_Mail_LimitOfGear(t *testing.T) {
	limits, _ := equipLimits()
	for id, limit := range limits {
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(id, limit.max-1) })
		core := amountItem(t, game, c.ID, limit.restoreItem)
		const copies = 7
		for _, count := range []uint32{1, 1, copies - 2} {
			mailWith(t, game, c.ID, "Gear", [3]uint32{dropTypeEquip, id, count})
		}
		restored := (copies - 1) * limit.restoreCount
		told := map[[2]uint32]uint32{}
		for range 2 {
			for _, drop := range operateMail(t, game, c.ID, mailCmdAttachment).GetDropList() {
				told[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
			}
		}
		if len(told) != 2 || told[[2]uint32{dropTypeEquip, id}] != 1 || told[[2]uint32{dropTypeItem, limit.restoreItem}] != restored {
			t.Errorf("%d: the client is told of %v", id, told)
		}
		var held uint32
		rows, err := game.DB.ListEquipments(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.EquipID == id {
				held = row.Count
			}
		}
		if got := amountItem(t, game, c.ID, limit.restoreItem) - core; held != limit.max || got != restored {
			t.Errorf("%d: %d kept and %d of item %d", id, held, got, limit.restoreItem)
		}
	}
	if len(limits) == 0 {
		t.Fatal("no gear has a limit")
	}
}

// TestEngine_Compensation_LimitOfGear: a compensation with more than fit is
// answered the same way, and claimed only once.
func TestEngine_Compensation_LimitOfGear(t *testing.T) {
	limits, _ := equipLimits()
	for id, limit := range limits {
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		core := amountItem(t, game, c.ID, limit.restoreItem)
		reward, err := SendCompensation(context.Background(), game.DB.Queries, c.ID, Mail{Title: "Gear", Attachments: []*protobuf.DROPINFO{dropInfo(dropTypeEquip, id, limit.max+3)}}, time.Now(), time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		claim := func() *protobuf.SC_30105 {
			t.Helper()
			client := fakeClient(c.ID)
			if err := game.handleClaimCompensation(client, &protobuf.CS_30104{RewardId: proto.Uint32(reward)}); err != nil {
				t.Fatal(err)
			}
			return firstOne[*protobuf.SC_30105](t, client, 30105)
		}
		told := claim().GetDropList()
		if len(told) != 2 || told[0].GetId() != id || told[0].GetNumber() != limit.max || told[1].GetId() != limit.restoreItem || told[1].GetNumber() != 3*limit.restoreCount {
			t.Errorf("%d: the client is told of %v", id, told)
		}
		if again := claim(); again.GetResult() == 0 || len(again.GetDropList()) != 0 {
			t.Errorf("%d: claimed again: %v", id, again)
		}
		if got := amountItem(t, game, c.ID, limit.restoreItem) - core; got != 3*limit.restoreCount {
			t.Errorf("%d: %d of item %d", id, got, limit.restoreItem)
		}
	}
}
